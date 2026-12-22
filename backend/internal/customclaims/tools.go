package customclaims

import (
	"context"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
)

// releaseNote tells the model how custom claims reach apps, which every claims tool affects
const releaseNote = "Apps receive custom claims only if their client's claim mapping policy releases them; the built-in policy adds them to the ID token and userinfo with the profile scope. A user claim overrides a group claim with the same key, unless preferGroupCustomClaims is on. Changes apply from the next token an app gets."

// RegisterTools registers the MCP tools that change the custom claims of users and user groups
func (m *Module) RegisterTools(t *mcp.Tools) {
	mcp.AddTool(t, mcp.Tool{
		Name:        "set_user_custom_claims",
		Description: "Set custom claims of a user, adding new keys and overwriting the values of existing ones. The user's other claims stay. " + releaseNote,
		Effect:      mcp.Write,
	}, authz.UsersWrite, m.handler.setUserCustomClaimsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "remove_user_custom_claims",
		Description: "Remove custom claims of a user by key. Fails if the user has no claim with one of the keys. " + releaseNote,
		Effect:      mcp.Write,
	}, authz.UsersWrite, m.handler.removeUserCustomClaimsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "set_group_custom_claims",
		Description: "Set custom claims of a user group, which its members receive, adding new keys and overwriting the values of existing ones. The group's other claims stay. " + releaseNote,
		Effect:      mcp.Write,
	}, authz.GroupsWrite, m.handler.setGroupCustomClaimsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "remove_group_custom_claims",
		Description: "Remove custom claims of a user group by key. Fails if the group has no claim with one of the keys. " + releaseNote,
		Effect:      mcp.Write,
	}, authz.GroupsWrite, m.handler.removeGroupCustomClaimsTool)
}

type setUserCustomClaimsInput struct {
	UserID string                 `json:"userId" jsonschema:"ID of the user"`
	Claims []CustomClaimCreateDto `json:"claims" jsonschema:"Claims to add or overwrite"`
}

type removeUserCustomClaimsInput struct {
	UserID string   `json:"userId" jsonschema:"ID of the user"`
	Keys   []string `json:"keys" jsonschema:"Keys of the claims to remove"`
}

type setGroupCustomClaimsInput struct {
	GroupID string                 `json:"groupId" jsonschema:"ID of the group"`
	Claims  []CustomClaimCreateDto `json:"claims" jsonschema:"Claims to add or overwrite"`
}

type removeGroupCustomClaimsInput struct {
	GroupID string   `json:"groupId" jsonschema:"ID of the group"`
	Keys    []string `json:"keys" jsonschema:"Keys of the claims to remove"`
}

type customClaimsResult struct {
	CustomClaims []dto.CustomClaimDto `json:"customClaims"`
}

func (h *handler) setUserCustomClaimsTool(ctx context.Context, _ mcp.Call, input setUserCustomClaimsInput) (any, error) {
	return h.setCustomClaims(ctx, ownerUser, input.UserID, input.Claims)
}

func (h *handler) removeUserCustomClaimsTool(ctx context.Context, _ mcp.Call, input removeUserCustomClaimsInput) (any, error) {
	return h.removeCustomClaims(ctx, ownerUser, input.UserID, input.Keys)
}

func (h *handler) setGroupCustomClaimsTool(ctx context.Context, _ mcp.Call, input setGroupCustomClaimsInput) (any, error) {
	return h.setCustomClaims(ctx, ownerUserGroup, input.GroupID, input.Claims)
}

func (h *handler) removeGroupCustomClaimsTool(ctx context.Context, _ mcp.Call, input removeGroupCustomClaimsInput) (any, error) {
	return h.removeCustomClaims(ctx, ownerUserGroup, input.GroupID, input.Keys)
}

// setCustomClaims adds the given claims to the owner's current ones, replacing claims with the same key
func (h *handler) setCustomClaims(ctx context.Context, ownerType idType, ownerID string, claims []CustomClaimCreateDto) (customClaimsResult, error) {
	// Normalize the keys before comparing them with the saved ones, which were normalized the same way
	if err := httpserver.Validate(&claims); err != nil {
		return customClaimsResult{}, err
	}

	// Duplicate keys in the input stay in the new set, so the service rejects them instead of one silently winning
	return h.changeCustomClaims(ctx, ownerType, ownerID, func(current []CustomClaimCreateDto) ([]CustomClaimCreateDto, error) {
		kept := slices.DeleteFunc(current, func(claim CustomClaimCreateDto) bool {
			return slices.ContainsFunc(claims, func(newClaim CustomClaimCreateDto) bool { return newClaim.Key == claim.Key })
		})
		return append(kept, claims...), nil
	})
}

// removeCustomClaims removes the claims with the given keys, rejecting keys the owner has no claim for
func (h *handler) removeCustomClaims(ctx context.Context, ownerType idType, ownerID string, keys []string) (customClaimsResult, error) {
	for i, key := range keys {
		keys[i] = norm.NFC.String(key)
	}

	return h.changeCustomClaims(ctx, ownerType, ownerID, func(current []CustomClaimCreateDto) ([]CustomClaimCreateDto, error) {
		// Report every unknown key at once, so the model can correct them in one retry
		var unknownKeys []string
		for _, key := range keys {
			if !slices.ContainsFunc(current, func(claim CustomClaimCreateDto) bool { return claim.Key == key }) {
				unknownKeys = append(unknownKeys, key)
			}
		}
		if len(unknownKeys) > 0 {
			return nil, apperror.InvalidField("keys", "not_found", "contains keys without a custom claim: "+strings.Join(unknownKeys, ", "))
		}

		return slices.DeleteFunc(current, func(claim CustomClaimCreateDto) bool { return slices.Contains(keys, claim.Key) }), nil
	})
}

func (h *handler) changeCustomClaims(ctx context.Context, ownerType idType, ownerID string, change func(current []CustomClaimCreateDto) ([]CustomClaimCreateDto, error)) (customClaimsResult, error) {
	claims, err := h.service.changeCustomClaims(ctx, ownerType, ownerID, change)
	if err != nil {
		return customClaimsResult{}, err
	}

	result := customClaimsResult{CustomClaims: []dto.CustomClaimDto{}}
	err = dto.MapStructList(claims, &result.CustomClaims)
	return result, err
}
