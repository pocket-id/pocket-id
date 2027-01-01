package api

import (
	"context"
	"fmt"
	"slices"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
)

const builtInAPIAccessNote = "Access to the built-in Pocket ID API grants admin scopes, so changing it needs admin-access:write."

// RegisterTools registers the MCP tools for managing APIs, their permissions and which clients may access them
func (m *Module) RegisterTools(t *mcp.Tools) {
	mcp.AddTool(t, mcp.Tool{
		Name:        "search_apis",
		Description: "Search APIs, the resource servers clients request access tokens for, by name or resource. Without a query, lists all APIs, the built-in Pocket ID API first. Returns the permission keys of each API, get_api returns the permissions in full.",
		Effect:      mcp.ReadOnly,
	}, authz.APIsRead, m.handler.searchAPIsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "get_api",
		Description: "Get an API by ID, including its permissions, whose keys are the scopes clients request for it. builtIn marks the Pocket ID API itself, whose permissions are Pocket ID's admin scopes and can't be changed.",
		Effect:      mcp.ReadOnly,
	}, authz.APIsRead, m.handler.getAPITool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "create_api",
		Description: "Create an API, a resource server clients can request access tokens for. Add its permissions with add_api_permissions and grant clients access with update_api_client_access.",
		Effect:      mcp.Write,
	}, authz.APIsWrite, m.handler.createAPITool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "update_api",
		Description: "Update an API. Only the given fields change. Changing the resource ends every grant issued for the old one, so clients must request tokens for the new resource and users sign in to them again. A client set as clientId may exchange the access tokens it receives for the API for tokens of the other APIs it has user-delegated access to, without asking the user. The built-in Pocket ID API keeps its name, resource, signing algorithm and client, and changing its metadata document client access needs admin-access:write, since its permissions are admin scopes.",
		Effect:      mcp.Write,
	}, authz.APIsWrite, m.handler.updateAPITool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "delete_api",
		Description: "Delete an API permanently, together with its permissions, every client's access to it and the grants issued for it, so clients can no longer get or refresh tokens for it. The built-in Pocket ID API can't be deleted.",
		Effect:      mcp.Destructive,
	}, authz.APIsWrite, m.handler.deleteAPITool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "add_api_permissions",
		Description: "Add permissions to an API. A key is the scope clients request, so it may only contain printable ASCII characters other than space, double quote and backslash, and must be neither a built-in identity scope (openid, profile, email, email_verified, groups, client_groups, offline_access) nor the key of a custom scope. A key the API already has gets the given name and description. The permissions of the built-in Pocket ID API can't be changed.",
		Effect:      mcp.Write,
	}, authz.APIsWrite, m.handler.addAPIPermissionsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "remove_api_permissions",
		Description: "Remove permissions from an API by key. Every client loses its grants of the removed permissions, and with the last permission it held on the API also its access to the API.",
		Effect:      mcp.Destructive,
	}, authz.APIsWrite, m.handler.removeAPIPermissionsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "get_client_api_access",
		Description: "Get the APIs a client may request access tokens for, with the permission keys it may request per subject: user-delegated tokens act for a signed-in user, client tokens are client-credentials tokens that act for the client itself. cimdGranted fields show what a metadata document client gets from an API's opt-in, which is managed with update_api.",
		Effect:      mcp.ReadOnly,
	}, authz.APIsRead, m.handler.getClientAPIAccessTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "update_api_client_access",
		Description: "Set what a client may request from one API, creating its access if it has none. Only the given fields change. A permission implies access for its subject, and access without permissions yields tokens without scopes, so to revoke one subject set its access to false and its permission keys to []. Client access is rejected for a public client, and on the built-in Pocket ID API for scopes a client-credentials token can't hold. " + builtInAPIAccessNote,
		Effect:      mcp.Write,
	}, authz.APIsWrite, m.handler.updateAPIClientAccessTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "remove_api_client_access",
		Description: "Revoke all of a client's access to one API. What a metadata document client gets from the API's opt-in stays. " + builtInAPIAccessNote,
		Effect:      mcp.Destructive,
	}, authz.APIsWrite, m.handler.removeAPIClientAccessTool)
}

