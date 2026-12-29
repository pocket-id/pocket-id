package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPreviousDomainMiddleware(t *testing.T) {
	tests := []struct {
		name string
		url  string
		host string
		want string
	}{
		{name: "redirects the previous domain with path and query", url: "https://old.example.com/login?redirect=%2Fsettings", want: "https://new.example.com/login?redirect=%2Fsettings"},
		{name: "ignores the port of the request", url: "https://old.example.com:443/login", want: "https://new.example.com/login"},
		{name: "matches the domain in any case", url: "https://OLD.Example.com/login", want: "https://new.example.com/login"},
		{name: "never leaves the current address", url: "x:.evil.example/login", host: "old.example.com", want: "https://new.example.com/"},
		{name: "keeps serving the related origins", url: "https://old.example.com/.well-known/webauthn"},
		{name: "leaves the current domain alone", url: "https://new.example.com/login"},
	}

	gin.SetMode(gin.TestMode)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			router.Use(PreviousDomainMiddleware("old.example.com", "https://new.example.com"))
			router.NoRoute(func(c *gin.Context) {
				c.Status(http.StatusOK)
			})

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.url, http.NoBody)
			if tt.host != "" {
				req.Host = tt.host
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			require.Equal(t, tt.want, w.Header().Get("Location"))
			if tt.want == "" {
				require.Equal(t, http.StatusOK, w.Code)
			} else {
				require.Equal(t, http.StatusTemporaryRedirect, w.Code)
			}
		})
	}
}
