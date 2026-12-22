package oidc

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// newProtocolTestRouter serves the module's routes with the given clients
// Without any, a request that isn't refused earlier fails at the client lookup
func newProtocolTestRouter(t *testing.T, clients ...model.Client) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	const baseURL = "https://issuer.example.com"
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	db := testutils.NewDatabaseForTest(t)
	for _, client := range clients {
		require.NoError(t, db.Create(&client).Error)
	}
	provider, err := newProvider(NewStore(db, nil), nil, testTokenSigner{key: key}, Config{
		BaseURL: baseURL, TokenBaseURL: baseURL, Secret: []byte("test-secret"), InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)
	claims := newClaimsService(db, nil, baseURL, nil, appconfig.StaticResolver{})
	module := &Module{
		authorizationHandler: newAuthorizationHandler(provider, newAuthorizationService(db, newInteractionSessionService(db), claims, nil, nil, nil), nil),
		parHandler:           newPARHandler(provider),
	}

	engine := gin.New()
	root := authz.NewMiddleware(nil, fakeSessionAuthenticator{}).Router(engine.Group("/"))
	next := func(*gin.Context) {}
	module.RegisterRoutes(root, root.Group("/api"), next, next, next, next)
	return engine
}

func TestPushedAuthorizationRequestRefusesOversizedForm(t *testing.T) {
	form := url.Values{"client_id": {"unknown"}, "state": {strings.Repeat("a", maxRequestParametersSize)}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/par", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	newProtocolTestRouter(t).ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "The authorization request is too large.")
}

// A request object is much smaller than the claims it adds to the stored form when their characters have to be escaped
func TestPushedAuthorizationRequestRefusesOversizedRequestObject(t *testing.T) {
	const callbackURL = "https://client.example.com/callback"
	router := newProtocolTestRouter(t, model.Client{Base: model.Base{ID: "public"}, Name: "Public", IsPublic: true, CallbackURLs: datatype.StringList{callbackURL}})
	push := func(state string) *httptest.ResponseRecorder {
		header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
		payload := base64.RawURLEncoding.EncodeToString([]byte(`{"state":"` + state + `"}`))
		form := url.Values{
			"client_id":             {"public"},
			"response_type":         {"code"},
			"redirect_uri":          {callbackURL},
			"scope":                 {"openid"},
			"code_challenge":        {"E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"},
			"code_challenge_method": {"S256"},
			"request":               {header + "." + payload + "."},
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/par", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	rec := push("state-with-enough-entropy")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	rec = push(strings.Repeat("<", maxRequestParametersSize/2))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "The authorization request is too large.")
}

func TestParseProtocolFormIgnoresTheBodyOfGetRequests(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("request_uri", "body"))
	require.NoError(t, writer.Close())

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/authorize?client_id=url", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	require.NoError(t, parseProtocolForm(req))
	require.Equal(t, url.Values{"client_id": {"url"}}, req.Form)
}

func TestParseStoredProtocolFormBoundsEveryParameter(t *testing.T) {
	parse := func(form url.Values) error {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return parseStoredProtocolForm(req)
	}
	large := strings.Repeat("a", maxRequestParametersSize)

	require.ErrorIs(t, parse(url.Values{"client_id": {"client"}, "state": {large}}), fosite.ErrInvalidRequest)
	require.ErrorIs(t, parse(url.Values{"client_id": {"client"}, large: {""}}), fosite.ErrInvalidRequest)
	require.ErrorIs(t, parse(url.Values{"client_id": {"client"}, "state": {strings.Repeat("<", maxRequestParametersSize/2)}}), fosite.ErrInvalidRequest)
	require.NoError(t, parse(url.Values{"client_id": {"client"}, "client_assertion": {large}}))
}
