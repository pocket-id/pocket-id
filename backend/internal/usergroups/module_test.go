package usergroups

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
)

// The allowed clients decide who can use a client, so groups:write alone must not be enough to change them
func TestUpdatingAllowedClientsRequiresClientsWrite(t *testing.T) {
	middleware := authz.NewMiddleware(nil)
	(&Module{}).RegisterRoutes(middleware.Router(gin.New().Group("/api")))

	scopes := map[string][]string{}
	for _, route := range middleware.Routes() {
		scopes[route.Method+" "+route.Path] = route.Security[0]["apiKey"]
	}
	require.Equal(t, []string{"groups:write", "clients:write"}, scopes["PUT /api/admin/user-groups/:id/allowed-clients"])
}