type searchAPIsInput struct {
	Query string `json:"query,omitempty" jsonschema:"Text to match against the API's name and resource"`
	mcp.ListInput
}

type apiIDInput struct {
	ID string `json:"id" jsonschema:"ID of the API"`
}

type permissionInput struct {
	Key         string  `json:"key" jsonschema:"Scope clients request for the permission, such as read:orders"`
	Name        string  `json:"name" jsonschema:"Name shown to admins and on the consent screen"`
	Description *string `json:"description,omitempty" jsonschema:"Description shown on the consent screen"`
}

type createAPIInput struct {
	Name     string `json:"name" jsonschema:"Name of the API"`
	Resource string `json:"resource" jsonschema:"Absolute URI that identifies the API, such as https://api.example.com, which clients send as the resource parameter and access tokens carry as audience"`
}

type updateAPIInput struct {
	ID                    string    `json:"id" jsonschema:"ID of the API"`
	Name                  *string   `json:"name,omitempty" jsonschema:"Name of the API"`
	Resource              *string   `json:"resource,omitempty" jsonschema:"Absolute URI that identifies the API, which clients send as the resource parameter and access tokens carry as audience"`
	AccessTokenSigningAlg *string   `json:"accessTokenSigningAlg,omitempty" jsonschema:"Algorithm that signs the access tokens issued for the API: RS256, PS256, ES256, ES384, ML-DSA-65 or ML-DSA-87, or an empty string for the default key's algorithm"`
	ClientID              *string   `json:"clientId,omitempty" jsonschema:"ID of the confidential client the API itself signs in with, which allows it to exchange tokens, or an empty string for none"`
	AllowCIMDClients      *bool     `json:"allowCimdClients,omitempty" jsonschema:"Whether every client registered through a Client ID Metadata Document may request user-delegated tokens for the API without access of its own"`
	CIMDPermissionKeys    *[]string `json:"cimdPermissionKeys,omitempty" jsonschema:"Keys of the permissions metadata document clients may request, replacing the current ones, which are kept while their access is off"`
}

type addAPIPermissionsInput struct {
	ID          string            `json:"id" jsonschema:"ID of the API"`
	Permissions []permissionInput `json:"permissions" jsonschema:"Permissions to add"`
}

type removeAPIPermissionsInput struct {
	ID   string   `json:"id" jsonschema:"ID of the API"`
	Keys []string `json:"keys" jsonschema:"Keys of the permissions to remove"`
}

type clientAPIAccessInput struct {
	ClientID string `json:"clientId" jsonschema:"ID of the client"`
}

type apiClientInput struct {
	APIID    string `json:"apiId" jsonschema:"ID of the API"`
	ClientID string `json:"clientId" jsonschema:"ID of the client"`
}

type updateAPIClientAccessInput struct {
	apiClientInput
	UserDelegatedAccess         *bool     `json:"userDelegatedAccess,omitempty" jsonschema:"Whether the client may get tokens for the API that act for a signed-in user"`
	UserDelegatedPermissionKeys *[]string `json:"userDelegatedPermissionKeys,omitempty" jsonschema:"Keys of the permissions the client may request for a signed-in user, replacing the current ones"`
	ClientAccess                *bool     `json:"clientAccess,omitempty" jsonschema:"Whether the client may get client-credentials tokens for the API that act for the client itself, which a public client can't"`
	ClientPermissionKeys        *[]string `json:"clientPermissionKeys,omitempty" jsonschema:"Keys of the permissions the client may request for itself, replacing the current ones"`
}

// apiRef identifies an API, where builtIn marks the API of Pocket ID itself
type apiRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Resource string `json:"resource"`
	BuiltIn  bool   `json:"builtIn"`
}

// apiSummary is an API in a list with only its permission keys, since the built-in API carries one permission per Pocket ID scope
type apiSummary struct {
	apiRef
	AllowCIMDClients bool     `json:"allowCimdClients"`
	PermissionKeys   []string `json:"permissionKeys"`
}

type apiResult struct {
	apiResponseDto
	BuiltIn bool `json:"builtIn"`
}

