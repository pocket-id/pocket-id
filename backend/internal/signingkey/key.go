// Package signingkey owns the instance's asymmetric keys, which sign the tokens that are verified outside Pocket ID, such as ID tokens, access tokens and logout tokens
package signingkey

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
)

// algorithms are the algorithms the instance always holds a signing key for, so a client can switch to any of them without waiting for a new key
// The client DTO's validation lists them too
var algorithms = []jwa.SignatureAlgorithm{jwa.RS256(), jwa.PS256(), jwa.ES256(), jwa.ES384(), jwa.MLDSA65(), jwa.MLDSA87()}

type Key struct {
	db        *gorm.DB
	envConfig *common.EnvConfigSchema

	// keys holds the default key first, then the other keys, where the first key of each algorithm signs and the later ones, which a rotation replaced, only verify
	keys             []jwk.Key
	signingKeys      *jose.JSONWebKeySet
	verificationKeys jwk.Set
}

// Load loads the keys stored for the instance, generating and storing the missing ones
func Load(ctx context.Context, db *gorm.DB, envConfig *common.EnvConfigSchema, instanceID string) (*Key, error) {
	k := &Key{db: db, envConfig: envConfig}
	err := k.Reload(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	return k, nil
}

// Reload replaces the keys with the ones stored for the instance, generating and storing the missing ones
// The stored keys are encrypted with a key derived from the instance ID, which the E2E reset switches to a fixed value
func (k *Key) Reload(ctx context.Context, instanceID string) error {
	// The default key signs the tokens of every client that asks for no specific algorithm
	provider, err := jwkutils.GetKeyProvider(k.db, k.envConfig, instanceID)
	if err != nil {
		return fmt.Errorf("failed to get key provider: %w", err)
	}
	defaultKey, err := jwkutils.LoadOrGenerateKey(ctx, provider, func() (jwk.Key, error) {
		return jwkutils.GenerateKey(jwa.RS256().String(), "")
	})
	if err != nil {
		return fmt.Errorf("error loading signing key: %w", err)
	}
	defaultAlg, ok := defaultKey.Algorithm()
	if !ok {
		return errors.New("signing key does not contain an algorithm")
	}

	// The other keys cover the remaining algorithms, and storing them before any use lets every replica load the same keys
	setProvider, err := jwkutils.GetKeySetProvider(k.db, k.envConfig, instanceID)
	if err != nil {
		return fmt.Errorf("failed to get key set provider: %w", err)
	}
	others, err := setProvider.UpdateKeySet(ctx, func(set jwk.Set) (bool, error) {
		return addMissingKeys(set, defaultAlg.String())
	})
	if err != nil {
		return fmt.Errorf("error loading signing keys: %w", err)
	}

	return k.set(append([]jwk.Key{defaultKey}, keysOf(others)...))
}

// Rotate replaces every signing key, with a default key for alg, and keeps the replaced keys for verification until the next rotation unless discard is set
// Discarding never reads the stored keys, so it also replaces keys that can no longer be read
// Replicas only load the keys when they start, so it must run while none is running
func Rotate(ctx context.Context, db *gorm.DB, envConfig *common.EnvConfigSchema, instanceID string, alg string, crv string, discard bool) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		provider, err := jwkutils.GetKeyProvider(tx, envConfig, instanceID)
		if err != nil {
			return fmt.Errorf("failed to get key provider: %w", err)
		}
		setProvider, err := jwkutils.GetKeySetProvider(tx, envConfig, instanceID)
		if err != nil {
			return fmt.Errorf("failed to get key set provider: %w", err)
		}

		// Load the keys that signed until now, unless they are discarded
		// Only the default key signs with a legacy algorithm, so a legacy key in the set is one an earlier rotation replaced
		var current []jwk.Key
		if !discard {
			oldDefaultKey, err := provider.LoadKey(ctx)
			if err != nil {
				return fmt.Errorf("failed to load signing key: %w", err)
			}
			if oldDefaultKey != nil {
				current = append(current, oldDefaultKey)
			}
			oldOthers, err := setProvider.LoadKeySet(ctx)
			if err != nil {
				return fmt.Errorf("failed to load signing keys: %w", err)
			}
			for _, key := range keysOf(oldOthers) {
				keyAlg, _ := key.Algorithm()
				if slices.ContainsFunc(algorithms, func(alg jwa.SignatureAlgorithm) bool { return alg.String() == keyAlg.String() }) {
					current = append(current, key)
				}
			}
		}

		// Generate a new key for every algorithm
		defaultKey, err := jwkutils.GenerateKey(alg, crv)
		if err != nil {
			return fmt.Errorf("failed to generate key: %w", err)
		}
		others := jwk.NewSet()
		_, err = addMissingKeys(others, alg)
		if err != nil {
			return err
		}

		// Keep the keys that signed until now after the new ones, but drop the ones an earlier rotation replaced
		replaced := make(map[string]bool)
		for _, key := range current {
			keyAlg, _ := key.Algorithm()
			if replaced[keyAlg.String()] {
				continue
			}
			replaced[keyAlg.String()] = true
			err = others.AddKey(key)
			if err != nil {
				return fmt.Errorf("failed to keep replaced key: %w", err)
			}
		}

		// Store the new keys
		err = provider.ReplaceKey(ctx, defaultKey)
		if err != nil {
			return fmt.Errorf("failed to store new key: %w", err)
		}
		err = setProvider.ReplaceKeySet(ctx, others)
		if err != nil {
			return fmt.Errorf("failed to store new keys: %w", err)
		}
		return nil
	})
}

