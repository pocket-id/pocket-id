package users

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/customclaims"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// sessionAuthenticator signs every request in as the user tim
type sessionAuthenticator struct{}

func (sessionAuthenticator) Kinds() authz.PrincipalKind {
	return authz.KindSession
}

func (sessionAuthenticator) Present(*gin.Context) bool {
	return true
}

func (sessionAuthenticator) Authenticate(*gin.Context) (*authz.Principal, error) {
	return &authz.Principal{Kind: authz.KindSession, UserID: "tim", Scopes: authz.UserScopes(false, authz.KindSession)}, nil
}

func TestUpdateOwnCustomFieldsRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, db.Create(&model.User{Base: model.Base{ID: "tim"}, Username: "tim"}).Error)
	config := appconfig.NewTestConfig(nil)
	config.UserFields = `[{"key":"ssh","label":"SSH","userAccess":"editable"},{"key":"dept","label":"Department","userAccess":"readonly"}]`
	resolver := appconfig.StaticResolver{Config: config}
	module := New(Dependencies{DB: db, AppConfig: resolver, CustomClaims: customclaims.New(db, resolver)})

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}
		if appErr, ok := errors.AsType[*apperror.Error](c.Errors.Last().Err); ok {
			c.Status(appErr.HTTPStatus())
		}
	})
	module.RegisterRoutes(authz.NewMiddleware(nil, sessionAuthenticator{}).Router(router.Group("/api")), func(*gin.Context) {})

	put := func(body string) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/users/me/custom-fields", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}

	require.Equal(t, http.StatusBadRequest, put(`{"dept":"IT"}`).Code)
	response := put(`{"ssh":"ssh-ed25519 A"}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.JSONEq(t, `[{"key":"ssh","value":"ssh-ed25519 A"}]`, response.Body.String())
}
