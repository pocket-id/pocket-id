package oidc

import (
	"bytes"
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
	Claims               *fositejwt.IDTokenClaims       `json:"id_token_claims"`
	Headers              *fositejwt.Headers             `json:"headers"`
	JWTClaims            *fositejwt.JWTClaims           `json:"jwt_claims,omitempty"`
	JWTHeader            *fositejwt.Headers             `json:"jwt_header,omitempty"`
	ExpiresAt            map[fosite.TokenType]time.Time `json:"expires_at,omitempty"`
	Subject              string                         `json:"subject"`
	AuthenticationMethod string                         `json:"authentication_method,omitempty"`
	SessionID            string                         `json:"sid,omitempty"`
}

func NewEmptySession() *Session {
	return &Session{
		Claims: &fositejwt.IDTokenClaims{
			RequestedAt: time.Now().UTC(),
			Extra:       map[string]interface{}{},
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
	session.AuthenticationMethod = authenticationMethod
	session.Claims.Subject = subject
	session.Claims.AuthTime = authenticationTime.UTC()
	session.Claims.RequestedAt = requestedAt.UTC()
	session.Claims.JTI = uuid.NewV4().String()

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

func (s *Session) GetExtraClaims() map[string]interface{} {
	if s == nil || s.Claims == nil || s.Claims.Issuer == "" {
		return map[string]interface{}{}
	}

	return map[string]interface{}{
		"iss": s.Claims.Issuer,
	}
}

func (s *Session) GetSubject() string {
	if s == nil {
		return ""
	}
	return s.Subject
}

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

// UnmarshalJSON decodes a stored session and keeps integer ID token claims as int64
// A plain decode turns them into float64, which drops digits past 2^53 and is written in exponent form in the ID token
func (s *Session) UnmarshalJSON(data []byte) error {
	type plainSession Session
	err := json.Unmarshal(data, (*plainSession)(s))
	if err != nil || s.Claims == nil {
		return err
	}

	// Decode the extra ID token claims a second time with exact numbers
	var exact struct {
		Claims struct {
			Extra map[string]any `json:"ext"`
		} `json:"id_token_claims"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	err = decoder.Decode(&exact)
	if err != nil {
		return err
	}

	extra, err := normalizeJSONNumbers(exact.Claims.Extra)
	if err != nil {
		return err
	}
	s.Claims.Extra, _ = extra.(map[string]any)
	return nil
}

func (s *Session) IDTokenClaims() *fositejwt.IDTokenClaims {
	if s.Claims == nil {
		s.Claims = &fositejwt.IDTokenClaims{}
	}
	if s.Claims.Extra == nil {
		s.Claims.Extra = map[string]interface{}{}
	}
	return s.Claims
}

func (s *Session) IDTokenHeaders() *fositejwt.Headers {
	if s.Headers == nil {
		s.Headers = &fositejwt.Headers{}
	}
	if s.Headers.Extra == nil {
		s.Headers.Extra = map[string]interface{}{}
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
		s.JWTClaims.Extra = map[string]interface{}{}
	}
	return s.JWTClaims
}

func (s *Session) GetJWTHeader() *fositejwt.Headers {
	if s.JWTHeader == nil {
		s.JWTHeader = &fositejwt.Headers{}
	}
	if s.JWTHeader.Extra == nil {
		s.JWTHeader.Extra = map[string]interface{}{}
	}
	return s.JWTHeader
}

// ClientSubject is the synthetic subject of a token a client obtained for itself through the client credentials grant
// It can't collide with a user's subject because user IDs are UUIDs
func ClientSubject(clientID string) string {
	return "client-" + clientID
}
