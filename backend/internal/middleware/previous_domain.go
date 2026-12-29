package middleware

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// PreviousDomainMiddleware sends requests for the domain Pocket ID moved away from to its new address, where the passkeys of both domains work
// Only the document that lets browsers use the previous domain's passkeys at the new address is still served there
func PreviousDomainMiddleware(previousDomain, appURL string) gin.HandlerFunc {
	return func(c *gin.Context) {
		host := url.URL{Host: c.Request.Host}
		if !strings.EqualFold(host.Hostname(), previousDomain) || c.Request.URL.Path == "/.well-known/webauthn" {
			c.Next()
			return
		}

		// A request line can hold something else than a path, which would change the address the redirect leads to
		target := c.Request.URL.RequestURI()
		if !strings.HasPrefix(target, "/") {
			target = "/"
		}
		c.Redirect(http.StatusTemporaryRedirect, appURL+target)
		c.Abort()
	}
}
