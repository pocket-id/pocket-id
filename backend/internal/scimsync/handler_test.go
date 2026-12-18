package scimsync

import (
	"encoding/json"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
)

func TestServiceProviderResponseOmitsToken(t *testing.T) {
	output, err := serviceProviderDto(ServiceProvider{Endpoint: "https://scim.example.com", Token: "stored-token"})
	require.NoError(t, err)

	body, err := json.Marshal(output)
	require.NoError(t, err)
	require.NotContains(t, string(body), "stored-token")
	require.Contains(t, string(body), `"hasToken":true`)
}

// A sync sends every user and group to the provider's endpoint, so clients:write alone must not be enough to choose it or start a sync
func TestSendingRoutesRequireDirectoryRead(t *testing.T) {
	middleware := authz.NewMiddleware(nil)
	(&Module{}).RegisterRoutes(middleware.Router(gin.New().Group("/api")))

	scopes := map[string][]string{}
	for _, route := range middleware.Routes() {
		scopes[route.Method+" "+route.Path] = route.Security[0]["apiKey"]
	}
	directory := []string{"clients:write", "users:read", "groups:read"}
	require.Equal(t, directory, scopes["POST /api/admin/scim/service-provider"])
	require.Equal(t, directory, scopes["POST /api/admin/scim/service-provider/:id/sync"])
	require.Equal(t, directory, scopes["PUT /api/admin/scim/service-provider/:id"])
	require.Equal(t, directory, scopes["PATCH /api/admin/scim/service-provider/:id"])
	require.Equal(t, []string{"clients:write"}, scopes["DELETE /api/admin/scim/service-provider/:id"])
}
