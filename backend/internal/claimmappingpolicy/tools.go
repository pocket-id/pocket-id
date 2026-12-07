package claimmappingpolicy

import (
	"context"
	"slices"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// RegisterTools registers the MCP tools for managing OIDC claim mapping policies
func (m *Module) RegisterTools(t *mcp.Tools) {
	mcp.AddTool(t, mcp.Tool{
		Name:        "search_claim_mapping_policies",
		Description: "Search OIDC claim mapping policies by name. Without a query, lists all policies. A policy decides which claims the ID token, access token and userinfo response of the clients on it carry, and the default policy applies to every client without a policy of its own.",
		Effect:      mcp.ReadOnly,
	}, authz.OidcClaimMappingPoliciesRead, m.handler.searchPoliciesTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "get_claim_mapping_policy",
		Description: "Get an OIDC claim mapping policy by ID, including its claim mappings and the clients assigned to it (at most 100). The default policy also applies to every client without a policy of its own, which clientCount includes but clients doesn't list. The built-in policy has the ID " + BuiltInClaimMappingPolicyID + ". Clients are assigned with the claimMappingPolicyId of update_oidc_client.",
		Effect:      mcp.ReadOnly,
	}, authz.OidcClaimMappingPoliciesRead, m.handler.getPolicyTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "create_claim_mapping_policy",
		Description: "Create an OIDC claim mapping policy. A policy replaces the built-in mappings instead of extending them, so a client on it gets only the claims it maps: get the built-in policy (ID " + BuiltInClaimMappingPolicyID + ") with get_claim_mapping_policy, copy its mappings and change only what's needed. isDefault=true makes it the default at once, which changes the claims of every client without a policy of its own. Assign it to a client with the claimMappingPolicyId of update_oidc_client.",
		Effect:      mcp.Write,
	}, authz.OidcClaimMappingPoliciesWrite, m.handler.createPolicyTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "update_claim_mapping_policy",
		Description: "Rename an OIDC claim mapping policy or change whether it is the default. Only the given fields change. isDefault=true moves the default from the current default policy, which changes the claims of every client without a policy of its own at once, and isDefault=false makes the built-in policy the default again. The built-in policy can't be changed except to make it the default. Change the mappings with add_claim_mappings and remove_claim_mappings.",
		Effect:      mcp.Write,
	}, authz.OidcClaimMappingPoliciesWrite, m.handler.updatePolicyTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "delete_claim_mapping_policy",
		Description: "Delete an OIDC claim mapping policy permanently. Its clients fall back to the default policy, and deleting the default policy makes the built-in policy the default. The built-in policy can't be deleted.",
		Effect:      mcp.Destructive,
	}, authz.OidcClaimMappingPoliciesWrite, m.handler.deletePolicyTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "add_claim_mappings",
		Description: "Add claim mappings to an OIDC claim mapping policy, replacing the mapping of a claim the policy already maps. Changes the claims of every client on the policy at once, and of every client without a policy of its own when it is the default. The built-in policy can't be changed, create a policy from its mappings instead.",
		Effect:      mcp.Write,
	}, authz.OidcClaimMappingPoliciesWrite, m.handler.addClaimMappingsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "remove_claim_mappings",
		Description: "Remove claim mappings from an OIDC claim mapping policy by claim name. The clients on the policy stop getting those claims, and may no longer request a custom scope that no remaining mapping uses. The built-in policy can't be changed.",
		Effect:      mcp.Write,
	}, authz.OidcClaimMappingPoliciesWrite, m.handler.removeClaimMappingsTool)
}

type searchPoliciesInput struct {
	Query string `json:"query,omitempty" jsonschema:"Text to match against the policy name"`
	mcp.ListInput
}

type policyIDInput struct {
	ID string `json:"id" jsonschema:"ID of the claim mapping policy"`
}

