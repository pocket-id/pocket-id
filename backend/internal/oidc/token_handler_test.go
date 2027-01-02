package oidc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/pocket-id/fosite/v2"
	"github.com/pocket-id/fosite/v2/compose"
	fositeoauth2 "github.com/pocket-id/fosite/v2/handler/oauth2"
	fositejwt "github.com/pocket-id/fosite/v2/token/jwt"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// TestTokenHandlerClientCredentialsGrant guards two regressions in one flow:
//   - the resource-owner re-validation must be skipped for client_credentials (which has
//     no user / empty subject), otherwise the grant is rejected with invalid_grant; and
//   - every issued JWT access token must carry an `aud` claim bound to the client
//     (RFC 9068 §2.2), which fosite only emits when the granted audience is non-empty.
//
// The provider-level tests bypass tokenHandler.token by calling NewAccessResponse directly,
// so this drives the real HTTP handler with confidential-client Basic auth.
func TestTokenHandlerClientCredentialsGrant(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL     = "https://issuer.example.com"
		secret      = "test-secret"
		clientID    = "cc-client"
		clientPlain = "cc-secret-value"
	)

	db := testutils.NewDatabaseForTest(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	require.NoError(t, db.Create(&model.Client{
		ID:                         clientID,
		Name:                       "Client Credentials Client",
		Credentials:                testClientCredentials(clientPlain),
		IsPublic:                   false,
		AccessTokenDurationMinutes: 2 * 60,
	}).Error)

	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL:           baseURL,
		TokenBaseURL:      baseURL,
		Secret:            []byte(secret),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), nil, nil)

	form := url.Values{"grant_type": {"client_credentials"}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(clientID, clientPlain)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	handler.token(c)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.NotEmpty(t, body["access_token"], "client_credentials must issue a token, got error: %v", body["error"])

	accessToken := body["access_token"].(string)
	header := decodeJWTPart(t, accessToken, 0)
	claims := decodeJWTPart(t, accessToken, 1)
	// With no resource requested, the client_credentials token is a plain token bound to the requesting client
	require.Equal(t, fositeoauth2.RFC9068JWTType, header["typ"])
	require.Contains(t, jwtAudience(claims), clientID, "access token must be audience-bound to the client")
	require.Equal(t, "client-"+clientID, claims["sub"])
	require.Equal(t, clientID, claims["client_id"])
	require.InDelta(t, 2*time.Hour/time.Second, body["expires_in"], 1)
	require.InDelta(t, 2*time.Hour/time.Second, claims["exp"].(float64)-claims["iat"].(float64), 1)
}

// TestTokenHandlerClientCredentialsDropsIdentityScopes guards that a machine token never
// carries identity scopes. A client_credentials grant has a synthetic subject and no real
// user, so if it could keep the openid scope it would slip past the userinfo endpoint
// (which gates on openid) and probe for user PII. The handler must strip identity scopes.
func TestTokenHandlerClientCredentialsDropsIdentityScopes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL     = "https://issuer.example.com"
		secret      = "test-secret"
		clientID    = "cc-client"
		clientPlain = "cc-secret-value"
	)

	db := testutils.NewDatabaseForTest(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	require.NoError(t, db.Create(&model.Client{
		ID:          clientID,
		Name:        "Client Credentials Client",
		Credentials: testClientCredentials(clientPlain),
		IsPublic:    false,
	}).Error)

	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL:           baseURL,
		TokenBaseURL:      baseURL,
		Secret:            []byte(secret),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), nil, nil)

	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"openid"}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(clientID, clientPlain)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	handler.token(c)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.NotEmpty(t, body["access_token"], "client_credentials must issue a token, got error: %v", body["error"])

	// Introspect the issued token the same way the userinfo endpoint does: openid must be gone.
	_, accessRequest, err := provider.IntrospectToken(t.Context(), body["access_token"].(string), fosite.AccessToken, NewEmptySession())
	require.NoError(t, err)
	require.False(t, accessRequest.GetGrantedScopes().Has("openid"), "client_credentials token must not carry the openid scope")
}

