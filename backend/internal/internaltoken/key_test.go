package internaltoken

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

const (
	testSecret  = "0123456789abcdef0123456789abcdef"
	otherSecret = "fedcba9876543210fedcba9876543210"
	testAppURL  = "https://pocket-id.example.com"
)

func newTestKey(t *testing.T) *Key {
	t.Helper()
	return newTestKeyFor(t, []byte(testSecret), PurposeKnownBrowser, testAppURL)
}

func newTestKeyFor(t *testing.T, secret []byte, purpose Purpose, appURL string) *Key {
	t.Helper()
	key, err := NewKeysFromSecret(secret).Key(purpose, appURL)
	require.NoError(t, err)
	return key
}

// mustDerive returns the key the purpose's tokens are signed with, so tests can sign tokens that Sign never would
func mustDerive(t *testing.T, key *Key) []byte {
	t.Helper()
	derived, err := key.derive()
	require.NoError(t, err)
	return derived
}

func newTestEnv(t *testing.T) (*gorm.DB, *common.EnvConfigSchema, string) {
	t.Helper()
	db := testutils.NewDatabaseForTest(t)
	instanceID, err := instanceid.Load(t.Context(), db)
	require.NoError(t, err)
	return db, &common.EnvConfigSchema{EncryptionKey: []byte("0123456789abcdef0123456789abcdef")}, instanceID
}

// newTestToken builds a token with the claims every internal token needs, which Sign completes with the issuer and audience
func newTestToken(t *testing.T) jwt.Token {
	t.Helper()
	token, err := jwt.NewBuilder().Subject("user").IssuedAt(time.Now()).Expiration(time.Now().Add(time.Hour)).Build()
	require.NoError(t, err)
	return token
}

// signRaw signs the token as is with the headers and key given, so tests can produce tokens that Sign never would
func signRaw(t *testing.T, token jwt.Token, alg jwa.SignatureAlgorithm, key any, typ string) string {
	t.Helper()
	headers := jws.NewHeaders()
	if typ != "" {
		require.NoError(t, headers.Set(jws.TypeKey, typ))
	}
	signed, err := jwt.Sign(token, jwt.WithKey(alg, key, jws.WithProtectedHeaders(headers)))
	require.NoError(t, err)
	return string(signed)
}

func TestLoad(t *testing.T) {
	t.Run("generates a secret once and loads it again", func(t *testing.T) {
		db, envConfig, instanceID := newTestEnv(t)

		first, err := Load(t.Context(), db, envConfig, instanceID)
		require.NoError(t, err)
		firstKey, err := first.Key(PurposeKnownBrowser, testAppURL)
		require.NoError(t, err)
		signed, err := firstKey.Sign(newTestToken(t))
		require.NoError(t, err)

		// Another replica loads the stored secret, so it accepts the token
		second, err := Load(t.Context(), db, envConfig, instanceID)
		require.NoError(t, err)
		secondKey, err := second.Key(PurposeKnownBrowser, testAppURL)
		require.NoError(t, err)
		_, err = secondKey.Parse(signed)
		require.NoError(t, err)

		// The secret is stored encrypted, like the signing key
		provider, err := jwkutils.GetSessionKeyProvider(db, envConfig, instanceID)
		require.NoError(t, err)
		stored, err := provider.LoadKey(t.Context())
		require.NoError(t, err)
		require.NotNil(t, stored)
		raw, err := jwk.Export[[]byte](stored)
		require.NoError(t, err)
		assert.Equal(t, *first.secret.Load(), raw)
	})

	t.Run("a rotated secret invalidates the tokens signed before", func(t *testing.T) {
		db, envConfig, instanceID := newTestEnv(t)
		keys, err := Load(t.Context(), db, envConfig, instanceID)
		require.NoError(t, err)
		key, err := keys.Key(PurposeKnownBrowser, testAppURL)
		require.NoError(t, err)
		signed, err := key.Sign(newTestToken(t))
		require.NoError(t, err)

		// Keys handed out before the reload use the new secret too
		provider, err := jwkutils.GetSessionKeyProvider(db, envConfig, instanceID)
		require.NoError(t, err)
		rotated, err := jwkutils.GenerateSessionKey()
		require.NoError(t, err)
		require.NoError(t, provider.ReplaceKey(t.Context(), rotated))
		require.NoError(t, keys.Reload(t.Context(), instanceID))
		_, err = key.Parse(signed)
		require.Error(t, err)
	})

	t.Run("rejects a stored secret that isn't a long enough symmetric key", func(t *testing.T) {
		ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		for name, rawKey := range map[string]any{
			"asymmetric": ecKey,
			"too short":  make([]byte, 16),
		} {
			t.Run(name, func(t *testing.T) {
				db, envConfig, instanceID := newTestEnv(t)
				stored, err := jwkutils.ImportRawKey(rawKey, "", "")
				require.NoError(t, err)
				provider, err := jwkutils.GetSessionKeyProvider(db, envConfig, instanceID)
				require.NoError(t, err)
				require.NoError(t, provider.SaveKey(t.Context(), stored))

				_, err = Load(t.Context(), db, envConfig, instanceID)
				require.ErrorContains(t, err, "the internal token secret is not valid")
			})
		}
	})
}

