package internaltoken

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testSecret = "0123456789abcdef0123456789abcdef"
	testAppURL = "https://pocket-id.example.com"
)

func newTestKey(t *testing.T) *Key {
	t.Helper()
	key, err := NewKey(testSecret, PurposeKnownBrowser, testAppURL)
	require.NoError(t, err)
	return key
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

func TestNewKey(t *testing.T) {
	t.Run("rejects a short secret", func(t *testing.T) {
		_, err := NewKey(testSecret[:31], PurposeKnownBrowser, testAppURL)
		require.ErrorContains(t, err, "at least 32 characters")
	})

	t.Run("requires a purpose and an app URL", func(t *testing.T) {
		_, err := NewKey(testSecret, "", testAppURL)
		require.Error(t, err)
		_, err = NewKey(testSecret, PurposeKnownBrowser, "")
		require.Error(t, err)
	})

	t.Run("derives the key with HKDF-SHA256 and the purpose as context", func(t *testing.T) {
		// The expected value was computed independently with HKDF-SHA256 (RFC 5869), no salt, and the info "pocketid/internal-token/known-browser"
		// If this test fails, the derivation changed, which invalidates every internal token issued before
		key := newTestKey(t)
		assert.Equal(t, "3f9610020d0e0e61b74e11fbfe61dfdc93eb69c3937f796372ae86cc76057518", hex.EncodeToString(key.key))
	})

	t.Run("gives each purpose and secret its own key", func(t *testing.T) {
		key := newTestKey(t)

		other, err := NewKey(testSecret, Purpose("other"), testAppURL)
		require.NoError(t, err)
		assert.NotEqual(t, key.key, other.key)

		otherSecret, err := NewKey("fedcba9876543210fedcba9876543210", PurposeKnownBrowser, testAppURL)
		require.NoError(t, err)
		assert.NotEqual(t, key.key, otherSecret.key)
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
	_, err := key.Parse(signRaw(t, prepared(t, key), jwa.HS256(), key.key, key.typ))
	require.NoError(t, err, "a token signed like Sign does must be accepted")

	t.Run("a token of another purpose", func(t *testing.T) {
		other, err := NewKey(testSecret, Purpose("other"), testAppURL)
		require.NoError(t, err)
		signed, err := other.Sign(newTestToken(t))
		require.NoError(t, err)
		_, err = key.Parse(signed)
		require.Error(t, err)

		// Even with the key of this purpose, the type of another one is rejected
		_, err = key.Parse(signRaw(t, prepared(t, key), jwa.HS256(), key.key, "other+jwt"))
		require.Error(t, err)
	})

	t.Run("a token without a type", func(t *testing.T) {
		_, err := key.Parse(signRaw(t, prepared(t, key), jwa.HS256(), key.key, ""))
		require.Error(t, err)
	})

	t.Run("a token signed with another secret", func(t *testing.T) {
		other, err := NewKey("fedcba9876543210fedcba9876543210", PurposeKnownBrowser, testAppURL)
		require.NoError(t, err)
		signed, err := other.Sign(newTestToken(t))
		require.NoError(t, err)
		_, err = key.Parse(signed)
		require.Error(t, err)
	})

	t.Run("a token for another instance", func(t *testing.T) {
		other, err := NewKey(testSecret, PurposeKnownBrowser, "https://other.example.com")
		require.NoError(t, err)
		signed, err := other.Sign(newTestToken(t))
		require.NoError(t, err)
		_, err = key.Parse(signed)
		require.Error(t, err)
	})

	t.Run("a token signed with another algorithm and the same key", func(t *testing.T) {
		for _, alg := range []jwa.SignatureAlgorithm{jwa.HS384(), jwa.HS512()} {
			_, err := key.Parse(signRaw(t, prepared(t, key), alg, key.key, key.typ))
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
				_, err := key.Parse(signRaw(t, token, jwa.HS256(), key.key, key.typ))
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
