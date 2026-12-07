package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStrictTransportSecurityMiddleware(t *testing.T) {
	tests := []struct {
		appURL string
		want   string
	}{
		{appURL: "https://id.example.com", want: "max-age=31536000"},
		{appURL: "http://id.example.com", want: ""},
		{appURL: "https://localhost:1511", want: ""},
		{appURL: "https://pocket-id.localhost", want: ""},
	}

	gin.SetMode(gin.TestMode)
	for _, tt := range tests {
		t.Run(tt.appURL, func(t *testing.T) {
			router := gin.New()
			router.Use(StrictTransportSecurityMiddleware(tt.appURL))
			router.GET("/test", func(c *gin.Context) {
				c.Status(http.StatusOK)
			})

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test", http.NoBody))

			require.Equal(t, tt.want, w.Header().Get("Strict-Transport-Security"))
		})
	}
}
