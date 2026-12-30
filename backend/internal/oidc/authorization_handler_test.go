package oidc

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite/v2"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils/cookie"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
	"github.com/stretchr/testify/require"
)

type authorizationPARTestCase struct {
	name          string
	method        string
	queryURI      string
	bodyURI       []string
	createPAR     bool
	wantCode      bool
	multipart     bool
	requestObject bool
	malformed     bool
}

// fakeSessionAuthenticator signs every request in as a regular user, optionally one who still has to verify their email
type fakeSessionAuthenticator struct {
	unverified bool
}

func (fakeSessionAuthenticator) Kinds() authz.PrincipalKind { return authz.KindSession }

func (fakeSessionAuthenticator) Present(*gin.Context) bool { return true }

func (a fakeSessionAuthenticator) Authenticate(*gin.Context) (*authz.Principal, error) {
	principal := &authz.Principal{Kind: authz.KindSession, UserID: "test-user", Scopes: authz.UserScopes(false, authz.KindSession)}
	if a.unverified {
		principal.RestrictUnverified()
	}
	return principal, nil
}

// A browser that the authorization middleware refuses at the authorize endpoint must land on the interaction error page instead of a JSON error
func TestAuthorizationHandlerRedirectsAuthorizationErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := &authorizationHandler{}

	serve := func(t *testing.T, authenticator authz.Authenticator) *httptest.ResponseRecorder {
		t.Helper()

		router := gin.New()
		authz.NewMiddleware(nil, authenticator).Router(router.Group("/")).Use(handler.redirectAuthorizationErrors).Optional().
			GET("/authorize", authz.AccountAuthorize, httpserver.Endpoint{Handler: func(c *gin.Context) { c.Status(http.StatusNoContent) }})

		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/authorize", nil))
		return recorder
	}

	t.Run("redirects a user who still has to verify their email", func(t *testing.T) {
		recorder := serve(t, fakeSessionAuthenticator{unverified: true})

		require.Equal(t, http.StatusFound, recorder.Code)
		location, err := url.Parse(recorder.Header().Get("Location"))
		require.NoError(t, err)
		require.Equal(t, "/interaction/error", location.Path)
		require.Equal(t, "You must verify your email address before you can access this service.", location.Query().Get("error"))
		require.Equal(t, "email_verification_required", location.Query().Get("code"))
	})

	t.Run("leaves an authorized request to the authorize handler", func(t *testing.T) {
		recorder := serve(t, fakeSessionAuthenticator{})

		require.Equal(t, http.StatusNoContent, recorder.Code)
		require.Empty(t, recorder.Header().Get("Location"))
	})
}

// The interaction error page translates a denial by its code, so the code must survive Fosite's wrapping
func TestAuthorizationHandlerRedirectsAccessDeniedWithCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/authorize", nil)

	handler := &authorizationHandler{}
	handler.writeAuthorizeError(t.Context(), c, nil, fosite.ErrAccessDenied.WithWrap(apperror.OidcAccessDenied()))

	require.Equal(t, http.StatusFound, recorder.Code)
	location, err := url.Parse(recorder.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "/interaction/error", location.Path)
	require.Equal(t, "oidc_access_denied", location.Query().Get("code"))
}

func TestAuthorizationHandlerRequiresPAR(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const fakeURI = parRequestURIPrefix + "missing"
	for _, clientType := range []string{"public", "confidential"} {
		t.Run(clientType, func(t *testing.T) {
			for _, tt := range []authorizationPARTestCase{
				{name: "missing request URI", method: http.MethodPost},
				{name: "unknown PAR URI", method: http.MethodGet, queryURI: fakeURI},
				{name: "empty body shadows PAR query", method: http.MethodPost, queryURI: fakeURI, bodyURI: []string{""}},
				{name: "non-PAR body shadows PAR query", method: http.MethodPost, queryURI: fakeURI, bodyURI: []string{"not-a-par-uri"}},
				{name: "valid PAR in query", method: http.MethodGet, queryURI: "stored", createPAR: true, wantCode: true},
				{name: "valid PAR in body", method: http.MethodPost, bodyURI: []string{"stored"}, createPAR: true, wantCode: true},
				{name: "valid body overrides invalid query", method: http.MethodPost, queryURI: fakeURI, bodyURI: []string{"stored"}, createPAR: true, wantCode: true},
				{name: "empty body shadows stored PAR", method: http.MethodPost, queryURI: "stored", bodyURI: []string{""}, createPAR: true},
				{name: "valid PAR in multipart body", method: http.MethodPost, bodyURI: []string{"stored"}, createPAR: true, wantCode: true, multipart: true},
				{name: "request object cannot introduce PAR URI", method: http.MethodPost, requestObject: true},
				{name: "malformed body", method: http.MethodPost, queryURI: fakeURI, malformed: true},
			} {
				t.Run(tt.name, func(t *testing.T) {
					testAuthorizationHandlerPAR(t, clientType, tt)
				})
			}
		})
	}
}