// grantResult is what a client may request from one API, by permission key
type grantResult struct {
	UserDelegatedAccess         bool     `json:"userDelegatedAccess"`
	UserDelegatedPermissionKeys []string `json:"userDelegatedPermissionKeys"`
	ClientAccess                bool     `json:"clientAccess"`
	ClientPermissionKeys        []string `json:"clientPermissionKeys"`
}

type clientAPIAccessResult struct {
	API apiRef `json:"api"`
	grantResult
	CIMDGrantedAccess         bool     `json:"cimdGrantedAccess"`
	CIMDGrantedPermissionKeys []string `json:"cimdGrantedPermissionKeys"`
}

type clientAPIAccessListResult struct {
	APIs []clientAPIAccessResult `json:"apis"`
}

func (h *handler) searchAPIsTool(ctx context.Context, _ mcp.Call, input searchAPIsInput) (any, error) {
	apis, pagination, err := h.service.List(ctx, input.Query, input.Options())
	if err != nil {
		return nil, err
	}

	summaries := make([]apiSummary, len(apis))
	for i, api := range apis {
		summaries[i] = apiSummary{apiRef: toAPIRef(api), AllowCIMDClients: api.AllowCIMDClients, PermissionKeys: make([]string, len(api.Permissions))}
		for j, permission := range api.Permissions {
			summaries[i].PermissionKeys[j] = permission.Key
		}
	}
	return dto.Paginated[apiSummary]{Data: summaries, Pagination: pagination}, nil
}

func (h *handler) getAPITool(ctx context.Context, _ mcp.Call, input apiIDInput) (any, error) {
	api, err := h.service.Get(ctx, nil, input.ID)
	if err != nil {
		return nil, err
	}
	return toAPIResult(api)
}

func (h *handler) createAPITool(ctx context.Context, _ mcp.Call, input createAPIInput) (any, error) {
	createDto := apiCreateDto(input)
	if err := httpserver.Validate(&createDto); err != nil {
		return nil, err
	}

	api, err := h.service.Create(ctx, createDto)
	if err != nil {
		return nil, err
	}
	return toAPIResult(api)
}

func (h *handler) updateAPITool(ctx context.Context, call mcp.Call, input updateAPIInput) (any, error) {
	changesCIMDAccess := input.AllowCIMDClients != nil || input.CIMDPermissionKeys != nil
	if changesCIMDAccess {
		if err := h.requireAdminAccessForBuiltInAPI(ctx, call.Principal, input.ID); err != nil {
			return nil, err
		}
	}

	// Update the name, resource, algorithm and client only when asked, because the built-in API refuses that but allows changing its metadata document client access
	var api API
	var err error
	changesAPI := input.Name != nil || input.Resource != nil || input.AccessTokenSigningAlg != nil || input.ClientID != nil
	if changesAPI {
		api, err = h.service.Update(ctx, input.ID, func(current any) (apiUpdateDto, error) {
			var updateDto apiUpdateDto
			if err := dto.MapStruct(current, &updateDto); err != nil {
				return updateDto, err
			}
			mcp.SetIfPresent(&updateDto.Name, input.Name)
			mcp.SetIfPresent(&updateDto.Resource, input.Resource)
			mcp.SetIfPresent(&updateDto.AccessTokenSigningAlg, input.AccessTokenSigningAlg)
			if input.ClientID != nil {
				updateDto.ClientID = input.ClientID
				if *input.ClientID == "" {
					updateDto.ClientID = nil
				}
			}
			return updateDto, httpserver.Validate(&updateDto)
		})
		if err != nil {
			return nil, err
		}
	}

	// The service replaces the flag and the selection together, so start from the locked API and apply only the given fields
	if changesCIMDAccess {
		api, err = h.service.ChangeCIMDAccess(ctx, input.ID, func(current API) (apiCimdAccessUpdateDto, error) {
			update := apiCimdAccessUpdateDto{Enabled: current.AllowCIMDClients}
			for _, permission := range current.Permissions {
				if permission.AllowedForCIMDClients {
					update.PermissionIDs = append(update.PermissionIDs, permission.ID)
				}
			}
			mcp.SetIfPresent(&update.Enabled, input.AllowCIMDClients)
			if input.CIMDPermissionKeys != nil {
				ids, err := permissionIDs(current.Permissions, "cimdPermissionKeys", *input.CIMDPermissionKeys)
				if err != nil {
					return update, err
				}
				update.PermissionIDs = ids
			}
			return update, nil
		})
		if err != nil {
			return nil, err
		}
	}

	if !changesAPI && !changesCIMDAccess {
		api, err = h.service.Get(ctx, nil, input.ID)
		if err != nil {
			return nil, err
		}
	}
	return toAPIResult(api)
}

