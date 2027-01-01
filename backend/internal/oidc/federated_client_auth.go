package oidc

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jwx-go/jwkfetch/v4"
	"github.com/lestrrat-go/httprc/v3"
	"github.com/lestrrat-go/httprc/v3/errsink"
	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/pocket-id/fosite/v2"

	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
)

const clientAssertionTypeJWTBearer = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer" // #nosec G101 -- OAuth assertion type identifier, not a credential

// maxClientAssertionLength bounds a client assertion, which is decoded before its signature is verified and takes many times its length in memory once decoded
const maxClientAssertionLength = 16 << 10

// maxFederatedRSAKeyBits is the largest RSA key an assertion may be signed with, which is also the largest one crypto/tls accepts by default
const maxFederatedRSAKeyBits = 8192

// clientAssertionSkew is how long an assertion is still accepted after it expired, for issuers whose clock differs
const clientAssertionSkew = 30 * time.Second

var errNoFederatedClientAssertion = errors.New("no federated client assertion")

var errMetadataClientAuthentication = fosite.ErrInvalidClient.WithHint("A client identified by a metadata document is a public client and must not send client authentication.")

// federatedClientStore is the subset of the store the federated authenticator needs.
type federatedClientStore interface {
	GetClient(ctx context.Context, id string) (fosite.Client, error)
	ClientAssertionJWTValid(ctx context.Context, jti string) error
	SetClientAssertionJWT(ctx context.Context, jti string, exp time.Time) error
}

// federatedClientAuthenticator authenticates clients via JWT bearer assertions issued
// by a federated identity provider configured per client.
type federatedClientAuthenticator struct {
	clients         federatedClientStore
	httpClient      *http.Client
	jwksCache       *jwkfetch.Cache
	defaultAudience string
}

func newFederatedClientAuthenticator(ctx context.Context, clients federatedClientStore, httpClient *http.Client, defaultAudience string) (*federatedClientAuthenticator, error) {
	authenticator := &federatedClientAuthenticator{
		clients:         clients,
		httpClient:      httpClient,
		defaultAudience: defaultAudience,
	}

	jwksCache, err := authenticator.getJWKCache(ctx)
	if err != nil {
		return nil, err
	}
	authenticator.jwksCache = jwksCache

	return authenticator, nil
}

func (a *federatedClientAuthenticator) getJWKCache(ctx context.Context) (*jwkfetch.Cache, error) {
	// We need to create a custom HTTP client to set a timeout.
	client := a.httpClient
	if client == nil {
		client = &http.Client{
			Timeout: 10 * time.Second,
		}

		defaultTransport, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			// Indicates a development-time error
			panic("Default transport is not of type *http.Transport")
		}
		transport := defaultTransport.Clone()
		transport.TLSClientConfig.MinVersion = tls.VersionTLS12
		client.Transport = transport
	}

	return jwkfetch.NewCache(ctx,
		httprc.NewClient(
			httprc.WithErrorSink(errsink.NewSlog(slog.Default())),
			httprc.WithHTTPClient(client),
		),
		jwkfetch.WithHTTPClient(client),
	)
}

// newClientAuthenticationStrategy accepts federated client assertions before falling
// back to fosite's default client authentication.
func newClientAuthenticationStrategy(authenticator *federatedClientAuthenticator, provider *fosite.Fosite) fosite.ClientAuthenticationStrategy {
	return func(ctx context.Context, r *http.Request, form url.Values) (fosite.Client, error) {
		client, err := authenticator.authenticateForm(ctx, form)
		if err == nil {
			return client, nil
		}
		if !errors.Is(err, errNoFederatedClientAssertion) {
			return nil, err
		}

		client, err = provider.DefaultClientAuthenticationStrategy(ctx, r, form)
		if err != nil {
			return nil, err
		}

		// The default strategy ignores a secret sent by a public client, which a metadata document client must be refused for
		_, basicSecret, _ := r.BasicAuth()
		oidcClient, ok := client.(Client)
		if ok && oidcClient.IsMetadataDocument() && (basicSecret != "" || form.Get("client_secret") != "") {
			return nil, errMetadataClientAuthentication
		}
		return client, nil
	}
}

