package session

import (
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
)

func newTestTokens(t *testing.T) (*tokens, *internaltoken.Keys) {
	t.Helper()
	keys := internaltoken.NewKeysFromSecret([]byte(testInternalTokenSecret))
	tokens, err := newTokens(keys, testAppURL)
	require.NoError(t, err)
	return tokens, keys
}

func TestTokens(t *testing.T) {
	tokens, keys := newTestTokens(t)
	now := time.Now().Truncate(time.Second)
	session := Session{ID: "session-1", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}

	t.Run("issues an HS256 JWT typed as a session token", func(t *testing.T) {
		signed, err := tokens.issue("user-1", session)
		require.NoError(t, err)

		msg, err := jws.Parse([]byte(signed))
		require.NoError(t, err)
		headers := msg.Signatures()[0].ProtectedHeaders()
		alg, _ := headers.Algorithm()
		typ, _ := headers.Type()
		require.Equal(t, jwa.HS256().String(), alg.String())
		require.Equal(t, "session+jwt", typ)

		parsed, err := jwt.ParseInsecure([]byte(signed))
		require.NoError(t, err)
		subject, _ := parsed.Subject()
		issuer, _ := parsed.Issuer()
		audience, _ := parsed.Audience()
		issuedAt, _ := parsed.IssuedAt()
		expiration, _ := parsed.Expiration()
		sessionID, err := jwt.Get[string](parsed, common.SessionIDClaim)
		require.NoError(t, err)
		require.Equal(t, "user-1", subject)
		require.Equal(t, "session-1", sessionID)
		require.Equal(t, testAppURL, issuer)
		require.Equal(t, []string{testAppURL}, audience)
		require.True(t, now.Equal(issuedAt))
		require.True(t, session.ExpiresAt.Equal(expiration))

		userID, sessionID, err := tokens.parse(signed)
		require.NoError(t, err)
		require.Equal(t, "user-1", userID)
		require.Equal(t, "session-1", sessionID)
	})

	t.Run("requires a user and a session", func(t *testing.T) {
		_, err := tokens.issue("", session)
		require.Error(t, err)
		_, err = tokens.issue("user-1", Session{CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
		require.Error(t, err)
	})

	t.Run("rejects an expired token", func(t *testing.T) {
		signed, err := tokens.issue("user-1", Session{ID: "session-1", CreatedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(-time.Hour)})
		require.NoError(t, err)
		_, _, err = tokens.parse(signed)
		require.Error(t, err)
	})

	t.Run("rejects an internal token of another purpose", func(t *testing.T) {
		key, err := keys.Key(internaltoken.PurposeKnownBrowser, testAppURL)
		require.NoError(t, err)
		token, err := jwt.NewBuilder().Subject("user-1").Claim(common.SessionIDClaim, "session-1").Expiration(now.Add(time.Hour)).Build()
		require.NoError(t, err)
		signed, err := key.Sign(token)
		require.NoError(t, err)

		_, _, err = tokens.parse(signed)
		require.Error(t, err)
	})

	t.Run("rejects a token that names no session", func(t *testing.T) {
		key, err := keys.Key(internaltoken.PurposeSession, testAppURL)
		require.NoError(t, err)
		token, err := jwt.NewBuilder().Subject("user-1").Expiration(now.Add(time.Hour)).Build()
		require.NoError(t, err)
		signed, err := key.Sign(token)
		require.NoError(t, err)

		_, _, err = tokens.parse(signed)
		require.Error(t, err)
	})
}
