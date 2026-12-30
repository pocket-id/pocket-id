package oidc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

const (
	exchangeIssuer = "https://issuer.example.com"
	exchangeSecret = "server-secret"
	mcpAPI         = "https://mcp.example.com/mcp"
	cloudAPI       = "https://cloud.example.com"
	otherAPI       = "https://other.example.com"
)

// exchangeFixture has the app of a user, which calls the MCP API, and the server behind that API, which may access the cloud API on behalf of users
type exchangeFixture struct {
	db       *gorm.DB
	store    *Store
	provider *oidcProvider
	handler  *tokenHandler
	sessions fakeSessions
}

func newExchangeFixture(t *testing.T) *exchangeFixture {
	gin.SetMode(gin.TestMode)
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: "user", Username: "tim"}).Error)
	for _, client := range []model.Client{
		{ID: "app", IsPublic: true, AccessTokenDurationMinutes: 60},
		{ID: "server", Credentials: testClientCredentials(exchangeSecret), AccessTokenDurationMinutes: 24 * 60},
		{ID: "stranger", Credentials: testClientCredentials(exchangeSecret), AccessTokenDurationMinutes: 60},
	} {
		client.Name = client.ID
		require.NoError(t, db.Create(&client).Error)
	}

	apiAccess := userAccess(map[string][]string{
		mcpAPI:   {"tools:call"},
		cloudAPI: {"files:read", "files:write"},
		authz.ResourceURI(common.EnvConfig.AppURL): {"users:read"},
	})
	apiAccess.allowed[mcpAPI][SubjectTypeClient] = nil
	apiAccess.allowed[otherAPI] = nil
	apiAccess.clients = map[string]string{mcpAPI: "server"}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	store := NewStore(db, apiAccess).WithIssuer(exchangeIssuer)
	claimsService := newClaimsService(db, nil, exchangeIssuer, nil, appconfig.StaticResolver{})
	provider, err := newProvider(store, claimsService, nil, testTokenSigner{key: key}, Config{
		BaseURL:           exchangeIssuer,
		TokenBaseURL:      exchangeIssuer,
		Secret:            []byte("test-secret"),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)

	sessions := fakeSessions{"session": true}
	return &exchangeFixture{
		db:       db,
		store:    store,
		provider: provider,
		handler:  newTokenHandler(provider, claimsService, apiAccess, sessions),
		sessions: sessions,
	}
}

// issue stores an access token like the token endpoint does
func (f *exchangeFixture) issue(t *testing.T, clientID, subject, audience string, scopes ...string) string {
	t.Helper()
	client, err := f.store.GetClient(t.Context(), clientID)
	require.NoError(t, err)

	request := fosite.NewAccessRequest(nil)
	request.Client = client
	request.GrantedScope = scopes
	request.GrantedAudience = fosite.Arguments{audience}
	session := NewAuthenticatedSession(subject, "phr", time.Now().Add(-time.Hour), time.Now())
	session.SessionID = "session"
	session.SetExpiresAt(fosite.AccessToken, time.Now().UTC().Add(2*time.Hour).Truncate(time.Second))
	request.Session = session

	token, signature, err := f.provider.accessToken.GenerateAccessToken(t.Context(), request)
	require.NoError(t, err)
	require.NoError(t, f.store.CreateAccessTokenSession(t.Context(), signature, request))
	return token
}

func (f *exchangeFixture) exchange(t *testing.T, clientID, subjectToken string, params url.Values) (int, map[string]any) {
	t.Helper()
	form := url.Values{
		"grant_type":         {string(fosite.GrantTypeTokenExchange)},
		"subject_token":      {subjectToken},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"},
	}
	maps.Copy(form, params)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.Request.SetBasicAuth(clientID, exchangeSecret)
	f.handler.token(c)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return rec.Code, body
}

func (f *exchangeFixture) stored(t *testing.T, token string) (fosite.Requester, error) {
	t.Helper()
	return f.store.GetAccessTokenSession(t.Context(), f.provider.accessToken.AccessTokenSignature(t.Context(), token), nil)
}

func TestTokenExchangeIssuesTokenForTheTarget(t *testing.T) {
	f := newExchangeFixture(t)
	subjectToken := f.issue(t, "app", "user", mcpAPI, "openid", "profile", "tools:call")

	status, body := f.exchange(t, "server", subjectToken, url.Values{"resource": {cloudAPI + "/"}})
	require.Equal(t, http.StatusOK, status, body)
	assert.Equal(t, "openid profile", body["scope"], "permissions of the API have to be requested by name")
	assert.InDelta(t, time.Hour/time.Second, body["expires_in"], 2, "the lifetime is limited to an hour, whatever the client allows")
	assert.NotContains(t, body, "refresh_token")
	assert.NotContains(t, body, "id_token")

	token := body["access_token"].(string)
	claims := decodeJWTPart(t, token, 1)
	assert.Equal(t, "user", claims["sub"])
	assert.Equal(t, "server", claims["client_id"])
	assert.Equal(t, "session", claims["sid"])
	assert.ElementsMatch(t, []string{cloudAPI, exchangeIssuer}, jwtAudience(claims))

	// The sign-in stays the user's, and neither the subject token nor its grant is tied to the new one
	stored, err := f.stored(t, token)
	require.NoError(t, err)
	subject, err := f.stored(t, subjectToken)
	require.NoError(t, err)
	storedClaims, subjectClaims := stored.GetSession().(*Session).Claims, subject.GetSession().(*Session).Claims
	assert.True(t, subjectClaims.AuthTime.Equal(storedClaims.AuthTime))
	assert.Equal(t, []string{"phr"}, storedClaims.AuthenticationMethodsReferences)
	assert.NotEqual(t, subjectClaims.JTI, storedClaims.JTI)
	assert.NotEqual(t, subject.GetID(), stored.GetID())
	assert.NotContains(t, stored.GetRequestForm(), "subject_token")

	// Signing out ends both tokens
	_, err = EndBrowserSession(t.Context(), f.db, "user", "session", false)
	require.NoError(t, err)
	for _, ended := range []string{token, subjectToken} {
		_, err = f.stored(t, ended)
		require.ErrorIs(t, err, fosite.ErrNotFound)
	}
}

