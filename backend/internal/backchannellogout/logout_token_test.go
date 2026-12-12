package backchannellogout

import (
	"testing"

	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
	"github.com/pocket-id/pocket-id/backend/internal/signingkey"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestGenerateLogoutToken(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	instanceID, err := instanceid.Load(t.Context(), db)
	require.NoError(t, err)
	key, err := signingkey.Load(t.Context(), db, &common.EnvConfigSchema{EncryptionKey: []byte("0123456789abcdef0123456789abcdef")}, instanceID)
	require.NoError(t, err)

	signer := NewTokenSigner(key, "https://test.example.com")
	signed, err := signer.GenerateLogoutToken("user-id", "client-id", "session-id", "")
	require.NoError(t, err)

	// The spec requires the typ header
	message, err := jws.Parse([]byte(signed))
	require.NoError(t, err)
	require.Len(t, message.Signatures(), 1)
	headers := message.Signatures()[0].ProtectedHeaders()
	typ, _ := headers.Type()
	assert.Equal(t, logoutTokenType, typ)

	// Clients pick the verification key from the JWKS by the key ID
	jwksJSON, err := key.PublicJWKS(nil)
	require.NoError(t, err)
	jwks, err := jwk.Parse(jwksJSON)
	require.NoError(t, err)
	token, err := jwt.ParseString(signed, jwt.WithValidate(true), jwt.WithKeySet(jwks))
	require.NoError(t, err)

	subject, _ := token.Subject()
	assert.Equal(t, "user-id", subject)
	audience, _ := token.Audience()
	assert.Equal(t, []string{"client-id"}, audience)
	issuer, _ := token.Issuer()
	assert.Equal(t, "https://test.example.com", issuer)
	jti, _ := token.JwtID()
	assert.NotEmpty(t, jti)
	sessionID, _ := jwt.Get[string](token, "sid")
	assert.Equal(t, "session-id", sessionID)

	events, err := jwt.Get[map[string]any](token, "events")
	require.NoError(t, err)
	assert.Contains(t, events, logoutEvent)

	// The spec forbids a nonce claim in logout tokens
	assert.False(t, token.Has("nonce"))

	// Without a session the token tells the client to end every session of the user
	signed, err = signer.GenerateLogoutToken("user-id", "client-id", "", "")
	require.NoError(t, err)
	token, err = jwt.ParseString(signed, jwt.WithValidate(true), jwt.WithKeySet(jwks))
	require.NoError(t, err)
	assert.False(t, token.Has("sid"))

	// A client with its own algorithm gets logout tokens signed like its ID tokens, with a key the JWKS publishes once the client uses it
	signed, err = signer.GenerateLogoutToken("user-id", "client-id", "", "ML-DSA-65")
	require.NoError(t, err)
	message, err = jws.Parse([]byte(signed))
	require.NoError(t, err)
	alg, _ := message.Signatures()[0].ProtectedHeaders().Algorithm()
	assert.Equal(t, "ML-DSA-65", alg.String())
	jwksJSON, err = key.PublicJWKS([]string{"ML-DSA-65"})
	require.NoError(t, err)
	jwks, err = jwk.Parse(jwksJSON)
	require.NoError(t, err)
	_, err = jwt.ParseString(signed, jwt.WithValidate(true), jwt.WithKeySet(jwks))
	require.NoError(t, err)
}
