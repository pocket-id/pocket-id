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

// RegisterTools registers the MCP tools for managing claim mapping policies and custom scopes
func (m *Module) RegisterTools(t *mcp.Tools) {
	mcp.AddTool(t, mcp.Tool{
		Name:        "search_claim_mapping_policies",
		Description: "Search claim mapping policies by name. Without a query, lists all policies. A policy decides which claims the ID token, access token and userinfo response of the clients on it carry, and the default policy applies to every client without a policy of its own.",
		Effect:      mcp.ReadOnly,
	}, authz.ClaimMappingPoliciesRead, m.handler.searchPoliciesTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "get_claim_mapping_policy",
		Description: "Get a claim mapping policy by ID, including its claim mappings and the clients assigned to it (at most 100). The default policy also applies to every client without a policy of its own, which clientCount includes but clients doesn't list. The built-in policy has the ID " + BuiltInClaimMappingPolicyID + ". Clients are assigned with the claimMappingPolicyId of update_client.",
		Effect:      mcp.ReadOnly,
	}, authz.ClaimMappingPoliciesRead, m.handler.getPolicyTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "create_claim_mapping_policy",
		Description: "Create a claim mapping policy. A policy replaces the built-in mappings instead of extending them, so a client on it gets only the claims it maps: get the built-in policy (ID " + BuiltInClaimMappingPolicyID + ") with get_claim_mapping_policy, copy its mappings and change only what's needed. isDefault=true makes it the default at once, which changes the claims of every client without a policy of its own. Assign it to a client with the claimMappingPolicyId of update_client.",
		Effect:      mcp.Write,
	}, authz.ClaimMappingPoliciesWrite, m.handler.createPolicyTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "update_claim_mapping_policy",
		Description: "Rename a claim mapping policy or change whether it is the default. Only the given fields change. isDefault=true moves the default from the current default policy, which changes the claims of every client without a policy of its own at once, and isDefault=false makes the built-in policy the default again. The built-in policy can't be changed except to make it the default. Change the mappings with add_claim_mappings and remove_claim_mappings.",
		Effect:      mcp.Write,
	}, authz.ClaimMappingPoliciesWrite, m.handler.updatePolicyTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "delete_claim_mapping_policy",
		Description: "Delete a claim mapping policy permanently. Its clients fall back to the default policy, and deleting the default policy makes the built-in policy the default. The built-in policy can't be deleted.",
		Effect:      mcp.Destructive,
	}, authz.ClaimMappingPoliciesWrite, m.handler.deletePolicyTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "add_claim_mappings",
		Description: "Add claim mappings to a claim mapping policy, replacing the mapping of a claim the policy already maps. Changes the claims of every client on the policy at once, and of every client without a policy of its own when it is the default. The built-in policy can't be changed, create a policy from its mappings instead.",
		Effect:      mcp.Write,
	}, authz.ClaimMappingPoliciesWrite, m.handler.addClaimMappingsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "remove_claim_mappings",
		Description: "Remove claim mappings from a claim mapping policy by claim name. The clients on the policy stop getting those claims, and may no longer request a custom scope that no remaining mapping uses. The built-in policy can't be changed.",
		Effect:      mcp.Write,
	}, authz.ClaimMappingPoliciesWrite, m.handler.removeClaimMappingsTool)

	mcp.AddTool(t, mcp.Tool{
		Name:        "search_custom_scopes",
		Description: "Search custom scopes by key or name. Without a query, lists all custom scopes. A custom scope is an OIDC scope claim mappings can be released with besides the built-in openid, profile, email, groups, client_groups and offline_access, and policies lists the claim mapping policies that release claims with it. A client may only request a custom scope its claim mapping policy releases at least one claim with.",
		Effect:      mcp.ReadOnly,
	}, authz.ClaimMappingPoliciesRead, m.handler.searchCustomScopesTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "create_custom_scope",
		Description: "Create a custom scope. It releases nothing on its own: add claim mappings with it as scope to a claim mapping policy with add_claim_mappings, which also lets the clients on that policy request it.",
		Effect:      mcp.Write,
	}, authz.ClaimMappingPoliciesWrite, m.handler.createCustomScopeTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "update_custom_scope",
		Description: "Change the name or description of a custom scope that users see on the consent screen. Only the given fields change, and the key can't be changed.",
		Effect:      mcp.Write,
	}, authz.ClaimMappingPoliciesWrite, m.handler.updateCustomScopeTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "delete_custom_scope",
		Description: "Delete a custom scope permanently. A scope that a claim mapping is still released with can't be deleted, so remove those mappings first.",
		Effect:      mcp.Destructive,
	}, authz.ClaimMappingPoliciesWrite, m.handler.deleteCustomScopeTool)
}

type searchPoliciesInput struct {
	Query string `json:"query,omitempty" jsonschema:"Text to match against the policy name"`
	mcp.ListInput
}

type policyIDInput struct {
	ID string `json:"id" jsonschema:"ID of the claim mapping policy"`
}