// addMissingKeys adds a new key for every algorithm that neither the default key nor the set has a key for, and reports whether it added one
func addMissingKeys(set jwk.Set, defaultAlg string) (bool, error) {
	covered := map[string]bool{defaultAlg: true}
	for _, key := range keysOf(set) {
		alg, _ := key.Algorithm()
		covered[alg.String()] = true
	}

	added := false
	for _, alg := range algorithms {
		if covered[alg.String()] {
			continue
		}
		key, err := jwkutils.GenerateKey(alg.String(), "")
		if err != nil {
			return false, fmt.Errorf("failed to generate %s key: %w", alg, err)
		}
		err = set.AddKey(key)
		if err != nil {
			return false, fmt.Errorf("failed to add %s key: %w", alg, err)
		}
		added = true
	}
	return added, nil
}

func keysOf(set jwk.Set) []jwk.Key {
	keys := make([]jwk.Key, set.Len())
	for i := range keys {
		keys[i], _ = set.Key(i)
	}
	return keys
}

func (k *Key) set(keys []jwk.Key) error {
	signingKeys := &jose.JSONWebKeySet{Keys: make([]jose.JSONWebKey, len(keys))}
	verificationKeys := jwk.NewSet()
	for i, key := range keys {
		err := validate(key)
		if err != nil {
			return fmt.Errorf("private key is not valid: %w", err)
		}

		// Fosite signs with go-jose, so each key is also kept as a go-jose key that carries its algorithm and key ID
		rawKey, err := jwk.Export[any](key)
		if err != nil {
			return fmt.Errorf("failed to export private key: %w", err)
		}
		alg, _ := key.Algorithm()
		keyID, _ := key.KeyID()
		signingKeys.Keys[i] = jose.JSONWebKey{Key: rawKey, KeyID: keyID, Algorithm: alg.String()}

		publicKey, err := key.PublicKey()
		if err != nil {
			return fmt.Errorf("failed to get public key: %w", err)
		}
		err = verificationKeys.AddKey(publicKey)
		if err != nil {
			return fmt.Errorf("failed to add public key: %w", err)
		}
	}

	k.keys = keys
	k.signingKeys = signingKeys
	k.verificationKeys = verificationKeys
	return nil
}

func validate(privateKey jwk.Key) error {
	err := privateKey.Validate()
	if err != nil {
		return fmt.Errorf("key object is invalid: %w", err)
	}
	keyID, ok := privateKey.KeyID()
	if !ok || keyID == "" {
		return errors.New("key object does not contain a key ID")
	}
	usage, ok := privateKey.KeyUsage()
	if !ok || usage != jwkutils.KeyUsageSigning {
		return errors.New("key object is not valid for signing")
	}
	ok, err = jwk.IsPrivateKey(privateKey)
	if err != nil || !ok {
		return errors.New("key object is not a private key")
	}
	if _, ok = privateKey.Algorithm(); !ok {
		return errors.New("key object does not contain an algorithm")
	}
	return nil
}

// GetKeyAlg returns the algorithm of the default key
func (k *Key) GetKeyAlg() (jwa.KeyAlgorithm, error) {
	alg, _ := k.keys[0].Algorithm()
	return alg, nil
}

// Algorithms returns the algorithms the instance signs with, the default key's first
func (k *Key) Algorithms() []string {
	defaultAlg, _ := k.keys[0].Algorithm()
	algs := []string{defaultAlg.String()}
	for _, alg := range algorithms {
		if alg.String() != defaultAlg.String() {
			algs = append(algs, alg.String())
		}
	}
	return algs
}

// SigningKeys returns every private key, default key first, so a signer picks the first key for the algorithm a token asks for
func (k *Key) SigningKeys() *jose.JSONWebKeySet {
	return k.signingKeys
}

// VerificationKeys returns the public keys of every key, including the unpublished ones and the ones a rotation replaced
func (k *Key) VerificationKeys() jwk.Set {
	return k.verificationKeys
}

// PublicJWKS returns the JSON-encoded JWKS with the public keys of the default algorithm and of algs, including the ones a rotation replaced
// Every other key stays unpublished, because some clients reject a JWKS that contains a key type they don't know, such as the AKP keys of ML-DSA
func (k *Key) PublicJWKS(algs []string) ([]byte, error) {
	defaultAlg, _ := k.keys[0].Algorithm()
	published := jwk.NewSet()
	for i := range k.verificationKeys.Len() {
		key, _ := k.verificationKeys.Key(i)
		alg, _ := key.Algorithm()
		if alg.String() != defaultAlg.String() && !slices.Contains(algs, alg.String()) {
			continue
		}
		err := published.AddKey(key)
		if err != nil {
			return nil, fmt.Errorf("failed to add public key to JWKS: %w", err)
		}
	}
	return json.Marshal(published)
}

// Sign signs the token with the signing key for alg, or with the default key when alg is empty
// It adds extra protected headers, and the key ID header that lets verifiers pick the key from the JWKS
func (k *Key) Sign(token jwt.Token, alg string, headers jws.Headers) (string, error) {
	i := slices.IndexFunc(k.keys, func(key jwk.Key) bool {
		keyAlg, _ := key.Algorithm()
		return alg == "" || keyAlg.String() == alg
	})
	if i < 0 {
		return "", fmt.Errorf("no signing key for algorithm %q", alg)
	}
	keyAlg, _ := k.keys[i].Algorithm()
	signed, err := jwt.Sign(token, jwt.WithKey(keyAlg, k.keys[i], jws.WithProtectedHeaders(headers)))
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}
	return string(signed), nil
}
