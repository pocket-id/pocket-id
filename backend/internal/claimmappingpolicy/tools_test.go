//go:build unit

package claimmappingpolicy

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
)

func newToolTestPolicy(t *testing.T, h *handler) ClaimMappingPolicy {
	t.Helper()
	policy, err := h.service.CreateClaimMappingPolicy(t.Context(), ClaimMappingPolicyDto{
		Name: "Wiki",
		ClaimMappings: []ClaimMappingDto{
			{ClaimName: "email", SourceType: "user_field", SourceValue: "email", Scope: []string{"email"}, IDToken: true},
			{ClaimName: "nickname", SourceType: "user_field", SourceValue: "username", Scope: []string{"profile"}, IDToken: true},
		},
	})
	require.NoError(t, err)
	return policy
}

func claimNames(result policyResult) []string {
	names := make([]string, len(result.ClaimMappings))
	for i, mapping := range result.ClaimMappings {
		names[i] = mapping.ClaimName
	}
	return names
}

func TestAddClaimMappingsToolAddsAndReplacesByClaimName(t *testing.T) {
	h := newHandler(newTestService(t))
	policy := newToolTestPolicy(t, h)

	output, err := h.addClaimMappingsTool(t.Context(), mcp.Call{}, addClaimMappingsInput{ID: policy.ID, ClaimMappings: []claimMappingInput{
		{ClaimName: "nickname", SourceType: "user_field", SourceValue: "display_name", Scope: []string{"profile"}, AccessToken: true},
		{ClaimName: "tier", SourceType: "static", SourceValue: "silver", Scope: []string{"profile"}, UserInfo: true},
		{ClaimName: "tier", SourceType: "static", SourceValue: "gold", Scope: []string{"profile"}, UserInfo: true},
	}})
	require.NoError(t, err)
	result := output.(policyResult)

	require.Equal(t, "Wiki", result.Name)
	require.Equal(t, []string{"email", "nickname", "tier"}, claimNames(result))
	require.Equal(t, "display_name", result.ClaimMappings[1].SourceValue)
	require.Equal(t, "gold", result.ClaimMappings[2].SourceValue)
	require.True(t, result.ClaimMappings[1].AccessToken)
	require.False(t, result.ClaimMappings[1].IDToken)

	// The binding rules of a mapping apply, although the service doesn't check them itself
	_, err = h.addClaimMappingsTool(t.Context(), mcp.Call{}, addClaimMappingsInput{ID: policy.ID, ClaimMappings: []claimMappingInput{
		{ClaimName: "tier", SourceType: "static", SourceValue: "gold", IDToken: true},
	}})
	require.Error(t, err)
}

func TestRemoveClaimMappingsToolRejectsUnknownClaims(t *testing.T) {
	h := newHandler(newTestService(t))
	policy := newToolTestPolicy(t, h)

	_, err := h.removeClaimMappingsTool(t.Context(), mcp.Call{}, removeClaimMappingsInput{ID: policy.ID, ClaimNames: []string{"nickname", "nick_name"}})
	require.ErrorIs(t, err, apperror.ValidationMessage(""))

	output, err := h.removeClaimMappingsTool(t.Context(), mcp.Call{}, removeClaimMappingsInput{ID: policy.ID, ClaimNames: []string{"nickname"}})
	require.NoError(t, err)
	require.Equal(t, []string{"email"}, claimNames(output.(policyResult)))
}

func TestUpdatePolicyToolKeepsMappings(t *testing.T) {
	h := newHandler(newTestService(t))
	policy := newToolTestPolicy(t, h)

	output, err := h.updatePolicyTool(t.Context(), mcp.Call{}, updatePolicyInput{ID: policy.ID, Name: new("Team wiki")})
	require.NoError(t, err)
	result := output.(policyResult)
	require.Equal(t, "Team wiki", result.Name)
	require.False(t, result.IsDefault)
	require.Equal(t, []string{"email", "nickname"}, claimNames(result))
}

func TestUpdateCustomScopeToolKeepsOtherFields(t *testing.T) {
	h := newHandler(newTestService(t))
	scope, err := h.service.CreateCustomScope(t.Context(), CustomScopeDto{Key: "kuber", Name: "Kubernetes role", Description: "Your Kubernetes role", Icon: "server"})
	require.NoError(t, err)

	output, err := h.updateCustomScopeTool(t.Context(), mcp.Call{}, updateCustomScopeInput{ID: scope.ID, Name: new("Cluster role")})
	require.NoError(t, err)
	result := output.(CustomScopeDto)
	require.Equal(t, "Cluster role", result.Name)
	require.Equal(t, "kuber", result.Key)
	require.Equal(t, "Your Kubernetes role", result.Description)
	require.Equal(t, "server", result.Icon)
}
