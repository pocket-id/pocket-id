package auditlogs

import (
	"errors"
	"fmt"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwt"

	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
)

const KnownBrowserLifetime = 180 * 24 * time.Hour

type browserTokenService interface {
	generate(userID string, lifetime time.Duration) (string, error)
	verify(token, userID string) error
}

type browserTokens struct {
	// key signs known-browser tokens, and is derived from INTERNAL_TOKEN_SECRET so every replica has it without storing it
	key *internaltoken.Key
}

func newBrowserTokens(secret string, appURL string) (*browserTokens, error) {
	key, err := internaltoken.NewKey(secret, internaltoken.PurposeKnownBrowser, appURL)
	if err != nil {
		return nil, fmt.Errorf("failed to create the known-browser key: %w", err)
	}
	return &browserTokens{key: key}, nil
}

// generate creates a notification-only browser marker
func (s *browserTokens) generate(userID string, lifetime time.Duration) (string, error) {
	if userID == "" || lifetime <= 0 {
		return "", errors.New("user ID and positive lifetime are required for a known-browser token")
	}

	// Bind recognition to one user, while the key binds it to this instance and to the known-browser purpose
	now := time.Now()
	token, err := jwt.NewBuilder().
		Subject(userID).
		IssuedAt(now).
		Expiration(now.Add(lifetime)).
		Build()
	if err != nil {
		return "", fmt.Errorf("failed to build known-browser token: %w", err)
	}

	signed, err := s.key.Sign(token)
	if err != nil {
		return "", fmt.Errorf("failed to sign known-browser token: %w", err)
	}
	return signed, nil
}

// verify validates recognition without granting authentication or reading browser state
func (s *browserTokens) verify(token, userID string) error {
	if userID == "" {
		return errors.New("user ID is required for a known-browser token")
	}

	// The key already checks the signature, algorithm, type, issuer, audience and expiration
	_, err := s.key.Parse(token,
		jwt.WithSubject(userID),
		jwt.WithRequiredClaim(jwt.IssuedAtKey),
	)
	return err
}

func (s *service) rememberBrowser(userID, token string) (bool, string, error) {
	// Only a valid token for the authenticated user can suppress the new-browser notification
	known := token != "" && s.browserTokens.verify(token, userID) == nil

	// Renew recognition after every successful sign-in without persisting browser state
	renewed, err := s.browserTokens.generate(userID, KnownBrowserLifetime)
	if err != nil {
		return known, token, err
	}
	return known, renewed, nil
}
