package auditlogs

import (
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
)

const (
	testInternalTokenSecret = "0123456789abcdef0123456789abcdef"
	testAppURL              = "https://test.example.com"
)

func newBrowserTokenService(t *testing.T) *browserTokens {
	t.Helper()
	return newBrowserTokenServiceWithSecret(t, testInternalTokenSecret)
}

func newBrowserTokenServiceWithSecret(t *testing.T, secret string) *browserTokens {
	t.Helper()
	s, err := newBrowserTokens(internaltoken.NewKeysFromSecret([]byte(secret)), testAppURL)
	require.NoError(t, err)
	return s
}

func TestKnownBrowserToken(t *testing.T) {
	s := newBrowserTokenService(t)
	const lifetime = 180 * 24 * time.Hour
	encoded, err := s.generate("user", lifetime)
	require.NoError(t, err)
	require.NoError(t, s.verify(encoded, "user"))
	require.Error(t, s.verify(encoded, "other-user"))
	require.Error(t, s.verify(encoded, ""))

	token, err := s.key.Parse(encoded)
	require.NoError(t, err)
	issued, ok := token.IssuedAt()
	require.True(t, ok)
	expires, ok := token.Expiration()
	require.True(t, ok)
	require.Equal(t, lifetime, expires.Sub(issued))
}

func TestKnownBrowserTokenRejectsInvalidClaims(t *testing.T) {
	s := newBrowserTokenService(t)
	for _, tt := range []struct {
		name  string
		claim string
		value any
	}{
		{"expired", jwt.ExpirationKey, time.Now().Add(-time.Second)},
		{"missing expiry", jwt.ExpirationKey, nil},
		{"missing issued at", jwt.IssuedAtKey, nil},
		{"future issued at", jwt.IssuedAtKey, time.Now().Add(time.Hour)},
		{"missing user", jwt.SubjectKey, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Sign invalid claims with the real key so validation, rather than signature failure, rejects them
			token, err := jwt.NewBuilder().Subject("user").IssuedAt(time.Now()).Expiration(time.Now().Add(time.Hour)).Build()
			require.NoError(t, err)
			if tt.value == nil {
				require.NoError(t, token.Remove(tt.claim))
			} else {
				require.NoError(t, token.Set(tt.claim, tt.value))
			}
			encoded, err := s.key.Sign(token)
			require.NoError(t, err)
			require.Error(t, s.verify(encoded, "user"))
		})
	}
}

func TestKnownBrowserKey(t *testing.T) {
	t.Run("a token stays valid on another replica with the same stored secret", func(t *testing.T) {
		encoded, err := newBrowserTokenService(t).generate("user", time.Hour)
		require.NoError(t, err)
		err = newBrowserTokenService(t).verify(encoded, "user")
		require.NoError(t, err)
	})

	t.Run("a token is rejected once the secret changes", func(t *testing.T) {
		encoded, err := newBrowserTokenService(t).generate("user", time.Hour)
		require.NoError(t, err)

		rotated := newBrowserTokenServiceWithSecret(t, "fedcba9876543210fedcba9876543210")
		err = rotated.verify(encoded, "user")
		require.Error(t, err)
	})

	t.Run("a token for another purpose is rejected", func(t *testing.T) {
		other, err := internaltoken.NewKeysFromSecret([]byte(testInternalTokenSecret)).Key(internaltoken.Purpose("other"), testAppURL)
		require.NoError(t, err)
		token, err := jwt.NewBuilder().Subject("user").IssuedAt(time.Now()).Expiration(time.Now().Add(time.Hour)).Build()
		require.NoError(t, err)
		encoded, err := other.Sign(token)
		require.NoError(t, err)
		err = newBrowserTokenService(t).verify(encoded, "user")
		require.Error(t, err)
	})
}