func (h *handler) deleteAPITool(ctx context.Context, _ mcp.Call, input apiIDInput) (any, error) {
	if err := h.service.Delete(ctx, input.ID); err != nil {
		return nil, err
	}
	return mcp.Deleted, nil
}

func (h *handler) addAPIPermissionsTool(ctx context.Context, _ mcp.Call, input addAPIPermissionsInput) (any, error) {
	added, err := toPermissionInputs(input.Permissions)
	if err != nil {
		return nil, err
	}

	// Existing permissions keep their icon, which the tools don't offer, and their description unless a new one is given
	api, err := h.service.ChangePermissions(ctx, input.ID, func(current []apiPermissionInputDto) ([]apiPermissionInputDto, error) {
		for _, permission := range added {
			i := slices.IndexFunc(current, func(p apiPermissionInputDto) bool { return p.Key == permission.Key })
			if i < 0 {
				current = append(current, permission)
				continue
			}
			current[i].Name = permission.Name
			if permission.Description != nil {
				current[i].Description = permission.Description
			}
		}
		// Each call only adds to the permissions, so their total has to stay within the limit as well
		return current, httpserver.Validate(&apiPermissionsUpdateDto{Permissions: current})
	})
	if err != nil {
		return nil, err
	}
	return toAPIResult(api)
}

func (h *handler) removeAPIPermissionsTool(ctx context.Context, _ mcp.Call, input removeAPIPermissionsInput) (any, error) {
	api, err := h.service.ChangePermissions(ctx, input.ID, func(current []apiPermissionInputDto) ([]apiPermissionInputDto, error) {
		if err := checkKeyCount("keys", input.Keys, len(current)); err != nil {
			return nil, err
		}
		for _, key := range input.Keys {
			if !slices.ContainsFunc(current, func(p apiPermissionInputDto) bool { return p.Key == key }) {
				return nil, unknownPermissionKey("keys", key)
			}
		}
		return slices.DeleteFunc(current, func(p apiPermissionInputDto) bool {
			return slices.Contains(input.Keys, p.Key)
		}), nil
	})
	if err != nil {
		return nil, err
	}
	return toAPIResult(api)
}

func (h *handler) getClientAPIAccessTool(ctx context.Context, _ mcp.Call, input clientAPIAccessInput) (any, error) {
	grants, err := h.service.ListClientAPIs(ctx, input.ClientID)
	if err != nil {
		return nil, err
	}

	results := make([]clientAPIAccessResult, len(grants))
	for i, grant := range grants {
		results[i] = clientAPIAccessResult{
			API:                       toAPIRef(grant.API),
			grantResult:               toGrantResult(grant.API.Permissions, grant.APIClientGrant),
			CIMDGrantedAccess:         grant.CIMDGrantedAccess,
			CIMDGrantedPermissionKeys: permissionKeys(grant.API.Permissions, grant.CIMDGrantedPermissionIDs),
		}
	}
	return clientAPIAccessListResult{APIs: results}, nil
}