// claimMappingInput has the fields of OidcClaimMappingDto in the same order, so it converts to it
type claimMappingInput struct {
	ClaimName   string   `json:"claimName" jsonschema:"Name of the claim, such as preferred_username, or * together with sourceType custom_claim and sourceValue * to pass every custom claim through under its own name. Claims Pocket ID sets itself can't be mapped: sub, iss, aud, exp, iat, nbf, jti, auth_time, nonce, acr, amr, azp, at_hash, c_hash, rat, sid, scope, scp, client_id and type"`
	SourceType  string   `json:"sourceType" jsonschema:"Where the value comes from: user_field, custom_claim or static"`
	SourceValue string   `json:"sourceValue" jsonschema:"For user_field one of id, email, email_verified, first_name, last_name, display_name, full_name, username, locale, picture (URL of the profile picture) or groups (list of the names of the user's groups). For custom_claim the key of a custom claim of the user or of one of their groups, or * for all of them. For static the value itself, which is parsed as JSON when it is valid JSON, such as true, 42 or [\"a\"], and sent as a string otherwise"`
	Scope       []string `json:"scope" jsonschema:"Scopes that release the claim, at least one, where the claim is sent when the client requested any of them. Built-in scopes are openid, profile, email, groups and offline_access, and any other must be the key of an existing custom scope"`
	AccessToken bool     `json:"accessToken,omitempty" jsonschema:"Whether the claim goes into the access token. At least one of accessToken, idToken and userInfo must be true"`
	IDToken     bool     `json:"idToken,omitempty" jsonschema:"Whether the claim goes into the ID token"`
	UserInfo    bool     `json:"userInfo,omitempty" jsonschema:"Whether the claim is returned by the userinfo endpoint"`
}

type createPolicyInput struct {
	Name          string              `json:"name" jsonschema:"Name of the policy"`
	IsDefault     bool                `json:"isDefault,omitempty" jsonschema:"Whether the policy becomes the default, which applies to every client without a policy of its own"`
	ClaimMappings []claimMappingInput `json:"claimMappings" jsonschema:"The claims the policy releases, which replace the built-in mappings rather than extending them"`
}

type updatePolicyInput struct {
	ID        string  `json:"id" jsonschema:"ID of the claim mapping policy"`
	Name      *string `json:"name,omitempty"`
	IsDefault *bool   `json:"isDefault,omitempty" jsonschema:"Whether the policy is the default, which applies to every client without a policy of its own"`
}

type addClaimMappingsInput struct {
	ID            string              `json:"id" jsonschema:"ID of the claim mapping policy"`
	ClaimMappings []claimMappingInput `json:"claimMappings" jsonschema:"Mappings to add, each replacing the policy's mapping of the same claim name"`
}

type removeClaimMappingsInput struct {
	ID         string   `json:"id" jsonschema:"ID of the claim mapping policy"`
	ClaimNames []string `json:"claimNames" jsonschema:"Claim names whose mappings to remove"`
}

// policySummary is a policy in a list, without the mappings that get_claim_mapping_policy returns
type policySummary struct {
	OidcClaimMappingPolicyMetadataDto
	BuiltIn bool `json:"builtIn"`
}

type policyClient struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type policyResult struct {
	OidcClaimMappingPolicyDto
	BuiltIn bool           `json:"builtIn"`
	Clients []policyClient `json:"clients"`
}

func (h *handler) searchPoliciesTool(ctx context.Context, _ mcp.Call, input searchPoliciesInput) (any, error) {
	policies, err := h.listPolicies(ctx, input.Query, input.Options())
	if err != nil {
		return nil, err
	}

	summaries := make([]policySummary, len(policies.Data))
	for i, policy := range policies.Data {
		summaries[i] = policySummary{OidcClaimMappingPolicyMetadataDto: policy, BuiltIn: policy.ID == BuiltInClaimMappingPolicyID}
	}
	return dto.Paginated[policySummary]{Data: summaries, Pagination: policies.Pagination}, nil
}