// TestTokenHandlerClientCredentialsUsesClientSubjectGrants guards the user/client grant
// separation on the machine-to-machine path: a permission granted only for user-delegated
// access must not be mintable via client_credentials, while a client-subject grant must be.
func TestTokenHandlerClientCredentialsUsesClientSubjectGrants(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL     = "https://issuer.example.com"
		secret      = "test-secret"
		clientID    = "cc-client"
		clientPlain = "cc-secret-value"
		apiAudience = "https://api.orders.example.com"
	)

	db := testutils.NewDatabaseForTest(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	require.NoError(t, db.Create(&model.Client{
		ID:          clientID,
		Name:        "Client Credentials Client",
		Credentials: testClientCredentials(clientPlain),
		IsPublic:    false,
	}).Error)

	apiAccess := fakeAPIAccess{allowed: map[string]map[SubjectType][]string{
		apiAudience: {
			SubjectTypeUser:   {"read:orders"},
			SubjectTypeClient: {"write:orders"},
		},
	}}

	provider, err := newProvider(NewStore(db, apiAccess), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL:           baseURL,
		TokenBaseURL:      baseURL,
		Secret:            []byte(secret),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), apiAccess, nil)

	requestToken := func(t *testing.T, scope string) map[string]any {
		t.Helper()
		form := url.Values{
			"grant_type": {"client_credentials"},
			"scope":      {scope},
			"resource":   {apiAudience},
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth(clientID, clientPlain)

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		handler.token(c)

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body
	}

	// The client-subject grant is issued and audienced to the API
	body := requestToken(t, "openid write:orders")
	require.NotEmpty(t, body["access_token"], "client-granted scope must be issued, got error: %v (%v)", body["error"], body["error_description"])
	claims := decodeJWTPart(t, body["access_token"].(string), 1)
	require.Equal(t, []string{apiAudience}, jwtAudience(claims), "access token must be audience-bound to the API")
	require.Equal(t, []string{"write:orders"}, jwtScopes(claims), "identity scopes must be stripped from machine tokens")

	// The permission users may delegate is not available to the client itself
	body = requestToken(t, "read:orders")
	require.Empty(t, body["access_token"], "user-delegated permission must not be mintable machine-to-machine")
	require.Equal(t, "invalid_scope", body["error"])
}

func TestTokenHandlerClientCredentialsDefaultsResourceScopes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL     = "https://issuer.example.com"
		secret      = "test-secret"
		clientID    = "cc-client"
		clientPlain = "cc-secret-value"
		apiAudience = "https://api.orders.example.com"
	)

	db := testutils.NewDatabaseForTest(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	require.NoError(t, db.Create(&model.Client{
		ID:          clientID,
		Name:        "Client Credentials Client",
		Credentials: testClientCredentials(clientPlain),
		IsPublic:    false,
	}).Error)

	apiAccess := fakeAPIAccess{allowed: map[string]map[SubjectType][]string{
		apiAudience: {
			SubjectTypeUser:   {"read:profile"},
			SubjectTypeClient: {"read:orders", "write:orders"},
		},
	}}

	provider, err := newProvider(NewStore(db, apiAccess), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL:           baseURL,
		TokenBaseURL:      baseURL,
		Secret:            []byte(secret),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), apiAccess, nil)

	requestToken := func(t *testing.T, target string, form url.Values) map[string]any {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth(clientID, clientPlain)

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		handler.token(c)

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.NotEmpty(t, body["access_token"], "client credentials request must issue a token, got error: %v (%v)", body["error"], body["error_description"])
		return body
	}

	for _, tc := range []struct {
		name   string
		target string
		form   url.Values
	}{
		{
			name:   "resource parameter",
			target: "/api/oidc/token",
			form: url.Values{
				"grant_type": {"client_credentials"},
				"resource":   {apiAudience},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := requestToken(t, tc.target, tc.form)
			claims := decodeJWTPart(t, body["access_token"].(string), 1)
			require.Equal(t, []string{apiAudience}, jwtAudience(claims), "access token must be audience-bound to the API")
			require.Equal(t, []string{"read:orders", "write:orders"}, jwtScopes(claims), "all client-subject API scopes must be granted by default")
		})
	}
}

