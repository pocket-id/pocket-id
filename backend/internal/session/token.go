package session

import (
	"errors"
	"fmt"

	"github.com/lestrrat-go/jwx/v4/jwt"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
)

// tokens issues and verifies session tokens, which are JWTs that name the user and the session and expire with the session
// The signature only proves Pocket ID issued the token, so the session it names must still be active in the user's actor for the token to sign anyone in
type tokens struct {
	// key is derived from the instance's internal token secret for session tokens alone, which only Pocket ID holds
	key *internaltoken.Key
}

func newTokens(keys *internaltoken.Keys, appURL string) (*tokens, error) {
	key, err := keys.Key(internaltoken.PurposeSession, appURL)
	if err != nil {
		return nil, fmt.Errorf("failed to create the session token key: %w", err)
	}

	return &tokens{key: key}, nil
}

// issue creates the token of the user's session, whose "sid" claim names the session like in an ID token
// The user ID routes the token to the actor that holds the session, and the expiration matches the session's, which only an idle timeout or a revocation can end sooner
func (t *tokens) issue(userID string, session Session) (string, error) {
	if userID == "" || session.ID == "" {
		return "", errors.New("user ID and session ID are required for a session token")
	}

	token, err := jwt.NewBuilder().
		Subject(userID).
		Claim(common.SessionIDClaim, session.ID).
		IssuedAt(session.CreatedAt).
		Expiration(session.ExpiresAt).
		Build()
	if err != nil {
		return "", fmt.Errorf("failed to build session token: %w", err)
	}

	signed, err := t.key.Sign(token)
	if err != nil {
		return "", fmt.Errorf("failed to sign session token: %w", err)
	}

	return signed, nil
}

// parse verifies a session token and returns the IDs of the user and the session it names
func (t *tokens) parse(token string) (userID, sessionID string, err error) {
	parsed, err := t.key.Parse(token)
	if err != nil {
		return "", "", err
	}

	userID, _ = parsed.Subject()
	sessionID, _ = jwt.Get[string](parsed, common.SessionIDClaim)
	if userID == "" || sessionID == "" {
		return "", "", errors.New("session token names no user or session")
	}

	return userID, sessionID, nil
}