func (h *handler) getPolicyTool(ctx context.Context, _ mcp.Call, input policyIDInput) (any, error) {
	policy, err := h.service.GetClaimMappingPolicy(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	return h.toPolicyResult(ctx, policy)
}

func (h *handler) createPolicyTool(ctx context.Context, _ mcp.Call, input createPolicyInput) (any, error) {
	createDto := OidcClaimMappingPolicyDto{
		OidcClaimMappingPolicyMetadataDto: OidcClaimMappingPolicyMetadataDto{Name: input.Name, IsDefault: input.IsDefault},
		ClaimMappings:                     toClaimMappingDtos(input.ClaimMappings),
	}
	if err := httpserver.Validate(&createDto); err != nil {
		return nil, err
	}

	policy, err := h.service.CreateClaimMappingPolicy(ctx, createDto)
	if err != nil {
		return nil, err
	}
	return h.toPolicyResult(ctx, policy)
}

func (h *handler) updatePolicyTool(ctx context.Context, _ mcp.Call, input updatePolicyInput) (any, error) {
	return h.changePolicy(ctx, input.ID, func(policy *OidcClaimMappingPolicyDto) error {
		mcp.SetIfPresent(&policy.Name, input.Name)
		mcp.SetIfPresent(&policy.IsDefault, input.IsDefault)
		return nil
	})
}

func (h *handler) deletePolicyTool(ctx context.Context, _ mcp.Call, input policyIDInput) (any, error) {
	if err := h.service.DeleteClaimMappingPolicy(ctx, input.ID); err != nil {
		return nil, err
	}
	return mcp.Deleted, nil
}

func (h *handler) addClaimMappingsTool(ctx context.Context, _ mcp.Call, input addClaimMappingsInput) (any, error) {
	return h.changePolicy(ctx, input.ID, func(policy *OidcClaimMappingPolicyDto) error {
		for _, mapping := range toClaimMappingDtos(input.ClaimMappings) {
			i := slices.IndexFunc(policy.ClaimMappings, func(m OidcClaimMappingDto) bool { return m.ClaimName == mapping.ClaimName })
			if i < 0 {
				policy.ClaimMappings = append(policy.ClaimMappings, mapping)
			} else {
				policy.ClaimMappings[i] = mapping
			}
		}
		return nil
	})
}

func (h *handler) removeClaimMappingsTool(ctx context.Context, _ mcp.Call, input removeClaimMappingsInput) (any, error) {
	return h.changePolicy(ctx, input.ID, func(policy *OidcClaimMappingPolicyDto) error {
		// Reject a claim the policy doesn't map, so the model learns about a misspelled name instead of seeing nothing change
		for _, claimName := range input.ClaimNames {
			if !slices.ContainsFunc(policy.ClaimMappings, func(m OidcClaimMappingDto) bool { return m.ClaimName == claimName }) {
				return apperror.ValidationMessage("the policy has no mapping for the claim '" + claimName + "'")
			}
		}

		policy.ClaimMappings = slices.DeleteFunc(policy.ClaimMappings, func(m OidcClaimMappingDto) bool {
			return slices.Contains(input.ClaimNames, m.ClaimName)
		})
		return nil
	})
}

// changePolicy applies change to the policy while the service holds its lock, so concurrent changes to its mappings aren't lost, and validates the result like a PATCH
func (h *handler) changePolicy(ctx context.Context, policyID string, change func(policy *OidcClaimMappingPolicyDto) error) (any, error) {
	policy, err := h.service.UpdateClaimMappingPolicy(ctx, policyID, func(current any) (OidcClaimMappingPolicyDto, error) {
		var updateDto OidcClaimMappingPolicyDto
		if err := dto.MapStruct(current, &updateDto); err != nil {
			return updateDto, err
		}

		// Keep the stored mappings apart from the ones change edits in place, so the validation can tell stored violations from new ones
		currentDto := updateDto
		currentDto.ClaimMappings = slices.Clone(updateDto.ClaimMappings)
		if err := change(&updateDto); err != nil {
			return updateDto, err
		}
		return updateDto, dto.ValidateUpdate(&currentDto, &updateDto)
	})
	if err != nil {
		return nil, err
	}
	return h.toPolicyResult(ctx, policy)
}

func (h *handler) toPolicyResult(ctx context.Context, policy OidcClaimMappingPolicy) (policyResult, error) {
	policyDto, err := h.toDto(ctx, policy)
	if err != nil {
		return policyResult{}, err
	}

	// List the clients assigned to the policy, which for the default policy leaves out the clients that use it because they have none of their own
	var options utils.ListRequestOptions
	options.Pagination.Limit = 100
	clients, _, err := h.service.ListClientsByClaimMappingPolicy(ctx, policy.ID, "", options)
	if err != nil {
		return policyResult{}, err
	}
	result := policyResult{OidcClaimMappingPolicyDto: policyDto, BuiltIn: policy.ID == BuiltInClaimMappingPolicyID}
	if err := dto.MapStructList(clients, &result.Clients); err != nil {
		return policyResult{}, err
	}
	return result, nil
}

func toClaimMappingDtos(mappings []claimMappingInput) []OidcClaimMappingDto {
	dtos := make([]OidcClaimMappingDto, len(mappings))
	for i, mapping := range mappings {
		dtos[i] = OidcClaimMappingDto(mapping)
	}
	return dtos
}