// jwtAudience normalizes the `aud` claim (string or []string) into a slice.
func jwtAudience(claims map[string]any) []string {
	switch aud := claims["aud"].(type) {
	case string:
		return []string{aud}
	case []any:
		out := make([]string, 0, len(aud))
		for _, a := range aud {
			if s, ok := a.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// jwtScopes extracts the scope claim from a decoded access token JWT as a sorted slice
// It reads the RFC 9068 `scp` list claim and falls back to the space-delimited `scope` string
func jwtScopes(claims map[string]any) []string {
	var out []string
	scp, ok := claims["scp"].([]any)
	if ok {
		for _, s := range scp {
			str, ok := s.(string)
			if ok {
				out = append(out, str)
			}
		}
	}

	if out == nil {
		scope, ok := claims["scope"].(string)
		if ok && scope != "" {
			out = strings.Fields(scope)
		}
	}

	sort.Strings(out)

	return out
}

// TestTokenHandlerRefreshGrantRevalidatesUser is the regression guard for the most
// security-sensitive part of the fosite migration: fosite's refresh-token grant replays
// the stored session without reloading the user, so the token handler must re-check the
// resource owner on every refresh. Without that re-check, a user who is disabled or
// removed from a group-restricted client after the initial login keeps minting fresh
// access/ID tokens (and rotating the refresh token) until the 30-day refresh token
// expires, defeating offboarding and incident response. This drives the real refresh grant
// end to end through the HTTP handler.
func TestTokenHandlerRefreshGrantRevalidatesUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL = "https://issuer.example.com"
		secret  = "test-secret"
	)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	signer := testTokenSigner{key: key}

	// mintRefreshToken stores an active refresh-token session for the user/client pair and
	// returns the opaque token. It mirrors how the e2e test service seeds refresh tokens:
	// the HMAC signature is derived from the same global secret the provider uses, so the
	// real refresh grant resolves it.
	mintRefreshToken := func(t *testing.T, db *gorm.DB, clientID, userID string, configure ...func(*fosite.Request)) string {
		t.Helper()
		globalSecret, err := DeriveGlobalSecret([]byte(secret))
		require.NoError(t, err)
		strategy := compose.NewOAuth2HMACStrategy(&fosite.Config{
			GlobalSecret:         globalSecret,
			RefreshTokenLifespan: 30 * 24 * time.Hour,
		})
		token, signature, err := strategy.GenerateRefreshToken(t.Context(), nil)
		require.NoError(t, err)

		now := time.Now().UTC()
		session := NewEmptySession()
		session.Subject = userID
		session.Claims = &fositejwt.IDTokenClaims{
			Subject:     userID,
			RequestedAt: now,
			AuthTime:    now,
			Extra:       map[string]any{},
		}
		session.SetExpiresAt(fosite.RefreshToken, now.Add(30*24*time.Hour))
		session.SetExpiresAt(fosite.AccessToken, now.Add(time.Hour))

		request := fosite.NewRequest()
		request.ID = "refresh-req-" + userID
		request.RequestedAt = now
		request.Client = Client{Client: model.Client{ID: clientID, IsPublic: true}}
		request.RequestedScope = fosite.Arguments{"openid"}
		request.GrantedScope = fosite.Arguments{"openid"}
		request.RequestedAudience = fosite.Arguments{clientID}
		request.GrantedAudience = fosite.Arguments{clientID}
		request.Session = session
		for _, fn := range configure {
			fn(request)
		}

		require.NoError(t, NewStore(db, nil).CreateRefreshTokenSession(t.Context(), signature, "", request))
		require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID}).Error)
		return token
	}

	refreshWithClaims := func(t *testing.T, db *gorm.DB, claims *ClaimsService, clientID, refreshToken string, sessions ...Sessions) map[string]any {
		t.Helper()
		provider, err := newProvider(NewStore(db, nil), nil, nil, signer, Config{
			BaseURL:           baseURL,
			TokenBaseURL:      baseURL,
			Secret:            []byte(secret),
			InternalTokenKeys: testInternalTokenKeys,
		}, nil)
		require.NoError(t, err)
		handler := newTokenHandler(provider, claims, nil, nil)
		if len(sessions) > 0 {
			handler.sessions = sessions[0]
		}

		form := url.Values{
			"grant_type":    {"refresh_token"},
			"refresh_token": {refreshToken},
			"client_id":     {clientID},
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		handler.token(c)

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body
	}

	createClient := func(t *testing.T, db *gorm.DB, client model.Client) {
		t.Helper()
		require.NoError(t, db.Create(&client).Error)
	}

	doRefresh := func(t *testing.T, db *gorm.DB, clientID, refreshToken string, sessions ...Sessions) map[string]any {
		t.Helper()
		return refreshWithClaims(t, db, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), clientID, refreshToken, sessions...)
	}

	t.Run("refresh sees the latest synced quota", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		createClient(t, db, model.Client{ID: "client", Name: "Client", IsPublic: true})
		claims := ldapTestClaims(t, db, baseURL, "directory")
		token := mintRefreshToken(t, db, "client", "directory", func(r *fosite.Request) {
			r.RequestedScope = fosite.Arguments{"openid", "profile"}
			r.GrantedScope = r.RequestedScope
		})
		for _, quota := range []string{"10", "20"} {
			require.NoError(t, db.Save(&model.LDAPClaimAttributes{UserID: "directory", Attributes: model.LDAPAttributes{"quota": quota}}).Error)
			body := refreshWithClaims(t, db, claims, "client", token)
			require.NotEmpty(t, body["id_token"], body)
			require.Equal(t, quota, decodeJWTPart(t, body["id_token"].(string), 1)["mail_quota"])
			token = body["refresh_token"].(string)
		}
	})

	t.Run("enabled user receives rotated tokens", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-ok", "user-ok"
		createClient(t, db, model.Client{ID: clientID, Name: "Client", IsPublic: true})
		require.NoError(t, db.Create(&model.User{ID: userID, Username: "tim"}).Error)

		token := mintRefreshToken(t, db, clientID, userID)
		body := doRefresh(t, db, clientID, token)

		require.NotEmpty(t, body["access_token"], "expected a new access token, got error: %v", body["error"])
		require.NotEmpty(t, body["refresh_token"])
		require.NotEqual(t, token, body["refresh_token"], "refresh token must be rotated")
	})

	t.Run("rotation applies the current client lifetimes", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-custom-lifetimes", "user-custom-lifetimes"
		const accessDuration = 2 * time.Hour
		const refreshDuration = 7 * 24 * time.Hour
		createClient(t, db, model.Client{ID: clientID, Name: "Client", IsPublic: true})
		require.NoError(t, db.Create(&model.User{ID: userID, Username: "tim"}).Error)

		token := mintRefreshToken(t, db, clientID, userID)
		globalSecret, err := DeriveGlobalSecret([]byte(secret))
		require.NoError(t, err)
		strategy := compose.NewOAuth2HMACStrategy(&fosite.Config{GlobalSecret: globalSecret})
		existingSignature := strategy.RefreshTokenSignature(t.Context(), token)
		var existingBeforeUpdate OAuth2Session
		require.NoError(t, db.First(&existingBeforeUpdate, "kind = ? AND key = ?", sessionKindRefreshToken, sessionKey(existingSignature)).Error)
		require.NotNil(t, existingBeforeUpdate.ExpiresAt)

		require.NoError(t, db.Model(&model.Client{}).Where("id = ?", clientID).Updates(map[string]any{
			"access_token_duration_minutes":  int64(accessDuration / time.Minute),
			"refresh_token_duration_minutes": int64(refreshDuration / time.Minute),
		}).Error)
		var existingAfterUpdate OAuth2Session
		require.NoError(t, db.First(&existingAfterUpdate, "kind = ? AND key = ?", sessionKindRefreshToken, sessionKey(existingSignature)).Error)
		require.Equal(t, existingBeforeUpdate.ExpiresAt, existingAfterUpdate.ExpiresAt)

		rotationStartedAt := time.Now().UTC()
		body := doRefresh(t, db, clientID, token)

		require.NotEmpty(t, body["access_token"], "expected a new access token, got error: %v", body["error"])
		require.InDelta(t, accessDuration/time.Second, body["expires_in"], 5)
		claims := decodeJWTPart(t, body["access_token"].(string), 1)
		require.InDelta(t, accessDuration/time.Second, claims["exp"].(float64)-claims["iat"].(float64), 1)

		rotatedSignature := strategy.RefreshTokenSignature(t.Context(), body["refresh_token"].(string))
		var stored OAuth2Session
		require.NoError(t, db.First(&stored, "kind = ? AND key = ?", sessionKindRefreshToken, sessionKey(rotatedSignature)).Error)
		require.NotNil(t, stored.ExpiresAt)
		require.WithinDuration(t, rotationStartedAt.Add(refreshDuration), time.Time(*stored.ExpiresAt), 2*time.Second)
	})

	t.Run("disabled user is rejected on refresh", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-disabled", "user-disabled"
		createClient(t, db, model.Client{ID: clientID, Name: "Client", IsPublic: true})
		require.NoError(t, db.Create(&model.User{ID: userID, Username: "tim", Disabled: true}).Error)

		token := mintRefreshToken(t, db, clientID, userID)
		body := doRefresh(t, db, clientID, token)

		require.Empty(t, body["access_token"])
		require.Equal(t, "invalid_grant", body["error"])
	})

	// A refresh that runs while the user revokes the app can store its tokens after the revocation
	t.Run("user who no longer authorizes the client is rejected on refresh", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-revoked", "user-revoked"
		createClient(t, db, model.Client{ID: clientID, Name: "Client", IsPublic: true})
		require.NoError(t, db.Create(&model.User{ID: userID, Username: "tim"}).Error)

		token := mintRefreshToken(t, db, clientID, userID)
		require.NoError(t, db.Delete(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID}).Error)
		body := doRefresh(t, db, clientID, token)

		require.Empty(t, body["access_token"])
		require.Equal(t, "invalid_grant", body["error"])
	})

	t.Run("user removed from a group-restricted client is rejected on refresh", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-restricted", "user-outsider"
		group := model.UserGroup{ID: "allowed-group", Name: "allowed", FriendlyName: "Allowed"}
		require.NoError(t, db.Create(&group).Error)
		createClient(t, db, model.Client{
			ID:                clientID,
			Name:              "Restricted",
			IsPublic:          true,
			IsGroupRestricted: true,
			AllowedUserGroups: []model.UserGroup{group},
		})
		// User is not a member of the allowed group.
		require.NoError(t, db.Create(&model.User{ID: userID, Username: "outsider"}).Error)

		token := mintRefreshToken(t, db, clientID, userID)
		body := doRefresh(t, db, clientID, token)

		require.Empty(t, body["access_token"])
		require.Equal(t, "access_denied", body["error"])
	})

	t.Run("grants of an ended session are refused unless they requested offline_access", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID = "client-session"
		createClient(t, db, model.Client{ID: clientID, Name: "Client", IsPublic: true})
		sessions := fakeSessions{"live-session": true}

		for name, test := range map[string]struct {
			sessionID string
			scopes    fosite.Arguments
			refreshed bool
		}{
			"live session":                 {sessionID: "live-session", refreshed: true},
			"ended session":                {sessionID: "ended-session", refreshed: false},
			"ended session, offline grant": {sessionID: "ended-session", scopes: fosite.Arguments{"offline_access"}, refreshed: true},
		} {
			t.Run(name, func(t *testing.T) {
				userID := "user-" + strings.ReplaceAll(name, " ", "-")
				require.NoError(t, db.Create(&model.User{ID: userID, Username: strings.ReplaceAll(name, " ", "")}).Error)
				token := mintRefreshToken(t, db, clientID, userID, func(request *fosite.Request) {
					request.Session.(*Session).SessionID = test.sessionID
					request.GrantedScope = append(request.GrantedScope, test.scopes...)
				})

				body := doRefresh(t, db, clientID, token, sessions)
				if test.refreshed {
					require.NotEmpty(t, body["access_token"], "expected tokens, got error: %v", body["error"])
				} else {
					require.Equal(t, "invalid_grant", body["error"])
				}
			})
		}
	})
}