func testAuthorizationHandlerPAR(t *testing.T, clientType string, tt authorizationPARTestCase) {
	t.Helper()
	const (
		baseURL      = "https://issuer.example.com"
		callbackURL  = "https://client.example.com/callback"
		clientID     = "par-client"
		userID       = "test-user"
		clientSecret = "test-client-secret"
		fakeURI      = parRequestURIPrefix + "missing"
	)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	// Use the real provider and an authenticated user so a bypass would issue an authorization code
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:                                  clientID,
		Name:                                "PAR client",
		CallbackURLs:                        datatype.StringList{callbackURL},
		IsPublic:                            clientType == "public",
		PkceEnabled:                         true,
		SkipConsent:                         true,
		RequiresPushedAuthorizationRequests: true,
		Credentials:                         testClientCredentials(clientSecret),
	}).Error)
	store := NewStore(db, nil)
	provider, err := newProvider(store, nil, nil, testTokenSigner{key: key}, Config{
		BaseURL: baseURL, TokenBaseURL: baseURL, Secret: []byte("test-secret"), InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)
	handler := newAuthorizationHandler(provider, service, nil)
	params := url.Values{
		"client_id":             {clientID},
		"response_type":         {"code"},
		"redirect_uri":          {callbackURL},
		"scope":                 {"openid"},
		"state":                 {"state-with-enough-entropy"},
		"prompt":                {"none"},
		"code_challenge":        {"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"},
		"code_challenge_method": {"S256"},
	}
	if tt.requestObject {
		header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
		payload := base64.RawURLEncoding.EncodeToString([]byte(`{"request_uri":"` + fakeURI + `"}`))
		params.Set("request", header+"."+payload+".")
	}

	// Create valid PAR sessions through Fosite to cover both accepted transports and consumption
	var storedURI string
	if tt.createPAR {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/par", strings.NewReader(params.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if clientType == "confidential" {
			req.SetBasicAuth(clientID, clientSecret)
		}
		ar, err := provider.NewPushedAuthorizeRequest(t.Context(), req)
		require.NoError(t, err)
		response, err := provider.NewPushedAuthorizeResponse(t.Context(), ar, NewEmptySession())
		require.NoError(t, err)
		storedURI = response.GetRequestURI()
	}

	// Keep query and body parameters separate to exercise the same precedence as incoming HTTP requests
	query := url.Values{}
	if tt.queryURI != "" {
		uri := tt.queryURI
		if uri == "stored" {
			uri = storedURI
		}
		query.Set("request_uri", uri)
	}
	for _, uri := range tt.bodyURI {
		if uri == "stored" {
			uri = storedURI
		}
		params.Add("request_uri", uri)
	}
	body := ""
	contentType := "application/x-www-form-urlencoded"
	if tt.method == http.MethodPost {
		body = params.Encode()
	} else {
		maps.Copy(query, params)
	}
	if tt.multipart {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		for k, values := range params {
			for _, value := range values {
				require.NoError(t, writer.WriteField(k, value))
			}
		}
		require.NoError(t, writer.Close())
		body = buf.String()
		contentType = writer.FormDataContentType()
	}
	if tt.malformed {
		body = "request_uri=%zz"
	}
	req := httptest.NewRequestWithContext(t.Context(), tt.method, "/authorize?"+query.Encode(), strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	router := gin.New()
	router.Handle(tt.method, "/authorize", func(c *gin.Context) {
		authz.SetPrincipal(c, &authz.Principal{
			Kind:               authz.KindSession,
			UserID:             userID,
			Scopes:             authz.UserScopes(false, authz.KindSession),
			AuthenticationTime: time.Now().UTC().Add(-time.Minute),
		})
		handler.authorize(c)
	})
	router.ServeHTTP(rec, req)

	// Rejections must neither return nor persist a code, while valid PAR must be consumed
	location, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	var codeCount int64
	require.NoError(t, db.Model(&OAuth2Session{}).Where("kind = ?", sessionKindAuthorizeCode).Count(&codeCount).Error)
	if tt.wantCode {
		require.Equal(t, http.StatusSeeOther, rec.Code)
		require.NotEmpty(t, location.Query().Get("code"), rec.Body.String())
		require.Empty(t, location.Query().Get("error"))
		require.EqualValues(t, 1, codeCount)
	} else {
		require.Empty(t, location.Query().Get("code"))
		require.NotEmpty(t, location.Query().Get("error"))
		require.Zero(t, codeCount)
	}
	if tt.createPAR {
		var parCount int64
		require.NoError(t, db.Model(&OAuth2Session{}).Where("kind = ? AND key = ? AND active = ?", sessionKindPAR, sessionKey(storedURI), true).Count(&parCount).Error)
		if tt.wantCode {
			require.Zero(t, parCount)
		} else {
			require.EqualValues(t, 1, parCount)
		}
	}
}

