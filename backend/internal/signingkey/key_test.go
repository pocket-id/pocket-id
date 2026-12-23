package signingkey

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/lestrrat-go/jwx/v4/jwt"
	fositejwt "github.com/pocket-id/fosite/v2/token/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func newTestEnv(t *testing.T) (*gorm.DB, *common.EnvConfigSchema, string) {
	t.Helper()

	db := testutils.NewDatabaseForTest(t)
	instanceID, err := instanceid.Load(t.Context(), db)
	require.NoError(t, err)
	envConfig := &common.EnvConfigSchema{
		AppURL:        "https://test.example.com",
		EncryptionKey: []byte("0123456789abcdef0123456789abcdef"),
	}
	return db, envConfig, instanceID
}

func storeKey(t *testing.T, db *gorm.DB, envConfig *common.EnvConfigSchema, instanceID string, rawKey any) string {
	t.Helper()

	key, err := jwkutils.ImportRawKey(rawKey, "", "")
	require.NoError(t, err)
	provider, err := jwkutils.GetKeyProvider(db, envConfig, instanceID)
	require.NoError(t, err)
	require.NoError(t, provider.ReplaceKey(t.Context(), key))

	keyID, ok := key.KeyID()
	require.True(t, ok)
	return keyID
}

func publicKeyFromJWKS(t *testing.T, k *Key) jwk.Key {
	t.Helper()

	jwks, err := k.PublicJWKS(nil)
	require.NoError(t, err)
	set, err := jwk.Parse(jwks)
	require.NoError(t, err)
	require.Equal(t, 1, set.Len())
	publicKey, ok := set.Key(0)
	require.True(t, ok)

	isPrivate, err := jwk.IsPrivateKey(publicKey)
	require.NoError(t, err)
	require.False(t, isPrivate, "the JWKS must only publish the public key")
	return publicKey
}

// keyIDsByAlg returns the key ID of the key that signs for each algorithm
func keyIDsByAlg(k *Key) map[string]string {
	keyIDs := make(map[string]string)
	for _, key := range k.SigningKeys().All() {
		alg, _ := key.Algorithm()
		if _, ok := keyIDs[alg.String()]; !ok {
			keyIDs[alg.String()], _ = key.KeyID()
		}
	}
	return keyIDs
}

func verificationKeyIDs(k *Key) []string {
	set := k.VerificationKeys()
	keyIDs := make([]string, set.Len())
	for i := range keyIDs {
		key, _ := set.Key(i)
		keyIDs[i], _ = key.KeyID()
	}
	return keyIDs
}

func TestLoad(t *testing.T) {
	t.Run("generates and stores a key for every algorithm", func(t *testing.T) {
		db, envConfig, instanceID := newTestEnv(t)

		k, err := Load(t.Context(), db, envConfig, instanceID)
		require.NoError(t, err)

		alg, err := k.GetKeyAlg()
		require.NoError(t, err)
		assert.Equal(t, jwa.RS256().String(), alg.String())
		firstKey, _ := k.SigningKeys().Key(0)
		firstAlg, _ := firstKey.Algorithm()
		assert.Equal(t, jwa.RS256().String(), firstAlg.String(), "the default key must sign tokens that ask for no algorithm")
		keyIDs := keyIDsByAlg(k)
		assert.Len(t, keyIDs, len(algorithms))
		for _, alg := range algorithms {
			assert.Contains(t, keyIDs, alg.String())
		}

		assert.Equal(t, []string{"RS256", "PS256", "ES256", "ES384", "ML-DSA-65", "ML-DSA-87"}, k.Algorithms())

		// Only the default key is published, so clients that can't parse other key types keep working
		publicKey := publicKeyFromJWKS(t, k)
		publicKeyID, _ := publicKey.KeyID()
		assert.Equal(t, keyIDs[jwa.RS256().String()], publicKeyID)

		// A client's algorithm adds its key to the default one
		jwksJSON, err := k.PublicJWKS([]string{"ML-DSA-65"})
		require.NoError(t, err)
		jwks, err := jwk.Parse(jwksJSON)
		require.NoError(t, err)
		var published []string
		for i := range jwks.Len() {
			key, _ := jwks.Key(i)
			keyID, _ := key.KeyID()
			published = append(published, keyID)
		}
		assert.Equal(t, []string{keyIDs["RS256"], keyIDs["ML-DSA-65"]}, published)

		reloaded, err := Load(t.Context(), db, envConfig, instanceID)
		require.NoError(t, err)
		assert.Equal(t, keyIDs, keyIDsByAlg(reloaded), "a second load must reuse the stored keys")
	})

	for name, rawKey := range map[string]func(t *testing.T) any{
		"ES256": func(t *testing.T) any {
			key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			require.NoError(t, err)
			return key
		},
		"EdDSA": func(t *testing.T) any {
			_, key, err := ed25519.GenerateKey(rand.Reader)
			require.NoError(t, err)
			return key
		},
	} {
		t.Run("loads a stored "+name+" key", func(t *testing.T) {
			db, envConfig, instanceID := newTestEnv(t)
			storedKeyID := storeKey(t, db, envConfig, instanceID, rawKey(t))

			k, err := Load(t.Context(), db, envConfig, instanceID)
			require.NoError(t, err)

			alg, err := k.GetKeyAlg()
			require.NoError(t, err)
			assert.Equal(t, name, alg.String())
			assert.Equal(t, storedKeyID, keyIDsByAlg(k)[name], "the stored key must stay the only key for its algorithm")
			assert.Equal(t, name, k.Algorithms()[0], "discovery must list the default key's algorithm first")
			assert.Contains(t, k.Algorithms(), "RS256")

			publicKey := publicKeyFromJWKS(t, k)
			keyID, _ := publicKey.KeyID()
			assert.Equal(t, storedKeyID, keyID)
			publicAlg, ok := publicKey.Algorithm()
			require.True(t, ok)
			assert.Equal(t, name, publicAlg.String())
		})
	}
}

