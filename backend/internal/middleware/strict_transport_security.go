package middleware

import (
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// StrictTransportSecurityMiddleware tells browsers to reach Pocket ID only over HTTPS when APP_URL is an HTTPS URL
// It goes by APP_URL instead of the request because a reverse proxy usually terminates TLS in front of Pocket ID
// Localhost is skipped because browsers apply the header to every port of the host, which would force HTTPS onto other local development servers
func StrictTransportSecurityMiddleware(appURL string) gin.HandlerFunc {
	u, err := url.Parse(appURL)
	enabled := err == nil && u.Scheme == "https" && u.Hostname() != "localhost" && !strings.HasSuffix(u.Hostname(), ".localhost")

	return func(c *gin.Context) {
		if enabled {
			c.Header("Strict-Transport-Security", "max-age=31536000")
		}
		c.Next()
	}
}