func TestAuthorizationHandlerCancelsInteraction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		baseURL     = "https://issuer.example.com"
		callbackURL = "https://client.example.com/callback"
		clientID    = "cancel-client"
	)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	for _, tt := range []struct {
		name       string
		cancel     bool
		wantDenied bool
	}{
		{name: "cancel ends the request at the app", cancel: true, wantDenied: true},
		{name: "resuming without cancel does not deny", cancel: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			require.NoError(t, db.Create(&model.Client{
				ID:           clientID,
				Name:         "Cancel client",
				CallbackURLs: datatype.StringList{callbackURL},
				IsPublic:     true,
				PkceEnabled:  true,
			}).Error)
			interaction := InteractionSession{
				ClientID:               clientID,
				AuthenticationRequired: true,
				RequestedAt:            datatype.DateTime(time.Now()),
				Parameters: InteractionSessionParameters{
					"client_id":             clientID,
					"response_type":         "code",
					"redirect_uri":          callbackURL,
					"scope":                 "openid",
					"state":                 "state-with-enough-entropy",
					"code_challenge":        "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
					"code_challenge_method": "S256",
				},
			}
			require.NoError(t, db.Create(&interaction).Error)

			provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{
				BaseURL: baseURL, TokenBaseURL: baseURL, Secret: []byte("test-secret"), InternalTokenKeys: testInternalTokenKeys,
			}, nil)
			require.NoError(t, err)
			service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)
			handler := newAuthorizationHandler(provider, service, nil)

			// A signed-out visitor can cancel too, since the sign-in step offers Cancel
			target := "/authorize?interaction=" + interaction.ID
			if tt.cancel {
				target += "&cancel=true"
			}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
			rec := httptest.NewRecorder()
			router := gin.New()
			router.GET("/authorize", func(c *gin.Context) {
				authz.SetPrincipal(c, &authz.Principal{})
				handler.authorize(c)
			})
			router.ServeHTTP(rec, req)

			location, err := url.Parse(rec.Header().Get("Location"))
			require.NoError(t, err)
			var remaining int64
			require.NoError(t, db.Model(&InteractionSession{}).Where("id = ?", interaction.ID).Count(&remaining).Error)
			if tt.wantDenied {
				require.Equal(t, callbackURL, location.Scheme+"://"+location.Host+location.Path, rec.Body.String())
				require.Equal(t, "access_denied", location.Query().Get("error"))
				require.Equal(t, "state-with-enough-entropy", location.Query().Get("state"))
				require.Zero(t, remaining)
			} else {
				require.NotEqual(t, "access_denied", location.Query().Get("error"))
				require.EqualValues(t, 1, remaining)
				require.Empty(t, rec.Result().Cookies(), "a link to an interaction must not make it one that this browser started")
			}
		})
	}
}