// authenticateForm returns errNoFederatedClientAssertion when the form carries no
// federated assertion, so the caller can fall back to other authentication methods.
func (a *federatedClientAuthenticator) authenticateForm(ctx context.Context, form url.Values) (fosite.Client, error) {
	assertionType, assertion := form.Get("client_assertion_type"), form.Get("client_assertion")
	if assertionType == clientAssertionTypeJWTBearer && assertion != "" {
		return a.authenticateAssertion(ctx, assertion, form.Get("client_id"))
	}

	// Any other assertion is left to the default strategy, which answers with invalid_request where a metadata document client must get invalid_client
	if assertionType != "" || assertion != "" {
		client, _ := a.clients.GetClient(ctx, form.Get("client_id"))
		if oidcClient, ok := client.(Client); ok && oidcClient.IsMetadataDocument() {
			return nil, errMetadataClientAuthentication
		}
	}
	return nil, errNoFederatedClientAssertion
}

// authenticateAssertion validates the assertion JWT against the client's configured
// federated identity. An empty clientID falls back to the assertion's subject.
func (a *federatedClientAuthenticator) authenticateAssertion(ctx context.Context, assertion string, clientID string) (fosite.Client, error) {
	// Failures that only depend on the assertion itself are answered with their actual reason
	if len(assertion) > maxClientAssertionLength {
		return nil, fosite.ErrInvalidClient.WithHintf("Client assertion is longer than %d bytes.", maxClientAssertionLength)
	}

	rawAssertion := []byte(assertion)
	insecureToken, err := jwt.ParseInsecure(rawAssertion)
	if err != nil {
		return nil, fosite.ErrInvalidClient.WithHintf("Client assertion is not a valid JWT: %s", err).WithWrap(err)
	}

	issuer, _ := insecureToken.Issuer()
	if issuer == "" {
		return nil, fosite.ErrInvalidClient.WithHint("Client assertion is missing issuer.")
	}

	subject, _ := insecureToken.Subject()
	if clientID == "" {
		clientID = subject
	}
	if clientID == "" {
		return nil, fosite.ErrInvalidClient.WithHint("Client assertion is missing subject.")
	}

	// Failures that depend on the client's configuration all get the same answer, so callers can't tell which issuers and subjects it trusts
	// The actual reason is logged for whoever debugs the client
	reject := func(reason error) error {
		slog.WarnContext(ctx, "Rejected a federated client assertion", "clientId", clientID, "issuer", utils.Truncate(issuer, 512), "subject", utils.Truncate(subject, 512), "error", reason)
		return fosite.ErrInvalidClient.WithHint("Invalid client assertion.").WithWrap(reason)
	}

	client, err := a.clients.GetClient(ctx, clientID)
	if err != nil {
		// A failed lookup says nothing about the client, so it must not be told that its credentials are wrong
		if _, ok := errors.AsType[*fosite.RFC6749Error](err); !ok {
			return nil, fosite.ErrTemporarilyUnavailable.WithWrap(err)
		}
		return nil, fosite.ErrInvalidClient.WithWrap(err)
	}

	oidcClient, ok := client.(Client)
	if !ok {
		return nil, reject(fmt.Errorf("unexpected client type %T", client))
	}

	// A metadata document client has no credential, so its assertion is refused here instead of being passed on as an unsupported one
	if oidcClient.IsMetadataDocument() {
		return nil, errMetadataClientAuthentication
	}

	federatedIdentity, ok := oidcClient.FederatedIdentity(issuer, subject)
	if !ok {
		return nil, reject(errors.New("client has no federated identity for this issuer and subject"))
	}

	jwks, err := a.keySetForIdentity(ctx, federatedIdentity)
	if err != nil {
		return nil, reject(err)
	}

	// Go prepares the whole modulus before it looks at the signature, so anyone could keep a core busy for minutes with a garbage signature for a huge key
	for _, key := range jwks.All() {
		rsaKey, ok := key.(jwk.RSAPublicKey)
		if !ok {
			continue
		}
		modulus, _ := rsaKey.N()
		if new(big.Int).SetBytes(modulus).BitLen() > maxFederatedRSAKeyBits {
			return nil, reject(fmt.Errorf("the key set has an RSA key larger than %d bits", maxFederatedRSAKeyBits))
		}
	}

	audience := federatedIdentity.Audience
	if audience == "" {
		audience = a.defaultAudience
	}

	parsed, err := jwt.Parse(rawAssertion,
		jwt.WithValidate(true),
		jwt.WithAcceptableSkew(clientAssertionSkew),
		jwt.WithRequiredClaim(jwt.ExpirationKey),
		jwt.WithIssuer(issuer),
		jwt.WithSubject(subject),
		jwt.WithAudience(audience),
		jwt.WithKeySet(jwks, jws.WithInferAlgorithmFromKey(true), jws.WithUseDefault(true)),
	)
	if err != nil {
		return nil, reject(fmt.Errorf("failed to verify the assertion: %w", err))
	}

	if federatedIdentity.ReplayProtection {
		jti, ok := parsed.JwtID()
		if !ok || jti == "" {
			return nil, fosite.ErrInvalidClient.WithHint("Client assertion is missing jti claim, which is required for replay protection.")
		}

		// Check if the jti has been used before
		if err := a.clients.ClientAssertionJWTValid(ctx, jti); err != nil {
			return nil, fosite.ErrInvalidClient.WithHint("Client assertion has already been used.").WithWrap(err)
		}
		// A year past 9999 can't be written as a JSON timestamp, so one stored row with it would make every later export fail
		// The last valid year is refused too, because a time zone can move it across that line
		exp, _ := parsed.Expiration()
		if exp.UTC().Year() >= 9999 {
			return nil, fosite.ErrInvalidClient.WithHint("Client assertion expires too far in the future.")
		}
		// Remember the jti for as long as the assertion is accepted, which is longer than until it expires
		if err := a.clients.SetClientAssertionJWT(ctx, jti, exp.Add(clientAssertionSkew)); err != nil {
			return nil, fosite.ErrInvalidClient.WithWrap(err)
		}

	}

	return client, nil
}

