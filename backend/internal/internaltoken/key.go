// Package internaltoken signs and verifies the JWTs that only Pocket ID issues and verifies, such as the known-browser cookie
// Each kind of token has its own HS256 key, derived from INTERNAL_TOKEN_SECRET, which no JWKS ever publishes, unlike the asymmetric key in the signingkey package
// Anything that holds the secret can mint these tokens as well as verify them, so it must never be shared with anything but the Pocket ID replicas
package internaltoken

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"

	"github.com/pocket-id/pocket-id/backend/internal/common"
)

// Purpose names a kind of internal token, which gets its own key and its own "typ" header, so a token of one kind is never accepted as another
type Purpose string

const (
	// PurposeKnownBrowser is the purpose of the cookie that recognizes a browser a user signed in with before
	PurposeKnownBrowser Purpose = "known-browser"
)

// Key signs and verifies the internal tokens of one purpose
type Key struct {
	key    []byte
	typ    string
	appURL string
}

// NewKey derives the key for the purpose's tokens from secret, which is the value of INTERNAL_TOKEN_SECRET
// The tokens are issued by and for appURL, so a token that another Pocket ID instance with the same secret issued is rejected as well
func NewKey(secret string, purpose Purpose, appURL string) (*Key, error) {
	if len(secret) < common.InternalTokenSecretMinLength {
		return nil, fmt.Errorf("the internal token secret must be at least %d characters long", common.InternalTokenSecretMinLength)
	}
	if purpose == "" {
		return nil, errors.New("the purpose of internal tokens is required")
	}
	if appURL == "" {
		return nil, errors.New("the app URL is required for internal tokens")
	}

	key, err := deriveKey(secret, purpose)
	if err != nil {
		return nil, fmt.Errorf("failed to derive the key for %s tokens: %w", purpose, err)
	}

	return &Key{
		key: key,
		// RFC 8725 recommends explicit typing with a media type, from which the "application/" prefix is dropped
		typ:    string(purpose) + "+jwt",
		appURL: appURL,
	}, nil
}

// deriveKey derives the 256-bit HS256 key of the purpose with HKDF-SHA256, using the purpose as the context so that no two purposes share a key
// Note: changing the derivation is a breaking change, since it invalidates every internal token issued before
func deriveKey(secret string, purpose Purpose) ([]byte, error) {
	return hkdf.Key(sha256.New, []byte(secret), nil, "pocketid/internal-token/"+string(purpose), sha256.Size)
}

// Sign signs the token after setting its issuer and audience to Pocket ID and its "typ" header to the type of the purpose
func (k *Key) Sign(token jwt.Token) (string, error) {
	// The issuer and audience are always set here, so no caller can issue a token that Parse would reject or that is meant for anything but this instance
	err := token.Set(jwt.IssuerKey, k.appURL)
	if err != nil {
		return "", fmt.Errorf("failed to set the issuer: %w", err)
	}
	err = token.Set(jwt.AudienceKey, []string{k.appURL})
	if err != nil {
		return "", fmt.Errorf("failed to set the audience: %w", err)
	}

	headers := jws.NewHeaders()
	err = headers.Set(jws.TypeKey, k.typ)
	if err != nil {
		return "", fmt.Errorf("failed to set the type header: %w", err)
	}

	signed, err := jwt.Sign(token, jwt.WithKey(jwa.HS256(), k.key, jws.WithProtectedHeaders(headers)))
	if err != nil {
		return "", fmt.Errorf("failed to sign the token: %w", err)
	}
	return string(signed), nil
}

// Parse verifies the token's signature, algorithm, type, issuer and audience, then validates its expiration and the other claims that opts ask for
// Every internal token must expire, so a token without an expiration is rejected
func (k *Key) Parse(token string, opts ...jwt.ValidateOption) (jwt.Token, error) {
	parseOpts := make([]jwt.ParseOption, 0, len(opts)+5)
	parseOpts = append(parseOpts,
		jwt.WithKeyProvider(jws.KeyProviderFunc(k.fetchKey)),
		jwt.WithValidate(true),
		jwt.WithIssuer(k.appURL),
		jwt.WithAudience(k.appURL),
		jwt.WithRequiredClaim(jwt.ExpirationKey),
	)
	for _, opt := range opts {
		parseOpts = append(parseOpts, opt)
	}

	parsed, err := jwt.ParseString(token, parseOpts...)
	if err != nil {
		return nil, fmt.Errorf("failed to verify %s token: %w", k.typ, err)
	}
	return parsed, nil
}

// fetchKey hands out the key only for a token of the purpose's type, and jws.Verify then also requires the token's "alg" header to be HS256
func (k *Key) fetchKey(_ context.Context, sink jws.KeySink, sig *jws.Signature, _ *jws.Message) error {
	typ, _ := sig.ProtectedHeaders().Type()
	if typ != k.typ {
		return fmt.Errorf("token type '%s' is not '%s'", typ, k.typ)
	}

	sink.Key(jwa.HS256(), k.key)
	return nil
}