func TestKey(t *testing.T) {
	keys := NewKeysFromSecret([]byte(testSecret))
	_, err := keys.Key("", testAppURL)
	require.Error(t, err)
	_, err = keys.Key(PurposeKnownBrowser, "")
	require.Error(t, err)

	var missing *Keys
	_, err = missing.Key(PurposeKnownBrowser, testAppURL)
	require.Error(t, err)
}

func TestDeriveKey(t *testing.T) {
	t.Run("derives the key with HKDF-SHA256 and the purpose as context", func(t *testing.T) {
		// The expected value was computed independently with HKDF-SHA256 (RFC 5869), no salt, and the info "pocketid/internal-token/known-browser"
		// If this test fails, the derivation changed, which invalidates every internal token issued before
		assert.Equal(t, "3f9610020d0e0e61b74e11fbfe61dfdc93eb69c3937f796372ae86cc76057518", hex.EncodeToString(mustDerive(t, newTestKey(t))))
	})

	t.Run("gives each purpose and secret its own key", func(t *testing.T) {
		key := mustDerive(t, newTestKey(t))
		assert.NotEqual(t, key, mustDerive(t, newTestKeyFor(t, []byte(testSecret), PurposeSession, testAppURL)))
		assert.NotEqual(t, key, mustDerive(t, newTestKeyFor(t, []byte(testSecret), Purpose("other"), testAppURL)))
		assert.NotEqual(t, key, mustDerive(t, newTestKeyFor(t, []byte(otherSecret), PurposeKnownBrowser, testAppURL)))
	})
}

func TestSignAndParse(t *testing.T) {
	key := newTestKey(t)

	signed, err := key.Sign(newTestToken(t))
	require.NoError(t, err)

	// The token is explicitly typed and signed with HS256
	msg, err := jws.Parse([]byte(signed))
	require.NoError(t, err)
	require.Len(t, msg.Signatures(), 1)
	headers := msg.Signatures()[0].ProtectedHeaders()
	typ, _ := headers.Type()
	assert.Equal(t, "known-browser+jwt", typ)
	alg, _ := headers.Algorithm()
	assert.Equal(t, jwa.HS256().String(), alg.String())
	_, hasKeyID := headers.KeyID()
	assert.False(t, hasKeyID, "internal tokens don't name a key that could be looked up in a JWKS")

	// Sign sets the issuer and audience, which Parse requires
	token, err := key.Parse(signed, jwt.WithSubject("user"))
	require.NoError(t, err)
	issuer, _ := token.Issuer()
	assert.Equal(t, testAppURL, issuer)
	audience, _ := token.Audience()
	assert.Equal(t, []string{testAppURL}, audience)

	// Options passed to Parse are validated as well
	_, err = key.Parse(signed, jwt.WithSubject("other"))
	require.Error(t, err)

	// Another replica with the same secret accepts the token
	replica := newTestKey(t)
	_, err = replica.Parse(signed)
	require.NoError(t, err)
}