func TestAuthorizationHandlerIgnoresBodyWhenResumingInteraction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		baseURL          = "https://issuer.example.com"
		callbackURL      = "https://client.example.com/callback"
		otherCallbackURL = "https://client.example.com/other"
		clientID         = "resume-client"
		userID           = "test-user"
	)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:           clientID,
		Name:         "Resume client",
		CallbackURLs: datatype.StringList{callbackURL, otherCallbackURL},
		Credentials:  testClientCredentials("test-client-secret"),
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID, Scope: datatype.StringList{"openid"}}).Error)
	interaction := InteractionSession{
		ClientID:    clientID,
		Scopes:      datatype.StringList{"openid"},
		RequestedAt: datatype.DateTime(time.Now()),
		Parameters: InteractionSessionParameters{
			"client_id":     clientID,
			"response_type": "code",
			"redirect_uri":  callbackURL,
			"scope":         "openid",
			"state":         "state-with-enough-entropy",
		},
	}
	require.NoError(t, db.Create(&interaction).Error)

	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{
		BaseURL: baseURL, TokenBaseURL: baseURL, Secret: []byte("test-secret"), InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)
	handler := newAuthorizationHandler(provider, service, nil)

	form := url.Values{"redirect_uri": {otherCallbackURL}, "state": {"state-from-the-request-body"}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/authorize?interaction="+interaction.ID, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router := gin.New()
	router.POST("/authorize", func(c *gin.Context) {
		authz.SetPrincipal(c, &authz.Principal{
			Kind:               authz.KindSession,
			UserID:             userID,
			Scopes:             authz.UserScopes(false, authz.KindSession),
			AuthenticationTime: time.Now().UTC().Add(-time.Minute),
		})
		handler.authorize(c)
	})
	router.ServeHTTP(rec, req)

	location, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	require.NotEmpty(t, location.Query().Get("code"), rec.Body.String())
	require.Equal(t, callbackURL, location.Scheme+"://"+location.Host+location.Path)
	require.Equal(t, "state-with-enough-entropy", location.Query().Get("state"))
}

// A metadata document client's host can hold a request open until after the user was signed out everywhere
func TestAuthorizationHandlerRefusesAGrantForASessionThatEnded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		baseURL     = "https://issuer.example.com"
		callbackURL = "https://client.example.com/callback"
		clientID    = "client"
		userID      = "test-user"
	)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Client", CallbackURLs: datatype.StringList{callbackURL}, Credentials: testClientCredentials("test-client-secret")}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID, Scope: datatype.StringList{"openid"}}).Error)
	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: key}, Config{BaseURL: baseURL, TokenBaseURL: baseURL, Secret: []byte("test-secret"), InternalTokenKeys: testInternalTokenKeys}, nil)
	require.NoError(t, err)

	for _, active := range []bool{true, false} {
		// The user signed in only for this request, so the grant ends the session and is tied to none
		interaction := InteractionSession{
			ClientID:    clientID,
			Scopes:      datatype.StringList{"openid"},
			RequestedAt: datatype.DateTime(time.Now().Add(-time.Minute)),
			Parameters: InteractionSessionParameters{
				"client_id":     clientID,
				"response_type": "code",
				"redirect_uri":  callbackURL,
				"scope":         "openid",
				"state":         "state-with-enough-entropy",
			},
		}
		require.NoError(t, db.Create(&interaction).Error)
		handler := newAuthorizationHandler(provider, newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil), fakeSessions{"session": active})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/authorize?interaction="+interaction.ID, nil)
		req.AddCookie(&http.Cookie{Name: cookie.InteractionCookieName, Value: interaction.ID, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		rec := httptest.NewRecorder()
		router := gin.New()
		router.GET("/authorize", func(c *gin.Context) {
			authz.SetPrincipal(c, &authz.Principal{Kind: authz.KindSession, UserID: userID, SessionID: "session", Scopes: authz.UserScopes(false, authz.KindSession), AuthenticationTime: time.Now().UTC()})
			handler.authorize(c)
		})
		router.ServeHTTP(rec, req)

		location, err := url.Parse(rec.Header().Get("Location"))
		require.NoError(t, err)
		if active {
			require.NotEmpty(t, location.Query().Get("code"))
		} else {
			require.Empty(t, location.Query().Get("code"))
			require.Equal(t, "login_required", location.Query().Get("error"))
		}
	}
}
