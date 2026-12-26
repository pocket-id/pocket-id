package oidc

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
)

// Every scope is compared with those of every mapping, so a request with too many keeps a CPU busy for long
func TestClaimMappingsPreviewLimitsScopes(t *testing.T) {
	err := httpserver.Validate(&claimMappingsPreviewInput{UserID: "user", Scopes: make([]string, 1001), ClaimMappings: []claimmappingpolicy.ClaimMappingDto{}})
	require.ErrorContains(t, err, "max")
}

// A preview shows a user's claims next to the settings of the client or policy, so reading users must not be enough for it
func TestPreviewsRequireBothReadScopes(t *testing.T) {
	middleware := authz.NewMiddleware(nil)
	root := middleware.Router(gin.New().Group("/"))
	next := func(*gin.Context) {}
	(&Module{}).RegisterRoutes(root, root.Group("/api"), next, next, next, nil)

	scopes := map[string][]string{}
	for _, route := range middleware.Routes() {
		if len(route.Security) > 0 {
			scopes[route.Method+" "+route.Path] = route.Security[0]["apiKey"]
		}
	}
	require.Equal(t, []string{"clients:read", "users:read"}, scopes["GET /api/admin/clients/:id/preview/:userId"])
	require.Equal(t, []string{"claim-mapping-policies:read", "users:read"}, scopes["POST /api/admin/claim-mapping-policies/preview"])
}
