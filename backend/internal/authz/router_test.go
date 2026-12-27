package authz

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
)

func noop(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

var noopEndpoint = httpserver.Endpoint{Handler: noop}

func TestIsDeclared(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	m := NewMiddleware(nil)
	apiGroup := engine.Group("/api")
	api := m.Router(apiGroup)

	// Declare routes through every router variant
	api.GET("/admin/users", UsersRead, noopEndpoint)
	api.Group("/api-keys").POST("", AccountAPIKeysCreate, noopEndpoint)
	api.Group("/admin").Group("/deeper").DELETE("/:id", UsersWrite, noopEndpoint)
	api.Optional().GET("/optional", AccountSession, noopEndpoint)
	api.POST("/signup", Public, noopEndpoint)
	api.Use(noop).GET("/with-middleware", AccountRead, noopEndpoint)
	m.Router(engine.Group("/")).Optional().GET("/authorize", AccountSession, noopEndpoint)

	// Register routes past the routers
	apiGroup.GET("/forgotten", noop)
	apiGroup.POST("/users", noop)

	declared := map[string]bool{}
	for _, route := range engine.Routes() {
		declared[route.Method+" "+route.Path] = m.IsDeclared(route.Method, route.Path)
	}
	require.Equal(t, map[string]bool{
		"GET /api/admin/users":         true,
		"POST /api/api-keys":           true,
		"DELETE /api/admin/deeper/:id": true,
		"GET /api/optional":            true,
		"POST /api/signup":             true,
		"GET /api/with-middleware":     true,
		"GET /authorize":               true,
		"GET /api/forgotten":           false,
		"POST /api/users":              false,
	}, declared)
}

func TestRouterUseWrapsAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()

	// The middleware added with Use runs around authorization, so it sees the error of a refused request and can render it
	var seen error
	r := NewMiddleware(nil).Router(engine.Group("/api")).Use(func(c *gin.Context) {
		c.Next()
		if len(c.Errors) > 0 {
			seen = c.Errors.Last().Err
		}
	})
	r.GET("/account", AccountRead, noopEndpoint)

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/account", nil))

	require.True(t, apperror.IsCode(seen, apperror.CodeNotSignedIn))
}

// readerFunc runs a function when the request body is read
type readerFunc func()

func (f readerFunc) Read([]byte) (int, error) {
	f()
	return 0, io.EOF
}

func TestRouterAuthorizesAfterTheBodyArrived(t *testing.T) {
	gin.SetMode(gin.TestMode)
	drainBody := func(c *gin.Context) {
		_, _ = io.Copy(io.Discard, c.Request.Body)
	}

	routes := map[string]func(r *Router){
		"JSON":     func(r *Router) { r.POST("/admin/route", UsersWrite, noopEndpoint) },
		"upload":   func(r *Router) { r.Upload(drainBody).POST("/admin/route", UsersWrite, noopEndpoint) },
		"dispatch": func(r *Router) { r.Dispatch(http.MethodPost, "/admin/route", noop) },
	}
	for name, register := range routes {
		t.Run(name, func(t *testing.T) {
			caller := &fakeAuthenticator{kind: KindAPIKey, header: "X-Key", user: "admin", admin: true}
			var requestErr error
			engine := gin.New()
			engine.Use(func(c *gin.Context) {
				c.Next()
				if len(c.Errors) > 0 {
					requestErr = c.Errors.Last().Err
				}
			})
			register(NewMiddleware(nil, caller).Router(engine.Group("/api")))

			// The caller loses their admin access while the request waits for its body
			body := readerFunc(func() { caller.admin = false })
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/admin/route", body)
			request.Header.Set("X-Key", "1")
			engine.ServeHTTP(httptest.NewRecorder(), request)

			require.True(t, apperror.IsCode(requestErr, apperror.CodeForbidden))
		})
	}
}

func TestRouterRejectsUnknownScopes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := NewMiddleware(nil).Router(gin.New().Group("/api"))

	require.PanicsWithValue(t, `route GET /api/users requires unknown scope "users:everything"`, func() {
		r.GET("/users", Scope("users:everything"), noopEndpoint)
	})
}

func TestRouterKeepsAdminScopesBelowTheAdminPrefix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := NewMiddleware(nil).Router(gin.New().Group("/api"))

	require.Panics(t, func() { r.GET("/users", UsersRead, noopEndpoint) })
	require.Panics(t, func() { r.GET("/admin/me", AccountRead, noopEndpoint) })
	require.Panics(t, func() { r.GET("/admin/logo", Public, noopEndpoint) })
	require.Panics(t, func() { r.GET("/admin/version", Authenticated, noopEndpoint) })
	require.Panics(t, func() { r.Dispatch(http.MethodPost, "/mcp", noop) })
	require.NotPanics(t, func() { r.Group("/admin").GET("/users", UsersRead, noopEndpoint) })
}

func TestJoinPathsMatchesGin(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, test := range []struct{ base, relative string }{
		{"/api", ""},
		{"/api", "/users"},
		{"/api/", "users"},
		{"/api", "/users/"},
		{"/", "/authorize"},
		{"/api/api-keys", ""},
	} {
		engine := gin.New()
		engine.Group(test.base).GET(test.relative, noop)

		require.Equal(t, engine.Routes()[0].Path, joinPaths(engine.Group(test.base).BasePath(), test.relative), "%+v", test)
	}
}
