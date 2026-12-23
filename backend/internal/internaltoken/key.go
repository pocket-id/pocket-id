// Package internaltoken signs and verifies the JWTs that only Pocket ID issues and verifies, such as the known-browser cookie
// Each kind of token has its own HS256 key, derived from a secret that is generated once per instance and stored encrypted like the signing key, and no JWKS ever publishes it
// Anything that holds the secret can mint these tokens as well as verify them, so it never leaves Pocket ID
// The access tokens of Pocket ID's own API are internal tokens too, but Fosite signs them, so it only takes their key from here
package internaltoken

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
)

// Purpose names a kind of internal token, which gets its own key and its own "typ" header, so a token of one kind is never accepted as another
type Purpose string

const (
	// PurposeKnownBrowser is the purpose of the cookie that recognizes a browser a user signed in with before
	PurposeKnownBrowser Purpose = "known-browser"
	// PurposeAPIAccessToken is the purpose of the access tokens of Pocket ID's own API
	PurposeAPIAccessToken Purpose = "api-access-token"
	// PurposeEmailRelease is the purpose of the emailed links that remove an unconfirmed email from the account it was entered for
	PurposeEmailRelease Purpose = "email-release"
)

// Keys owns the instance's internal token secret, and derives the key of each purpose from it
type Keys struct {
	db        *gorm.DB
	envConfig *common.EnvConfigSchema
	// secret is replaced as a whole when the E2E reset reloads it, so every token is signed or verified with either the old or the new one
	secret atomic.Pointer[[]byte]
}

// Load loads the secret stored for the instance, generating and storing one when there is none yet
func Load(ctx context.Context, db *gorm.DB, envConfig *common.EnvConfigSchema, instanceID string) (*Keys, error) {
	k := &Keys{db: db, envConfig: envConfig}
	err := k.Reload(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	return k, nil
}

// Reload replaces the secret with the one stored for the instance
// The stored secret is encrypted with a key derived from the instance ID, which the E2E reset switches to a fixed value
func (k *Keys) Reload(ctx context.Context, instanceID string) error {
	// The secret is the row that was named the session key when it signed the browser session directly, so existing instances keep theirs
	provider, err := jwkutils.GetSessionKeyProvider(k.db, k.envConfig, instanceID)
	if err != nil {
		return fmt.Errorf("failed to get the internal token secret provider: %w", err)
	}

	key, err := jwkutils.LoadOrGenerateKey(ctx, provider, jwkutils.GenerateSessionKey)
	if err != nil {
		return fmt.Errorf("error loading the internal token secret: %w", err)
	}

	secret, err := secretFromKey(key)
	if err != nil {
		return fmt.Errorf("the internal token secret is not valid: %w", err)
	}

	k.secret.Store(&secret)
	return nil
}

// secretFromKey returns the key material of the stored secret, which is a symmetric JWK
func secretFromKey(key jwk.Key) ([]byte, error) {
	if key.KeyType() != jwa.OctetSeq() {
		return nil, errors.New("key object is not a symmetric key")
	}

	secret, err := jwk.Export[[]byte](key)
	if err != nil {
		return nil, fmt.Errorf("failed to export the key material: %w", err)
	}
	if len(secret) < 32 {
		return nil, errors.New("the key material must be at least 32 bytes long")
	}

	return secret, nil
}

// Key returns the key that signs and verifies the internal tokens of the purpose, which are issued by and for appURL
// A token that another Pocket ID instance issued is rejected even if it had the same secret, because its issuer and audience don't match
func (k *Keys) Key(purpose Purpose, appURL string) (*Key, error) {
	if purpose == "" {
		return nil, errors.New("the purpose of internal tokens is required")
	}
	if appURL == "" {
		return nil, errors.New("the app URL is required for internal tokens")
	}

	return &Key{
		keys:    k,
		purpose: purpose,
		// RFC 8725 recommends explicit typing with a media type, from which the "application/" prefix is dropped
		typ:    string(purpose) + "+jwt",
		appURL: appURL,
	}, nil
}

// HMACKey derives the HS256 key of the purpose from the current secret, which is cheap enough to do for every token
// Key uses it for the tokens it signs itself, and the oidc package for the access tokens of Pocket ID's own API, which Fosite signs
func (k *Keys) HMACKey(purpose Purpose) ([]byte, error) {
	key, err := deriveKey(*k.secret.Load(), purpose)
	if err != nil {
		return nil, fmt.Errorf("failed to derive the key for %s tokens: %w", purpose, err)
	}
	return key, nil
}

// deriveKey derives the 256-bit HS256 key of the purpose with HKDF-SHA256, using the purpose as the context so that no two purposes share a key
// Note: changing the derivation is a breaking change, since it invalidates every internal token issued before
func deriveKey(secret []byte, purpose Purpose) ([]byte, error) {
	return hkdf.Key(sha256.New, secret, nil, "pocketid/internal-token/"+string(purpose), sha256.Size)
}

// Key signs and verifies the internal tokens of one purpose
type Key struct {
	keys    *Keys
	purpose Purpose
	typ     string
	appURL  string
}

// Sign signs the token after setting its issuer and audience to Pocket ID and its "typ" header to the type of the purpose
func (k *Key) Sign(token jwt.Token) (string, error) {
	key, err := k.keys.HMACKey(k.purpose)
	if err != nil {
		return "", err
	}

	// The issuer and audience are always set here, so no caller can issue a token that Parse would reject or that is meant for anything but this instance
	err = token.Set(jwt.IssuerKey, k.appURL)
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

	signed, err := jwt.Sign(token, jwt.WithKey(jwa.HS256(), key, jws.WithProtectedHeaders(headers)))
	if err != nil {
		return "", fmt.Errorf("failed to sign the token: %w", err)
	}
	return string(signed), nil
}

// Parse verifies the token's signature, algorithm, type, issuer and audience, then validates its expiration and the other claims that opts ask for
// Every internal token must expire, so a token without an expiration is rejected
func (k *Key) Parse(token string, opts ...jwt.ValidateOption) (jwt.Token, error) {
	key, err := k.keys.HMACKey(k.purpose)
	if err != nil {
		return nil, err
	}

	// The key is handed out only for a token of the purpose's type, and jws.Verify then also requires the token's "alg" header to be HS256
	keyProvider := jws.KeyProviderFunc(func(_ context.Context, sink jws.KeySink, sig *jws.Signature, _ *jws.Message) error {
		typ, _ := sig.ProtectedHeaders().Type()
		if typ != k.typ {
			return fmt.Errorf("token type '%s' is not '%s'", typ, k.typ)
		}
		sink.Key(jwa.HS256(), key)
		return nil
	})

	parseOpts := make([]jwt.ParseOption, 0, len(opts)+5)
	parseOpts = append(parseOpts,
		jwt.WithKeyProvider(keyProvider),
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