func TestRotate(t *testing.T) {
	db, envConfig, instanceID := newTestEnv(t)
	k, err := Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)
	firstKeyIDs := keyIDsByAlg(k)

	// A rotation signs with new keys but keeps verifying with the replaced ones
	require.NoError(t, Rotate(t.Context(), db, envConfig, instanceID, jwa.RS256().String(), "", false))
	k, err = Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)
	secondKeyIDs := keyIDsByAlg(k)
	assert.Len(t, secondKeyIDs, len(algorithms))
	for alg, keyID := range firstKeyIDs {
		assert.NotEqual(t, keyID, secondKeyIDs[alg], "%s must sign with a new key", alg)
		assert.Contains(t, verificationKeyIDs(k), keyID, "the replaced %s key must still verify", alg)
	}

	// The JWKS publishes the replaced default key after the new one, so clients can verify tokens signed before the rotation
	jwksJSON, err := k.PublicJWKS(nil)
	require.NoError(t, err)
	jwks, err := jwk.Parse(jwksJSON)
	require.NoError(t, err)
	require.Equal(t, 2, jwks.Len())
	newKey, _ := jwks.Key(0)
	newKeyID, _ := newKey.KeyID()
	assert.Equal(t, secondKeyIDs[jwa.RS256().String()], newKeyID)
	replacedKey, _ := jwks.Key(1)
	replacedKeyID, _ := replacedKey.KeyID()
	assert.Equal(t, firstKeyIDs[jwa.RS256().String()], replacedKeyID)

	// The next rotation drops the keys the previous one replaced
	require.NoError(t, Rotate(t.Context(), db, envConfig, instanceID, jwa.ES384().String(), "", false))
	k, err = Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)
	alg, err := k.GetKeyAlg()
	require.NoError(t, err)
	assert.Equal(t, jwa.ES384().String(), alg.String())
	assert.Len(t, keyIDsByAlg(k), len(algorithms))
	for alg, keyID := range firstKeyIDs {
		assert.NotContains(t, verificationKeyIDs(k), keyID, "the %s key of the first generation must be gone", alg)
	}
	for alg, keyID := range secondKeyIDs {
		assert.Contains(t, verificationKeyIDs(k), keyID, "the replaced %s key must still verify", alg)
	}
}

func TestRotateRetiresALegacyDefaultKey(t *testing.T) {
	db, envConfig, instanceID := newTestEnv(t)
	_, rawKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	legacyKeyID := storeKey(t, db, envConfig, instanceID, rawKey)
	_, err = Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)

	// The first rotation keeps the replaced EdDSA key for verification and the second one drops it
	require.NoError(t, Rotate(t.Context(), db, envConfig, instanceID, jwa.RS256().String(), "", false))
	k, err := Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)
	assert.Contains(t, verificationKeyIDs(k), legacyKeyID)

	require.NoError(t, Rotate(t.Context(), db, envConfig, instanceID, jwa.RS256().String(), "", false))
	k, err = Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)
	assert.NotContains(t, verificationKeyIDs(k), legacyKeyID)
}

func TestRotateDiscardsKeysItCannotRead(t *testing.T) {
	db, envConfig, instanceID := newTestEnv(t)
	k, err := Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)
	oldKeyIDs := verificationKeyIDs(k)

	// A restored row that no longer decodes keeps a plain rotation from reading the keys it would retain
	require.NoError(t, db.Exec(`UPDATE kv SET value = 'not base64' WHERE key = ?`, jwkutils.PrivateKeyDBKey).Error)
	require.Error(t, Rotate(t.Context(), db, envConfig, instanceID, jwa.RS256().String(), "", false))

	require.NoError(t, Rotate(t.Context(), db, envConfig, instanceID, jwa.RS256().String(), "", true))
	k, err = Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)
	assert.Len(t, verificationKeyIDs(k), len(algorithms), "only the new keys must verify")
	for _, keyID := range oldKeyIDs {
		assert.NotContains(t, verificationKeyIDs(k), keyID)
	}
}

func TestSigningKeysMatchVerificationKeys(t *testing.T) {
	db, envConfig, instanceID := newTestEnv(t)
	k, err := Load(t.Context(), db, envConfig, instanceID)
	require.NoError(t, err)

	// Fosite signs with the private keys, while the end session endpoint verifies with the public keys, so both must agree on every key
	signer := &fositejwt.DefaultSigner{GetPrivateKey: func(context.Context) (any, error) { return k.SigningKeys(), nil }}
	for _, alg := range algorithms {
		t.Run(alg.String(), func(t *testing.T) {
			claims := fositejwt.MapClaims{"sub": "alice", "exp": time.Now().Add(time.Hour).Unix()}
			signed, _, err := signer.Generate(t.Context(), claims, &fositejwt.Headers{Extra: map[string]any{"alg": alg.String()}})
			require.NoError(t, err)

			decoded, err := signer.Decode(t.Context(), signed)
			require.NoError(t, err)
			assert.Equal(t, alg.String(), decoded.Header["alg"])

			token, err := jwt.ParseString(signed, jwt.WithKeySet(k.VerificationKeys()))
			require.NoError(t, err)
			subject, _ := token.Subject()
			assert.Equal(t, "alice", subject)
		})
	}
}