func TestTokenExchangeScopesAndTarget(t *testing.T) {
	f := newExchangeFixture(t)
	subjectToken := f.issue(t, "app", "user", mcpAPI, "openid", "tools:call")

	for name, test := range map[string]struct {
		params    url.Values
		wantScope string
		wantError string
	}{
		"permission by name":              {params: url.Values{"resource": {cloudAPI}, "scope": {"openid files:read"}}, wantScope: "openid files:read"},
		"offline_access is dropped":       {params: url.Values{"resource": {cloudAPI}, "scope": {"openid offline_access"}}, wantScope: "openid"},
		"audience instead of resource":    {params: url.Values{"audience": {cloudAPI}}, wantScope: "openid"},
		"audience and resource agree":     {params: url.Values{"audience": {cloudAPI}, "resource": {cloudAPI + "/"}}, wantScope: "openid"},
		"identity scope the token lacks":  {params: url.Values{"resource": {cloudAPI}, "scope": {"openid email"}}, wantError: "invalid_scope"},
		"permission of the subject token": {params: url.Values{"resource": {cloudAPI}, "scope": {"tools:call"}}, wantError: "invalid_scope"},
		"no target":                       {wantError: "invalid_target"},
		"audience and resource disagree":  {params: url.Values{"audience": {cloudAPI}, "resource": {mcpAPI}}, wantError: "invalid_target"},
		"unknown API":                     {params: url.Values{"resource": {"https://unknown.example.com"}}, wantError: "invalid_target"},
		"API without access":              {params: url.Values{"resource": {otherAPI}}, wantError: "invalid_target"},
		"Pocket ID's own API":             {params: url.Values{"resource": {authz.ResourceURI(common.EnvConfig.AppURL)}}, wantError: "invalid_target"},
		"Pocket ID's MCP server":          {params: url.Values{"resource": {authz.MCPResourceURI(common.EnvConfig.AppURL)}}, wantError: "invalid_target"},
	} {
		t.Run(name, func(t *testing.T) {
			status, body := f.exchange(t, "server", subjectToken, test.params)
			if test.wantError != "" {
				require.Equal(t, http.StatusBadRequest, status, body)
				require.Equal(t, test.wantError, body["error"])
				return
			}
			require.Equal(t, http.StatusOK, status, body)
			require.Equal(t, test.wantScope, body["scope"])
		})
	}
}

func TestTokenExchangeRefusesSubjectTokens(t *testing.T) {
	restrictToGroups := func(clientID string) func(t *testing.T, f *exchangeFixture) {
		return func(t *testing.T, f *exchangeFixture) {
			require.NoError(t, f.db.Model(&model.Client{}).Where("id = ?", clientID).Update("is_group_restricted", true).Error)
		}
	}
	for name, test := range map[string]struct {
		client  string
		subject func(t *testing.T, f *exchangeFixture) string
		before  func(t *testing.T, f *exchangeFixture)
	}{
		"for an API of another client": {client: "stranger"},
		"for a sign-in": {subject: func(t *testing.T, f *exchangeFixture) string {
			return f.issue(t, "server", "user", "server", "openid")
		}},
		// The token of another client would already fail because its subject isn't a user
		"for the client itself": {subject: func(t *testing.T, f *exchangeFixture) string {
			return f.issue(t, "server", ClientSubject("server"), mcpAPI)
		}},
		"of a disabled user": {before: func(t *testing.T, f *exchangeFixture) {
			require.NoError(t, f.db.Model(&model.User{}).Where("id = ?", "user").Update("disabled", true).Error)
		}},
		"of a user who may not use the app":    {before: restrictToGroups("app")},
		"of a user who may not use the server": {before: restrictToGroups("server")},
		"of an ended session":                  {before: func(_ *testing.T, f *exchangeFixture) { f.sessions["session"] = false }},
	} {
		t.Run(name, func(t *testing.T) {
			f := newExchangeFixture(t)
			client := test.client
			if client == "" {
				client = "server"
			}
			var subjectToken string
			if test.subject != nil {
				subjectToken = test.subject(t, f)
			} else {
				subjectToken = f.issue(t, "app", "user", mcpAPI, "openid")
			}
			if test.before != nil {
				test.before(t, f)
			}

			status, body := f.exchange(t, client, subjectToken, url.Values{"resource": {cloudAPI}})
			require.Equal(t, http.StatusBadRequest, status, body)
			require.Equal(t, "invalid_request", body["error"])
		})
	}
}

// A grant with offline_access outlives its session, and so does an exchange of its tokens
func TestTokenExchangeOfOfflineGrantOutlivesTheSession(t *testing.T) {
	f := newExchangeFixture(t)
	subjectToken := f.issue(t, "app", "user", mcpAPI, "openid", "offline_access")
	f.sessions["session"] = false

	status, body := f.exchange(t, "server", subjectToken, url.Values{"resource": {cloudAPI}})
	require.Equal(t, http.StatusOK, status, body)

	_, err := EndBrowserSession(t.Context(), f.db, "user", "session", false)
	require.NoError(t, err)
	_, err = f.stored(t, body["access_token"].(string))
	require.NoError(t, err)
}