func TestTokenHandlerRefreshGrantPreservesAudienceAndScope(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL     = "https://issuer.example.com"
		secret      = "test-secret"
		apiResource = "https://api.orders.example.com"
	)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	signer := testTokenSigner{key: key}

	// grantedAPI is a client that has been granted read:orders on the Orders API
	grantedAPI := userAccess(map[string][]string{apiResource: {"read:orders"}})
	// revokedAPI stands in for the same client after its API grant was removed: no APIs, no scopes
	revokedAPI := userAccess(map[string][]string{})

	// mintRefreshToken stores an active refresh-token session with the given granted scope and audience, standing in for a token issued by an earlier authorize, and returns the opaque token
	mintRefreshToken := func(t *testing.T, db *gorm.DB, clientID, userID string, grantedScope, grantedAudience fosite.Arguments) string {
		t.Helper()
		globalSecret, err := DeriveGlobalSecret([]byte(secret))
		require.NoError(t, err)
		strategy := compose.NewOAuth2HMACStrategy(&fosite.Config{
			GlobalSecret:         globalSecret,
			RefreshTokenLifespan: 30 * 24 * time.Hour,
		})
		token, signature, err := strategy.GenerateRefreshToken(t.Context(), nil)
		require.NoError(t, err)

		now := time.Now().UTC()
		session := NewEmptySession()
		session.Subject = userID
		session.Claims = &fositejwt.IDTokenClaims{
			Subject:     userID,
			RequestedAt: now,
			AuthTime:    now,
			Extra:       map[string]any{},
		}
		session.SetExpiresAt(fosite.RefreshToken, now.Add(30*24*time.Hour))
		session.SetExpiresAt(fosite.AccessToken, now.Add(time.Hour))

		request := fosite.NewRequest()
		request.ID = "refresh-req-" + userID
		request.RequestedAt = now
		request.Client = Client{Client: model.Client{ID: clientID, IsPublic: true}}
		request.RequestedScope = grantedScope
		request.GrantedScope = grantedScope
		request.RequestedAudience = grantedAudience
		request.GrantedAudience = grantedAudience
		request.Session = session

		err = NewStore(db, nil).CreateRefreshTokenSession(t.Context(), signature, "", request)
		require.NoError(t, err)
		err = db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID}).Error
		require.NoError(t, err)

		return token
	}

	// doRefresh runs the refresh grant through the real HTTP handler; apiAccess widens the client's
	// allowed scopes and audiences the same way the api module does in production, and extra merges
	// additional form parameters (such as a widened scope) over the base refresh request
	doRefresh := func(t *testing.T, db *gorm.DB, apiAccess APIAccessProvider, clientID, refreshToken string, extra url.Values) map[string]any {
		t.Helper()
		provider, err := newProvider(NewStore(db, apiAccess), nil, nil, signer, Config{
			BaseURL:           baseURL,
			TokenBaseURL:      baseURL,
			Secret:            []byte(secret),
			InternalTokenKeys: testInternalTokenKeys,
		}, nil)
		require.NoError(t, err)
		handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), apiAccess, nil)

		form := url.Values{
			"grant_type":    {"refresh_token"},
			"refresh_token": {refreshToken},
			"client_id":     {clientID},
		}
		maps.Copy(form, extra)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		handler.token(c)

		var body map[string]any
		err = json.Unmarshal(rec.Body.Bytes(), &body)
		require.NoError(t, err)

		return body
	}

	seedUserAndClient := func(t *testing.T, db *gorm.DB, clientID, userID string) {
		t.Helper()
		rErr := db.Create(&model.Client{ID: clientID, Name: "Client", IsPublic: true}).Error
		require.NoError(t, rErr)
		rErr = db.Create(&model.User{ID: userID, Username: "tim"}).Error
		require.NoError(t, rErr)
	}

	t.Run("refresh keeps the API audience and adds the issuer so the token still reaches userinfo", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-api", "user-api"
		seedUserAndClient(t, db, clientID, userID)

		token := mintRefreshToken(t, db, clientID, userID,
			fosite.Arguments{"openid", "read:orders"},
			fosite.Arguments{apiResource},
		)
		body := doRefresh(t, db, grantedAPI, clientID, token, nil)
		require.NotEmpty(t, body["access_token"], "expected a new access token, got error: %v", body["error"])
		// The grant still carries openid, so the identity side keeps issuing an ID token on refresh
		require.NotEmpty(t, body["id_token"])

		claims := decodeJWTPart(t, body["access_token"].(string), 1)
		// The refreshed access token stays bound to the original API audience and re-adds the issuer so it keeps working at userinfo, never widening to any other API
		require.ElementsMatch(t, []string{apiResource, baseURL}, jwtAudience(claims))
		require.Equal(t, clientID, claims["client_id"])
		// A token that requested openid alongside the API keeps the identity scope on the access token, matching what it was granted
		require.Equal(t, []string{"openid", "read:orders"}, jwtScopes(claims))
	})

	t.Run("refresh cannot upscope beyond the original grant via the scope parameter", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-upscope", "user-upscope"
		seedUserAndClient(t, db, clientID, userID)

		token := mintRefreshToken(t, db, clientID, userID,
			fosite.Arguments{"openid", "read:orders"},
			fosite.Arguments{apiResource},
		)
		// The refresh handler ignores the scope parameter and replays the stored grant, so asking for write:orders is a no-op rather than an escalation
		body := doRefresh(t, db, grantedAPI, clientID, token, url.Values{"scope": {"openid read:orders write:orders"}})
		require.NotEmpty(t, body["access_token"], "expected a new access token, got error: %v", body["error"])

		claims := decodeJWTPart(t, body["access_token"].(string), 1)
		require.ElementsMatch(t, []string{apiResource, baseURL}, jwtAudience(claims))
		// write:orders never appears on the refreshed token even though it was requested
		require.Equal(t, []string{"openid", "read:orders"}, jwtScopes(claims))
	})

	t.Run("refresh drops scopes the user no longer holds", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-demoted", "user-demoted"
		seedUserAndClient(t, db, clientID, userID)

		token := mintRefreshToken(t, db, clientID, userID,
			fosite.Arguments{"openid", "read:orders", "write:orders"},
			fosite.Arguments{apiResource},
		)
		// The user lost the role that lets them hold write:orders since they consented
		demotedAPI := userAccess(map[string][]string{apiResource: {"read:orders", "write:orders"}})
		demotedAPI.unheld = []string{"write:orders"}
		body := doRefresh(t, db, demotedAPI, clientID, token, nil)
		require.NotEmpty(t, body["access_token"], "expected a new access token, got error: %v", body["error"])

		claims := decodeJWTPart(t, body["access_token"].(string), 1)
		require.Equal(t, []string{"openid", "read:orders"}, jwtScopes(claims))
	})

	t.Run("refresh drops a custom scope the client's policy no longer releases claims with", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-custom-scope", "user-custom-scope"
		seedUserAndClient(t, db, clientID, userID)

		token := mintRefreshToken(t, db, clientID, userID, fosite.Arguments{"openid", "kuber"}, nil)
		body := doRefresh(t, db, grantedAPI, clientID, token, nil)
		require.NotEmpty(t, body["access_token"], "expected a new access token, got error: %v", body["error"])

		claims := decodeJWTPart(t, body["access_token"].(string), 1)
		require.Equal(t, []string{"openid"}, jwtScopes(claims))
	})

	t.Run("revoking the client API grant makes the next refresh fail", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-revoked", "user-revoked"
		seedUserAndClient(t, db, clientID, userID)

		token := mintRefreshToken(t, db, clientID, userID,
			fosite.Arguments{"openid", "read:orders"},
			fosite.Arguments{apiResource},
		)
		// The refresh handler drops the lost read:orders scope, but the client no longer has the API audience either, so the refresh fails
		// Revocation is therefore enforced on the very next refresh rather than lingering until the refresh token expires
		body := doRefresh(t, db, revokedAPI, clientID, token, nil)
		require.Empty(t, body["access_token"])
		require.Equal(t, "invalid_request", body["error"])
	})

	t.Run("revoking only the user-delegated API grant makes the next refresh fail", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-user-revoked", "user-user-revoked"
		seedUserAndClient(t, db, clientID, userID)

		clientOnlyAPI := fakeAPIAccess{allowed: map[string]map[SubjectType][]string{
			apiResource: {
				SubjectTypeClient: {"read:orders"},
			},
		}}

		token := mintRefreshToken(t, db, clientID, userID,
			fosite.Arguments{"openid", "read:orders"},
			fosite.Arguments{apiResource},
		)
		body := doRefresh(t, db, clientOnlyAPI, clientID, token, nil)
		require.Empty(t, body["access_token"])
		require.Equal(t, "access_denied", body["error"])
	})

	t.Run("refresh rechecks the granted scope against the granted API audience", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
		const clientID, userID = "client-split-grant", "user-split-grant"
		seedUserAndClient(t, db, clientID, userID)

		splitGrantAPI := fakeAPIAccess{allowed: map[string]map[SubjectType][]string{
			apiResource: {
				SubjectTypeUser: {"write:orders"},
			},
			"https://api.inventory.example.com": {
				SubjectTypeUser: {"read:orders"},
			},
		}}

		token := mintRefreshToken(t, db, clientID, userID,
			fosite.Arguments{"openid", "read:orders"},
			fosite.Arguments{apiResource},
		)
		body := doRefresh(t, db, splitGrantAPI, clientID, token, nil)
		require.Empty(t, body["access_token"])
		require.Equal(t, "invalid_scope", body["error"])
	})
}