func (h *handler) updateAPIClientAccessTool(ctx context.Context, call mcp.Call, input updateAPIClientAccessInput) (any, error) {
	if err := h.requireAdminAccessForBuiltInAPI(ctx, call.Principal, input.APIID); err != nil {
		return nil, err
	}

	// The service replaces the client's access, so start from its current access on the locked API and apply only the given fields
	var permissions []Permission
	applied, err := h.service.ChangeAPIClientAccess(ctx, input.APIID, input.ClientID, func(api API, grant APIClientGrant) (APIClientGrant, error) {
		permissions = api.Permissions
		mcp.SetIfPresent(&grant.UserDelegatedAccess, input.UserDelegatedAccess)
		mcp.SetIfPresent(&grant.ClientAccess, input.ClientAccess)

		var err error
		if input.UserDelegatedPermissionKeys != nil {
			grant.UserDelegatedPermissionIDs, err = permissionIDs(api.Permissions, "userDelegatedPermissionKeys", *input.UserDelegatedPermissionKeys)
			if err != nil {
				return grant, err
			}
		}
		if input.ClientPermissionKeys != nil {
			grant.ClientPermissionIDs, err = permissionIDs(api.Permissions, "clientPermissionKeys", *input.ClientPermissionKeys)
			if err != nil {
				return grant, err
			}
		}
		return grant, nil
	})
	if err != nil {
		return nil, err
	}
	return toGrantResult(permissions, applied), nil
}

func (h *handler) removeAPIClientAccessTool(ctx context.Context, call mcp.Call, input apiClientInput) (any, error) {
	if err := h.requireAdminAccessForBuiltInAPI(ctx, call.Principal, input.APIID); err != nil {
		return nil, err
	}
	if err := h.service.RemoveAPIClientAccess(ctx, input.APIID, input.ClientID); err != nil {
		return nil, err
	}
	return mcp.Deleted, nil
}

// toPermissionInputs validates permissions given to a tool the way the REST API validates its body
func toPermissionInputs(inputs []permissionInput) ([]apiPermissionInputDto, error) {
	update := apiPermissionsUpdateDto{Permissions: make([]apiPermissionInputDto, len(inputs))}
	for i, input := range inputs {
		update.Permissions[i] = apiPermissionInputDto{Key: input.Key, Name: input.Name, Description: input.Description}
	}
	return update.Permissions, httpserver.Validate(&update)
}

// permissionIDs translates permission keys into IDs, rejecting keys the API doesn't have
func permissionIDs(permissions []Permission, field string, keys []string) ([]string, error) {
	if err := checkKeyCount(field, keys, len(permissions)); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(keys))
	for _, key := range keys {
		i := slices.IndexFunc(permissions, func(p Permission) bool { return p.Key == key })
		if i < 0 {
			return nil, unknownPermissionKey(field, key)
		}
		ids = append(ids, permissions[i].ID)
	}
	return ids, nil
}

// permissionKeys translates permission IDs into keys in the order of the API's permissions
func permissionKeys(permissions []Permission, ids []string) []string {
	keys := []string{}
	for _, permission := range permissions {
		if slices.Contains(ids, permission.ID) {
			keys = append(keys, permission.Key)
		}
	}
	return keys
}

// checkKeyCount rejects a list that must contain unknown or repeated keys, since comparing a huge one would hold the transaction open
func checkKeyCount(field string, keys []string, permissionCount int) error {
	if len(keys) > permissionCount {
		return apperror.InvalidField(field, "max", "contains more keys than the API has permissions")
	}
	return nil
}

func unknownPermissionKey(field, key string) error {
	return apperror.InvalidField(field, "unknown", fmt.Sprintf("contains %q, which is not a permission of the API", key))
}

func toAPIRef(api API) apiRef {
	return apiRef{ID: api.ID, Name: api.Name, Resource: api.Audience, BuiltIn: api.ID == BuiltInAPIID}
}

func toAPIResult(api API) (apiResult, error) {
	result := apiResult{BuiltIn: api.ID == BuiltInAPIID}
	err := dto.MapStruct(api, &result.apiResponseDto)
	return result, err
}

func toGrantResult(permissions []Permission, grant APIClientGrant) grantResult {
	return grantResult{
		UserDelegatedAccess:         grant.UserDelegatedAccess,
		UserDelegatedPermissionKeys: permissionKeys(permissions, grant.UserDelegatedPermissionIDs),
		ClientAccess:                grant.ClientAccess,
		ClientPermissionKeys:        permissionKeys(permissions, grant.ClientPermissionIDs),
	}
}
