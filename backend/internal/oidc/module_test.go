package oidc

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
)

// Every scope is compared with those of every mapping, so a request with too many keeps a CPU busy for long
func TestClaimMappingsPreviewLimitsScopes(t *testing.T) {
	err := httpserver.Validate(&claimMappingsPreviewInput{UserID: "user", Scopes: make([]string, 1001), ClaimMappings: []claimmappingpolicy.ClaimMappingDto{}})
	require.ErrorContains(t, err, "max")
}
