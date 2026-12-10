package claimmappingpolicy

import (
	"context"

	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
)

type searchCustomScopesInput struct {
	Query string `json:"query,omitempty" jsonschema:"Text to match against the scope key or name"`
	mcp.ListInput
}

type customScopeIDInput struct {
	ID string `json:"id" jsonschema:"ID of the custom scope"`
}

type createCustomScopeInput struct {
	Key         string `json:"key" jsonschema:"The scope as clients request it, such as orders, which can't be changed later and must not be a built-in scope, a Pocket ID API scope or the key of an API permission"`
	Name        string `json:"name" jsonschema:"Short name shown to users on the consent screen"`
	Description string `json:"description" jsonschema:"What the scope gives the client access to, shown to users on the consent screen"`
}

type updateCustomScopeInput struct {
	ID          string  `json:"id" jsonschema:"ID of the custom scope"`
	Name        *string `json:"name,omitempty" jsonschema:"Short name shown to users on the consent screen"`
	Description *string `json:"description,omitempty" jsonschema:"What the scope gives the client access to, shown to users on the consent screen"`
}

func (h *handler) searchCustomScopesTool(ctx context.Context, _ mcp.Call, input searchCustomScopesInput) (any, error) {
	return h.searchCustomScopes(ctx, input.Query, input.Options())
}

func (h *handler) createCustomScopeTool(ctx context.Context, _ mcp.Call, input createCustomScopeInput) (any, error) {
	createDto := CustomScopeDto{Key: input.Key, Name: input.Name, Description: input.Description}
	if err := httpserver.Validate(&createDto); err != nil {
		return nil, err
	}

	scope, err := h.service.CreateCustomScope(ctx, createDto)
	if err != nil {
		return nil, err
	}
	return customScopeToDto(scope), nil
}

func (h *handler) updateCustomScopeTool(ctx context.Context, _ mcp.Call, input updateCustomScopeInput) (any, error) {
	// The service replaces every field, so start from the locked scope and apply only the given fields
	scope, err := h.service.UpdateCustomScope(ctx, input.ID, func(current any) (CustomScopeDto, error) {
		var updateDto CustomScopeDto
		if err := dto.MapStruct(current, &updateDto); err != nil {
			return updateDto, err
		}
		currentDto := updateDto
		mcp.SetIfPresent(&updateDto.Name, input.Name)
		mcp.SetIfPresent(&updateDto.Description, input.Description)
		return updateDto, dto.ValidateUpdate(&currentDto, &updateDto)
	})
	if err != nil {
		return nil, err
	}
	return customScopeToDto(scope), nil
}

func (h *handler) deleteCustomScopeTool(ctx context.Context, _ mcp.Call, input customScopeIDInput) (any, error) {
	if err := h.service.DeleteCustomScope(ctx, input.ID); err != nil {
		return nil, err
	}
	return mcp.Deleted, nil
}