// keySetForIdentity returns the keys that may have signed an assertion for the given identity.
// Identities with public keys configured are verified against those alone, so no JWKS is fetched over the network.
func (a *federatedClientAuthenticator) keySetForIdentity(ctx context.Context, federatedIdentity model.ClientFederatedIdentity) (jwk.Set, error) {
	if len(federatedIdentity.PublicKeys) > 0 {
		jwks, err := jwkutils.ParsePublicKeySet(federatedIdentity.PublicKeys)
		if err != nil {
			return nil, fmt.Errorf("failed to load the configured public keys: %w", err)
		}
		return jwks, nil
	}

	jwksURL := federatedIdentity.JWKS
	if jwksURL == "" {
		jwksURL = strings.TrimRight(federatedIdentity.Issuer, "/") + "/.well-known/jwks.json"
	}

	jwks, err := a.fetchJWKSet(ctx, jwksURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch the JWKS: %w", err)
	}

	return jwks, nil
}

func (a *federatedClientAuthenticator) fetchJWKSet(ctx context.Context, jwksURL string) (jwk.Set, error) {
	if !a.jwksCache.IsRegistered(ctx, jwksURL) {
		// We set a timeout because otherwise Register will keep trying in case of errors
		// It is longer than the 30 seconds the HTTP client waits for a slow response, and a caller that disconnects must not end it earlier, since a failed registration throws the fetch away
		registerCtx, registerCancel := context.WithTimeout(context.WithoutCancel(ctx), 35*time.Second)
		defer registerCancel()

		// We need to register the URL
		err := a.jwksCache.Register(registerCtx, jwksURL,
			jwkfetch.WithMaxInterval(24*time.Hour),
			jwkfetch.WithMinInterval(15*time.Minute),
			jwkfetch.WithWaitReady(true),
		)
		// In case of race conditions (two goroutines calling jwkCache.Register at the same time), it's possible we can get a conflict anyways, so we ignore that error
		if err != nil && !errors.Is(err, httprc.ErrResourceAlreadyExists()) {
			// The cache would wait for the minimum interval before it fetches again, so the URL is registered anew by the next request instead
			// The timeout only matters during a shutdown, when the cache no longer answers
			unregisterCtx, unregisterCancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer unregisterCancel()
			_ = a.jwksCache.Unregister(unregisterCtx, jwksURL)
			return nil, fmt.Errorf("failed to register JWK set: %w", err)
		}
	}

	// The keys must not change between checking them and verifying with them, so this is not a set that follows the cache
	jwks, err := a.jwksCache.Lookup(ctx, jwksURL)
	if err != nil {
		return nil, fmt.Errorf("failed to get cached JWK set: %w", err)
	}

	return jwks, nil
}
