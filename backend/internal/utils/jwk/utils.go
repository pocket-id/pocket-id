package jwk

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwk"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/utils/crypto"
)

const (
	// KeyUsageSigning is the usage for the private keys, for the "use" property
	KeyUsageSigning = "sig"
)

// SessionKeyAlg returns the algorithm of the session key, which the keys of internal tokens are derived from
func SessionKeyAlg() jwa.SignatureAlgorithm {
	// Internal tokens are only consumed by Pocket ID itself, so they use faster symmetric keys that are kept private
	return jwa.HS256()
}

// EncodeJWK encodes a jwk.Key to a writable stream.
func EncodeJWK(w io.Writer, key jwk.Key) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(key)
}

// EncodeJWKBytes encodes a jwk.Key to a byte slice.
func EncodeJWKBytes(key jwk.Key) ([]byte, error) {
	b := &bytes.Buffer{}
	err := EncodeJWK(b, key)
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// LoadKeyEncryptionKey loads the key encryption key for JWKs
func LoadKeyEncryptionKey(envConfig *common.EnvConfigSchema, instanceID string) (kek []byte, err error) {
	// If there's no key, return
	if len(envConfig.EncryptionKey) == 0 {
		return nil, nil
	}

	// We need a 256-bit key for encryption with AES-GCM-256
	// The key is tied to a specific instance of Pocket ID
	// Note: changing the key derivation or the seed is a breaking change
	return crypto.DeriveKey(envConfig.EncryptionKey, "pocketid/"+instanceID+"/jwk-kek")
}

// ImportRawKey imports a crypto key in "raw" format (e.g. crypto.PrivateKey) into a jwk.Key.
// It also populates additional fields such as the key ID, usage, and alg.
func ImportRawKey(rawKey any, alg string, crv string) (jwk.Key, error) {
	key, err := jwk.Import[jwk.Key](rawKey)
	if err != nil {
		return nil, fmt.Errorf("failed to import generated private key: %w", err)
	}

	// Generate the key ID
	kid, err := generateRandomKeyID()
	if err != nil {
		return nil, fmt.Errorf("failed to generate key ID: %w", err)
	}
	_ = key.Set(jwk.KeyIDKey, kid)

	// Set other required fields
	_ = key.Set(jwk.KeyUsageKey, KeyUsageSigning)
	EnsureAlgInKey(key, alg, crv)

	return key, nil
}

// generateRandomKeyID generates a random key ID.
func generateRandomKeyID() (string, error) {
	buf := make([]byte, 8)
	_, err := io.ReadFull(rand.Reader, buf)
	if err != nil {
		return "", fmt.Errorf("failed to read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// EnsureAlgInKey ensures that the key contains an "alg" parameter (and "crv", if needed), set depending on the key type
func EnsureAlgInKey(key jwk.Key, alg string, crv string) {
	_, ok := key.Algorithm()
	if ok {
		// Algorithm is already set
		return
	}

	if alg != "" {
		_ = key.Set(jwk.AlgorithmKey, alg)
		if crv != "" {
			eca, ok := jwa.LookupEllipticCurveAlgorithm(crv)
			if ok {
				switch key.KeyType() {
				case jwa.EC():
					_ = key.Set(jwk.ECDSACrvKey, eca)
				case jwa.OKP():
					_ = key.Set(jwk.OKPCrvKey, eca)
				}
			}
		}
		return
	}

	// If we don't have an algorithm, set the default for the key type
	switch key.KeyType() {
	case jwa.RSA():
		// Default to RS256 for RSA keys
		_ = key.Set(jwk.AlgorithmKey, jwa.RS256())
	case jwa.EC():
		// Default to ES256 for ECDSA keys
		_ = key.Set(jwk.AlgorithmKey, jwa.ES256())
		_ = key.Set(jwk.ECDSACrvKey, jwa.P256())
	case jwa.OKP():
		// Default to EdDSA and Ed25519 for OKP keys
		_ = key.Set(jwk.AlgorithmKey, jwa.EdDSA())
		_ = key.Set(jwk.OKPCrvKey, jwa.Ed25519())
	case jwa.OctetSeq():
		// Default to HS256 for symmetric keys
		_ = key.Set(jwk.AlgorithmKey, jwa.HS256())
	}
}

// GenerateKey generates a new jwk.Key
func GenerateKey(alg string, crv string) (key jwk.Key, err error) {
	var rawKey any
	switch alg {
	case jwa.RS256().String(), jwa.PS256().String(), jwa.RS384().String():
		rawKey, err = rsa.GenerateKey(rand.Reader, 3072)
	case jwa.RS512().String():
		rawKey, err = rsa.GenerateKey(rand.Reader, 4096)
	case jwa.ES256().String():
		rawKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case jwa.ES384().String():
		rawKey, err = ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	case jwa.ES512().String():
		rawKey, err = ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	case jwa.MLDSA65().String():
		rawKey, err = mldsa.GenerateKey(mldsa.MLDSA65())
	case jwa.MLDSA87().String():
		rawKey, err = mldsa.GenerateKey(mldsa.MLDSA87())
	case jwa.EdDSA().String():
		switch crv {
		case jwa.Ed25519().String():
			_, rawKey, err = ed25519.GenerateKey(rand.Reader)
		default:
			return nil, errors.New("unsupported curve for EdDSA algorithm")
		}
	default:
		return nil, errors.New("unsupported key algorithm")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	// Import the raw key
	return ImportRawKey(rawKey, alg, crv)
}

// GenerateSessionKey generates a new session key, the secret that the keys of internal tokens are derived from
func GenerateSessionKey() (jwk.Key, error) {
	// Use HS256, which is based on SHA256
	rawKey := make([]byte, sha256.Size)
	_, err := io.ReadFull(rand.Reader, rawKey)
	if err != nil {
		return nil, fmt.Errorf("failed to generate session key: %w", err)
	}

	// Import the raw key
	return ImportRawKey(rawKey, SessionKeyAlg().String(), "")
}