// TestTokenHandlerClientSecretRotation drives the token endpoint with each of a client's secrets,
// to check that every active secret authenticates the client while expired ones are rejected.
func TestTokenHandlerClientSecretRotation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL      = "https://issuer.example.com"
		secret       = "test-secret"
		clientID     = "rotation-client"
		currentPlain = "current-secret-value"
		olderPlain   = "older-secret-value"
		expiredPlain = "expired-secret-value"
	)

	db := testutils.NewDatabaseForTest(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	credentials := testClientCredentials(currentPlain, olderPlain, expiredPlain)
	expiredAt := datatype.DateTime(time.Now().Add(-time.Hour))
	credentials.Secrets[2].ExpiresAt = &expiredAt

	require.NoError(t, db.Create(&model.Client{
		ID:          clientID,
		Name:        "Secret Rotation Client",
		Credentials: credentials,
		IsPublic:    false,
	}).Error)

	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL:           baseURL,
		TokenBaseURL:      baseURL,
		Secret:            []byte(secret),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), nil, nil)

	requestToken := func(t *testing.T, clientSecret string) map[string]any {
		t.Helper()

		form := url.Values{"grant_type": {"client_credentials"}}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth(clientID, clientSecret)

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		handler.token(c)

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body
	}

	for _, test := range []struct {
		name         string
		clientSecret string
		wantToken    bool
	}{
		{name: "most recently created secret", clientSecret: currentPlain, wantToken: true},
		{name: "secret being rotated out", clientSecret: olderPlain, wantToken: true},
		{name: "expired secret", clientSecret: expiredPlain},
		{name: "secret that was never configured", clientSecret: "not-a-secret"},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := requestToken(t, test.clientSecret)
			if test.wantToken {
				require.NotEmpty(t, body["access_token"], "expected a token, got error: %v", body["error"])
			} else {
				require.Empty(t, body["access_token"])
				require.Equal(t, "invalid_client", body["error"])
			}
		})
	}
}