// claimMappingInput has the fields of ClaimMappingDto in the same order, so it converts to it
type claimMappingInput struct {
	ClaimName   string   `json:"claimName" jsonschema:"Name of the claim, such as preferred_username, or * together with sourceType custom_claim and sourceValue * to pass every custom claim through under its own name. Claims Pocket ID sets itself can't be mapped: sub, iss, aud, exp, iat, nbf, jti, auth_time, nonce, acr, amr, azp, at_hash, c_hash, rat, sid, scope, scp, client_id and type"`
	SourceType  string   `json:"sourceType" jsonschema:"Where the value comes from: user_field, custom_claim or static"`
	SourceValue string   `json:"sourceValue" jsonschema:"For user_field one of id, email, email_verified, first_name, last_name, display_name, full_name, username, locale, picture (URL of the profile picture), groups (list of the names of the user's groups) or client_groups (only those of the user's groups that are allowed groups of the client, so an empty list for a client that is open to all users). For custom_claim the key of a custom claim of the user or of one of their groups, or * for all of them. For static the value itself, which is parsed as JSON when it is valid JSON, such as true, 42 or [\"a\"], and sent as a string otherwise"`
	Scope       []string `json:"scope" jsonschema:"Scopes that release the claim, at least one, where the claim is sent when the client requested any of them. Built-in scopes are openid, profile, email, groups, client_groups and offline_access, and any other must be the key of an existing custom scope, see search_custom_scopes and create_custom_scope"`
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
	ClaimMappingPolicyMetadataDto
	BuiltIn bool `json:"builtIn"`
}

type policyClient struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type policyResult struct {
	ClaimMappingPolicyDto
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
		summaries[i] = policySummary{ClaimMappingPolicyMetadataDto: policy, BuiltIn: policy.ID == BuiltInClaimMappingPolicyID}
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
	createDto := ClaimMappingPolicyDto{
		Name:          input.Name,
		IsDefault:     input.IsDefault,
		ClaimMappings: toClaimMappingDtos(input.ClaimMappings),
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
	return h.changePolicy(ctx, input.ID, func(policy *ClaimMappingPolicyDto) error {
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
	return h.changePolicy(ctx, input.ID, func(policy *ClaimMappingPolicyDto) error {
		// The size of the list is only validated afterwards, so searching it for every mapping would let a huge input hold the transaction open
		indexes := make(map[string]int, len(policy.ClaimMappings))
		for i, mapping := range policy.ClaimMappings {
			indexes[mapping.ClaimName] = i
		}
		for _, mapping := range toClaimMappingDtos(input.ClaimMappings) {
			i, ok := indexes[mapping.ClaimName]
			if ok {
				policy.ClaimMappings[i] = mapping
				continue
			}
			indexes[mapping.ClaimName] = len(policy.ClaimMappings)
			policy.ClaimMappings = append(policy.ClaimMappings, mapping)
		}
		return nil
	})
}

func (h *handler) removeClaimMappingsTool(ctx context.Context, _ mcp.Call, input removeClaimMappingsInput) (any, error) {
	return h.changePolicy(ctx, input.ID, func(policy *ClaimMappingPolicyDto) error {
		// Reject a claim the policy doesn't map, so the model learns about a misspelled name instead of seeing nothing change
		toRemove := make([]ClaimMappingDto, len(input.ClaimNames))
		for i, claimName := range input.ClaimNames {
			toRemove[i].ClaimName = claimName
		}
		unknown, remaining := utils.Changes(policy.ClaimMappings, toRemove, func(m ClaimMappingDto) string { return m.ClaimName })
		if len(unknown) > 0 {
			return apperror.ValidationMessage("the policy has no mapping for the claim '" + unknown[0].ClaimName + "'")
		}

		policy.ClaimMappings = remaining
		return nil
	})
}

// changePolicy applies change to the policy while the service holds its lock, so concurrent changes to its mappings aren't lost, and validates the result like a PATCH
func (h *handler) changePolicy(ctx context.Context, policyID string, change func(policy *ClaimMappingPolicyDto) error) (any, error) {
	policy, err := h.service.UpdateClaimMappingPolicy(ctx, policyID, func(current any) (ClaimMappingPolicyDto, error) {
		var updateDto ClaimMappingPolicyDto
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

func (h *handler) toPolicyResult(ctx context.Context, policy ClaimMappingPolicy) (policyResult, error) {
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
	result := policyResult{ClaimMappingPolicyDto: policyDto, BuiltIn: policy.ID == BuiltInClaimMappingPolicyID}
	if err := dto.MapStructList(clients, &result.Clients); err != nil {
		return policyResult{}, err
	}
	return result, nil
}

func toClaimMappingDtos(mappings []claimMappingInput) []ClaimMappingDto {
	dtos := make([]ClaimMappingDto, len(mappings))
	for i, mapping := range mappings {
		dtos[i] = ClaimMappingDto(mapping)
	}
	return dtos
}