func TestParseRejects(t *testing.T) {
	key := newTestKey(t)

	// The tokens below differ from this one in a single way, so each of them fails for the reason its test names
	_, err := key.Parse(signRaw(t, prepared(t, key), jwa.HS256(), mustDerive(t, key), key.typ))
	require.NoError(t, err, "a token signed like Sign does must be accepted")

	t.Run("a token of another purpose", func(t *testing.T) {
		other := newTestKeyFor(t, []byte(testSecret), Purpose("other"), testAppURL)
		signed, err := other.Sign(newTestToken(t))
		require.NoError(t, err)
		_, err = key.Parse(signed)
		require.Error(t, err)

		// Even with the key of this purpose, the type of another one is rejected
		_, err = key.Parse(signRaw(t, prepared(t, key), jwa.HS256(), mustDerive(t, key), "other+jwt"))
		require.Error(t, err)
	})

	t.Run("a token without a type", func(t *testing.T) {
		_, err := key.Parse(signRaw(t, prepared(t, key), jwa.HS256(), mustDerive(t, key), ""))
		require.Error(t, err)
	})

	t.Run("a token signed with another secret", func(t *testing.T) {
		other := newTestKeyFor(t, []byte(otherSecret), PurposeKnownBrowser, testAppURL)
		signed, err := other.Sign(newTestToken(t))
		require.NoError(t, err)
		_, err = key.Parse(signed)
		require.Error(t, err)
	})

	t.Run("a token for another instance", func(t *testing.T) {
		other := newTestKeyFor(t, []byte(testSecret), PurposeKnownBrowser, "https://other.example.com")
		signed, err := other.Sign(newTestToken(t))
		require.NoError(t, err)
		_, err = key.Parse(signed)
		require.Error(t, err)
	})

	t.Run("a token signed with another algorithm and the same key", func(t *testing.T) {
		for _, alg := range []jwa.SignatureAlgorithm{jwa.HS384(), jwa.HS512()} {
			_, err := key.Parse(signRaw(t, prepared(t, key), alg, mustDerive(t, key), key.typ))
			require.Error(t, err, alg.String())
		}
	})

	t.Run("an asymmetrically signed token", func(t *testing.T) {
		ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		_, err = key.Parse(signRaw(t, prepared(t, key), jwa.ES256(), ecKey, key.typ))
		require.Error(t, err)
	})

	t.Run("an unsigned token", func(t *testing.T) {
		unsigned, err := jwt.Sign(prepared(t, key), jwt.WithInsecureNoSignature())
		require.NoError(t, err)
		_, err = key.Parse(string(unsigned))
		require.Error(t, err)
	})

	t.Run("a token with invalid claims", func(t *testing.T) {
		for _, tt := range []struct {
			name  string
			claim string
			value any
		}{
			{"expired", jwt.ExpirationKey, time.Now().Add(-time.Minute)},
			{"missing expiration", jwt.ExpirationKey, nil},
			{"not yet valid", jwt.NotBeforeKey, time.Now().Add(time.Hour)},
			{"wrong issuer", jwt.IssuerKey, "https://other.example.com"},
			{"missing issuer", jwt.IssuerKey, nil},
			{"wrong audience", jwt.AudienceKey, []string{"https://other.example.com"}},
			{"missing audience", jwt.AudienceKey, nil},
		} {
			t.Run(tt.name, func(t *testing.T) {
				// Sign with the real key and type so validation, rather than the signature, rejects the token
				token := prepared(t, key)
				if tt.value == nil {
					require.NoError(t, token.Remove(tt.claim))
				} else {
					require.NoError(t, token.Set(tt.claim, tt.value))
				}
				_, err := key.Parse(signRaw(t, token, jwa.HS256(), mustDerive(t, key), key.typ))
				require.Error(t, err)
			})
		}
	})
}

// prepared returns a token with valid claims for the key, including the issuer and audience Sign would set
func prepared(t *testing.T, key *Key) jwt.Token {
	t.Helper()
	token := newTestToken(t)
	require.NoError(t, token.Set(jwt.IssuerKey, key.appURL))
	require.NoError(t, token.Set(jwt.AudienceKey, []string{key.appURL}))
	return token
}