// TestTokenHandlerClientWithoutSecrets checks that a confidential client that has no secrets at all cannot authenticate.
func TestTokenHandlerClientWithoutSecrets(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL  = "https://issuer.example.com"
		secret   = "test-secret"
		clientID = "no-secrets-client"
	)

	db := testutils.NewDatabaseForTest(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	require.NoError(t, db.Create(&model.Client{
		ID:       clientID,
		Name:     "Client Without Secrets",
		IsPublic: false,
	}).Error)

	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL:           baseURL,
		TokenBaseURL:      baseURL,
		Secret:            []byte(secret),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), nil, nil)

	form := url.Values{"grant_type": {"client_credentials"}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(clientID, "")

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	handler.token(c)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Empty(t, body["access_token"])
	require.Equal(t, "invalid_client", body["error"])
}

// TestTokenHandlerMetadataDocumentClient drives the token endpoint as a client identified by a metadata document, which is always a public client.
func TestTokenHandlerMetadataDocumentClient(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL  = "https://issuer.example.com"
		clientID = "https://8.8.8.8/oauth/client"
	)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	assertionToken, err := jwt.NewBuilder().Issuer(clientID).Subject(clientID).Build()
	require.NoError(t, err)
	assertion, err := jwt.Sign(assertionToken, jwt.WithKey(jwa.ES256(), key))
	require.NoError(t, err)

	// Every case redeems an unknown authorization code, so a request that passes client authentication ends in invalid_grant
	requestToken := func(t *testing.T, metadataExpiresAt time.Time, authenticate func(req *http.Request, form url.Values)) (int, string) {
		t.Helper()

		db := testutils.NewDatabaseForTest(t)
		expiresAt := datatype.DateTime(metadataExpiresAt)
		require.NoError(t, db.Create(&model.Client{
			ID:                clientID,
			Name:              "Metadata Client",
			ClientType:        model.ClientTypeCIMD,
			IsPublic:          true,
			PkceEnabled:       true,
			MetadataExpiresAt: &expiresAt,
		}).Error)

		store := NewStore(db, nil)
		resolver := newCIMDClientResolver(store, cimdResolverConfig{
			getURLAllowlist: func() []string { return []string{"*"} },
			transport:       &testutils.MockRoundTripper{Err: errors.New("connection refused")},
		})
		authenticator, err := newFederatedClientAuthenticator(t.Context(), store, nil, baseURL)
		require.NoError(t, err)
		provider, err := newProvider(store, nil, authenticator, testTokenSigner{key: key}, Config{
			BaseURL:           baseURL,
			TokenBaseURL:      baseURL,
			Secret:            []byte("test-secret"),
			InternalTokenKeys: testInternalTokenKeys,
		}, resolver)
		require.NoError(t, err)
		handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), nil, nil)

		form := url.Values{"grant_type": {"authorization_code"}, "code": {"unknown"}, "client_id": {clientID}}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", nil)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		authenticate(req, form)
		req.Body = io.NopCloser(strings.NewReader(form.Encode()))

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		handler.token(c)

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return rec.Code, body["error"].(string)
	}
	fresh := time.Now().Add(time.Hour)

	t.Run("no client authentication is accepted", func(t *testing.T) {
		_, errorCode := requestToken(t, fresh, func(*http.Request, url.Values) {})
		require.Equal(t, "invalid_grant", errorCode)
	})

	t.Run("client secret is rejected", func(t *testing.T) {
		_, errorCode := requestToken(t, fresh, func(req *http.Request, _ url.Values) {
			req.SetBasicAuth(url.QueryEscape(clientID), "secret")
		})
		require.Equal(t, "invalid_client", errorCode)
	})

	t.Run("client assertion is rejected", func(t *testing.T) {
		_, errorCode := requestToken(t, fresh, func(_ *http.Request, form url.Values) {
			form.Set("client_assertion_type", clientAssertionTypeJWTBearer)
			form.Set("client_assertion", string(assertion))
		})
		require.Equal(t, "invalid_client", errorCode)
	})

	t.Run("client assertion of an unsupported type is rejected", func(t *testing.T) {
		_, errorCode := requestToken(t, fresh, func(_ *http.Request, form url.Values) {
			form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-client-attestation")
			form.Set("client_assertion", string(assertion))
		})
		require.Equal(t, "invalid_client", errorCode)
	})

	// The expired document cannot be fetched again, which says nothing about the client itself
	t.Run("unreachable metadata document keeps the expired one in use", func(t *testing.T) {
		_, errorCode := requestToken(t, time.Now().Add(-time.Hour), func(*http.Request, url.Values) {})
		require.Equal(t, "invalid_grant", errorCode)
	})

	t.Run("unreachable metadata document asks the client to retry once the expired one is too old", func(t *testing.T) {
		status, errorCode := requestToken(t, time.Now().Add(-25*time.Hour), func(*http.Request, url.Values) {})
		require.Equal(t, http.StatusServiceUnavailable, status)
		require.Equal(t, "temporarily_unavailable", errorCode)
	})
}

