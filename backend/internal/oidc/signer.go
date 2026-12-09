package oidc

import (
	"errors"
	"fmt"

	"github.com/lestrrat-go/jwx/v4/jwk"
)

// SigningKeyFromSigner wraps the raw signing key in a JSON Web Key that carries the
// key's algorithm and key ID.
//
// Given a raw key, fosite's DefaultSigner picks the JOSE algorithm from the Go key type
// alone, so every *rsa.PrivateKey would be signed with RS256. The algorithm on the JSON
// Web Key makes it sign with the key's own algorithm, such as RS384 or RS512, and the key
// ID becomes the token's "kid" header.
func SigningKeyFromSigner(signer TokenSigner) (jwk.Key, error) {
	rawKey := signer.GetPrivateKey()
	if rawKey == nil {
		return nil, errors.New("signing key is not available")
	}

	alg, err := signer.GetKeyAlg()
	if err != nil {
		return nil, err
	}

	signingKey, err := jwk.Import[jwk.Key](rawKey)
	if err != nil {
		return nil, fmt.Errorf("failed to import signing key: %w", err)
	}

	err = signingKey.Set(jwk.AlgorithmKey, alg)
	if err != nil {
		return nil, fmt.Errorf("failed to set the signing key's algorithm: %w", err)
	}

	if keyID, ok := signer.GetKeyID(); ok {
		err = signingKey.Set(jwk.KeyIDKey, keyID)
		if err != nil {
			return nil, fmt.Errorf("failed to set the signing key's ID: %w", err)
		}
	}

	return signingKey, nil
}
