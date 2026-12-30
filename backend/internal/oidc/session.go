package oidc

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/pocket-id/fosite/v2"
	fositeoauth2 "github.com/pocket-id/fosite/v2/handler/oauth2"
	"github.com/pocket-id/fosite/v2/handler/openid"
	fositejwt "github.com/pocket-id/fosite/v2/token/jwt"
)

var _ openid.Session = (*Session)(nil)
var _ fositeoauth2.JWTSessionContainer = (*Session)(nil)

type Session struct {
	Claims    *fositejwt.IDTokenClaims       `json:"id_token_claims"`
	ExpiresAt map[fosite.TokenType]time.Time `json:"expires_at,omitempty"`
	Subject   string                         `json:"subject"`
	SessionID string                         `json:"sid,omitempty"`

	// These are built for each token from the current data of the user and the client, so they aren't stored
	Headers   *fositejwt.Headers   `json:"-"`
	JWTClaims *fositejwt.JWTClaims `json:"-"`
	JWTHeader *fositejwt.Headers   `json:"-"`

	// ExchangedFrom is the client whose token is being exchanged, which is only logged
	ExchangedFrom string `json:"-"`
}

func NewEmptySession() *Session {
	return &Session{
		Claims: &fositejwt.IDTokenClaims{
			RequestedAt: time.Now().UTC(),
			Extra:       map[string]any{},
		},
	}
}

func NewAuthenticatedSession(subject, authenticationMethod string, authenticationTime, requestedAt time.Time) *Session {
	now := time.Now().UTC()
	if authenticationTime.IsZero() {
		authenticationTime = now
	}
	if requestedAt.IsZero() {
		requestedAt = now
	}

	session := NewEmptySession()
	session.Subject = subject
	session.Claims.Subject = subject
	session.Claims.AuthTime = authenticationTime.UTC()
	session.Claims.RequestedAt = requestedAt.UTC()
	session.Claims.JTI = uuid.NewV4().String()
	if authenticationMethod != "" {
		session.Claims.AuthenticationMethodsReferences = []string{authenticationMethod}
	}

	return session
}

func (s *Session) SetExpiresAt(key fosite.TokenType, exp time.Time) {
	if s.ExpiresAt == nil {
		s.ExpiresAt = make(map[fosite.TokenType]time.Time)
	}
	s.ExpiresAt[key] = exp
}

func (s *Session) GetExpiresAt(key fosite.TokenType) time.Time {
	if s.ExpiresAt == nil {
		s.ExpiresAt = make(map[fosite.TokenType]time.Time)
	}
	return s.ExpiresAt[key]
}

func (s *Session) GetUsername() string {
	return s.GetSubject()
}

func (s *Session) GetExtraClaims() map[string]any {
	if s == nil || s.Claims == nil || s.Claims.Issuer == "" {
		return map[string]any{}
	}

	return map[string]any{
		"iss": s.Claims.Issuer,
	}
}

func (s *Session) GetSubject() string {
	if s == nil {
		return ""
	}
	return s.Subject
}

// Clone copies only the stored fields, so it must run before the access token claims and the token headers are built
func (s *Session) Clone() fosite.Session {
	if s == nil {
		return nil
	}

	var clone Session
	data, err := json.Marshal(s)
	if err != nil {
		return NewEmptySession()
	}
	if err = json.Unmarshal(data, &clone); err != nil {
		return NewEmptySession()
	}
	return &clone
}

func (s *Session) IDTokenClaims() *fositejwt.IDTokenClaims {
	if s.Claims == nil {
		s.Claims = &fositejwt.IDTokenClaims{}
	}
	if s.Claims.Extra == nil {
		s.Claims.Extra = map[string]any{}
	}
	return s.Claims
}

func (s *Session) IDTokenHeaders() *fositejwt.Headers {
	if s.Headers == nil {
		s.Headers = &fositejwt.Headers{}
	}
	if s.Headers.Extra == nil {
		s.Headers.Extra = map[string]any{}
	}
	return s.Headers
}

func (s *Session) GetJWTClaims() fositejwt.JWTClaimsContainer {
	if s.JWTClaims == nil {
		s.JWTClaims = &fositejwt.JWTClaims{}
	}
	if s.JWTClaims.Subject == "" {
		s.JWTClaims.Subject = s.GetSubject()
	}
	if s.JWTClaims.Extra == nil {
		s.JWTClaims.Extra = map[string]any{}
	}
	return s.JWTClaims
}

func (s *Session) GetJWTHeader() *fositejwt.Headers {
	if s.JWTHeader == nil {
		s.JWTHeader = &fositejwt.Headers{}
	}
	if s.JWTHeader.Extra == nil {
		s.JWTHeader.Extra = map[string]any{}
	}
	return s.JWTHeader
}

// ClientSubject is the synthetic subject of a token a client obtained for itself through the client credentials grant
// It can't collide with a user's subject because user IDs are UUIDs
func ClientSubject(clientID string) string {
	return "client-" + clientID
}
