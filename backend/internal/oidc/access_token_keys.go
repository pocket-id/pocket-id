package oidc

import (
	"fmt"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwk"

	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
)

// accessTokenKeys returns the signing keys plus the HS256 key that signs the access tokens of Pocket ID's own API, which only Pocket ID verifies
func accessTokenKeys(signingKeys jwk.Set, keys *internaltoken.Keys) (jwk.Set, error) {
	// Derive the key for every token, so a secret that the E2E reset replaces applies right away
	secret, err := keys.HMACKey(internaltoken.PurposeAPIAccessToken)
	if err != nil {
		return nil, err
	}

	// The key ID and algorithm let Fosite verify a token with this key only when the token names both
	key, err := jwk.Import[jwk.Key](secret)
	if err != nil {
		return nil, fmt.Errorf("failed to import the internal access token key: %w", err)
	}
	err = key.Set(jwk.KeyIDKey, string(internaltoken.PurposeAPIAccessToken))
	if err != nil {
		return nil, fmt.Errorf("failed to set the internal access token key ID: %w", err)
	}
	err = key.Set(jwk.AlgorithmKey, jwa.HS256())
	if err != nil {
		return nil, fmt.Errorf("failed to set the internal access token key algorithm: %w", err)
	}

	// Add the key to a copy, because the shared set also signs ID tokens and backs the JWKS, neither of which may ever see it
	set, err := signingKeys.Clone()
	if err != nil {
		return nil, fmt.Errorf("failed to copy the signing keys: %w", err)
	}
	err = set.AddKey(key)
	if err != nil {
		return nil, fmt.Errorf("failed to add the internal access token key: %w", err)
	}
	return set, nil
}