// A request held open while its session ends is only granted afterwards, so its code still names the ended session
func TestTokenHandlerRefusesCodesOfEndedSessions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL     = "https://issuer.example.com"
		redirectURI = "https://app.example.com/callback"
		clientID    = "client"
		userID      = "user"

		codeVerifier  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		codeChallenge = "ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA"
	)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	client := model.Client{ID: clientID, Name: "Client", IsPublic: true, CallbackURLs: datatype.StringList{redirectURI}}
	require.NoError(t, db.Create(&client).Error)
	require.NoError(t, db.Create(&model.User{ID: userID, Username: "tim"}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID}).Error)
	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL:           baseURL,
		TokenBaseURL:      baseURL,
		Secret:            []byte("test-secret"),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), nil, fakeSessions{"live-session": true})

	for sessionID, wantStatus := range map[string]int{"live-session": http.StatusOK, "ended-session": http.StatusBadRequest} {
		for _, scopes := range []fosite.Arguments{{"openid"}, {"openid", "offline_access"}} {
			t.Run(sessionID+" with "+strings.Join(scopes, " "), func(t *testing.T) {
				callback, err := url.Parse(redirectURI)
				require.NoError(t, err)
				request := fosite.NewAuthorizeRequest()
				request.Client = Client{Client: client}
				request.ResponseTypes = fosite.Arguments{"code"}
				request.RedirectURI = callback
				request.State = "long-enough-state"
				request.Form = url.Values{"redirect_uri": {redirectURI}, "code_challenge": {codeChallenge}, "code_challenge_method": {"S256"}}
				request.RequestedScope = scopes
				request.GrantedScope = scopes
				session := NewAuthenticatedSession(userID, "", time.Now().UTC(), time.Now().UTC())
				session.SessionID = sessionID
				response, err := provider.NewAuthorizeResponse(t.Context(), request, session)
				require.NoError(t, err)

				form := url.Values{"grant_type": {"authorization_code"}, "code": {response.GetCode()}, "client_id": {clientID}, "redirect_uri": {redirectURI}, "code_verifier": {codeVerifier}}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
				c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				handler.token(c)
				require.Equal(t, wantStatus, rec.Code, rec.Body.String())
			})
		}
	}
}

// fakeSessions reports the session IDs mapped to true as active, until they are revoked
type fakeSessions map[string]bool

func (f fakeSessions) IsActive(_ context.Context, _ string, sessionID string) (bool, error) {
	return f[sessionID], nil
}

func (f fakeSessions) Revoke(_ context.Context, _, sessionID string, _ auditlogs.Origin) error {
	f[sessionID] = false
	return nil
}

// Fosite splits scope and grant_type before it authenticates the client, so an oversized body has to be refused before it is parsed
func TestTokenHandlerRefusesOversizedBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		baseURL = "https://issuer.example.com"
		secret  = "test-secret"
	)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	db := testutils.NewDatabaseForTest(t)
	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL:           baseURL,
		TokenBaseURL:      baseURL,
		Secret:            []byte(secret),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	handler := newTokenHandler(provider, newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{}), nil, nil)

	engine := gin.New()
	engine.POST("/api/oidc/token", limitProtocolBody, handler.token)

	body := "grant_type=client_credentials&client_id=unknown&scope=" + strings.Repeat("+", 100<<10)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	// Without the limit the request gets as far as the client lookup and is answered with invalid_client
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "invalid_request")
}
