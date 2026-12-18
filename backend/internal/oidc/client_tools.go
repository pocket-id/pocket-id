package oidc

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/model"
)

// RegisterTools registers the MCP tools for managing clients
func (m *Module) RegisterTools(t *mcp.Tools) {
	mcp.AddTool(t, mcp.Tool{
		Name:        "search_clients",
		Description: "Search clients, the apps that sign in with Pocket ID, by name, sorted by name. Without a query or filters, lists all clients. Returns a summary of each client, get_client returns its full configuration.",
		Effect:      mcp.ReadOnly,
	}, authz.ClientsRead, m.clientHandler.searchClientsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "get_client",
		Description: "Get a client by ID, including its callback URLs, the groups allowed to sign in to it, and the issuer and discovery URL the app needs to be configured.",
		Effect:      mcp.ReadOnly,
	}, authz.ClientsRead, m.clientHandler.getClientTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "create_client",
		Description: "Create a client for an app that should sign in with Pocket ID. The result contains what the app needs: the client ID (id), the issuer and, for a confidential client, the client secret, which can't be retrieved again, so pass them on to the user right away. Use search_docs to find the callback URLs an app needs.",
		Effect:      mcp.Write,
	}, authz.ClientsWrite, m.clientHandler.createClientTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "update_client",
		Description: "Update a client. Only the given fields change. For a client registered through a metadata document (clientType cimd), the document owns the name, callback URLs, logout and back-channel logout URLs, isPublic and pkceEnabled, so changes to them are ignored. Setting isPublic to false creates no client secret. To allow or remove single groups, use add_client_groups and remove_client_groups instead of allowedUserGroupIds. Clients that may use Pocket ID's own API need admin-access:write. If a logo can't be downloaded, the tool fails, but the other given fields are already saved.",
		Effect:      mcp.Write,
	}, authz.ClientsWrite, m.clientHandler.updateClientTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "delete_client",
		Description: "Delete a client permanently. The app can no longer sign users in until it is set up again with a new client ID and secret.",
		Effect:      mcp.Destructive,
	}, authz.ClientsWrite, m.clientHandler.deleteClientTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "add_client_groups",
		Description: "Allow the members of user groups to sign in to a client. If the client isn't group restricted yet, this turns the restriction on, so only members of its allowed groups can sign in and everyone else is signed out of the app. Clients that may use Pocket ID's own API need admin-access:write.",
		Effect:      mcp.Write,
	}, authz.ClientsWrite, m.clientHandler.addClientGroupsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "remove_client_groups",
		Description: "Remove user groups from the groups allowed to sign in to a client. Members who are in no other allowed group are signed out of the app, and if the client provisions users through SCIM, their accounts there are deleted. The last group can't be removed, use update_client with an empty allowedUserGroupIds to let every user sign in instead. Clients that may use Pocket ID's own API need admin-access:write.",
		Effect:      mcp.Write,
	}, authz.ClientsWrite, m.clientHandler.removeClientGroupsTool)
}

type searchClientsInput struct {
	Query             string           `json:"query,omitempty" jsonschema:"Text to match against the client name"`
	Disabled          *bool            `json:"disabled,omitempty" jsonschema:"Only clients that are disabled, or only those that aren't"`
	IsGroupRestricted *bool            `json:"isGroupRestricted,omitempty" jsonschema:"Only clients restricted to allowed groups, or only those every user may sign in to"`
	ClientType        model.ClientType `json:"clientType,omitempty" jsonschema:"Only clients of this type: standard for clients set up by an admin, cimd for clients registered through a client ID metadata document"`
	mcp.ListInput
}

type clientIDInput struct {
	ID string `json:"id" jsonschema:"ID of the client"`
}

type createClientInput struct {
	ID                                  string   `json:"id,omitempty" jsonschema:"Client ID the app uses, if it needs a specific one. Generated when left empty and can't be changed later"`
	Name                                string   `json:"name" jsonschema:"Name of the app"`
	Notes                               string   `json:"notes,omitempty" jsonschema:"Notes for admins about the app, such as how its sign-in is set up, which users never see"`
	CallbackURLs                        []string `json:"callbackURLs,omitempty" jsonschema:"URLs the app may redirect to after sign-in, where * matches any characters"`
	LogoutCallbackURLs                  []string `json:"logoutCallbackURLs,omitempty" jsonschema:"URLs the app may redirect to after sign-out"`
	BackchannelLogoutURL                string   `json:"backchannelLogoutURL,omitempty" jsonschema:"URL Pocket ID calls to sign a user out of the app when their session ends. Plain http is only allowed for confidential clients"`
	IsPublic                            bool     `json:"isPublic,omitempty" jsonschema:"Whether the app can't keep a secret, such as a single-page or mobile app. Public clients have no secret and must use PKCE"`
	PkceEnabled                         bool     `json:"pkceEnabled,omitempty" jsonschema:"Whether the app must use PKCE"`
	RequiresReauthentication            bool     `json:"requiresReauthentication,omitempty" jsonschema:"Whether users must confirm with their passkey on every sign-in, even with a session"`
	RequiresPushedAuthorizationRequests bool     `json:"requiresPushedAuthorizationRequests,omitempty" jsonschema:"Whether the app must start sign-ins with a pushed authorization request (PAR)"`
	SkipConsent                         bool     `json:"skipConsent,omitempty" jsonschema:"Whether users sign in without being asked to approve the app"`
	DeviceCodeEnabled                   *bool    `json:"deviceCodeEnabled,omitempty" jsonschema:"Whether the app may sign users in with the device code flow, for devices without a browser such as TVs. On by default"`
	TokenSigningAlg                     string   `json:"tokenSigningAlg,omitempty" jsonschema:"Algorithm that signs the app's ID tokens, logout tokens and the access tokens it receives for itself: RS256, PS256, ES256, ES384, ML-DSA-65 or ML-DSA-87. Left empty, the default key's algorithm applies"`
	LaunchURL                           *string  `json:"launchURL,omitempty" jsonschema:"URL that opens the app from the user's app list"`
	LogoURL                             *string  `json:"logoUrl,omitempty" jsonschema:"http or https URL of a logo image, which Pocket ID downloads"`
	DarkLogoURL                         *string  `json:"darkLogoUrl,omitempty" jsonschema:"http or https URL of a logo image for the dark theme, which Pocket ID downloads"`
	ClaimMappingPolicyID                string   `json:"claimMappingPolicyId,omitempty" jsonschema:"ID of the claim mapping policy that decides which claims the app receives. Left empty, the default policy applies"`
	AllowedUserGroupIDs                 []string `json:"allowedUserGroupIds,omitempty" jsonschema:"IDs of the only groups whose members may sign in. Left empty, every user may sign in"`
}

type updateClientInput struct {
	ID                                  string    `json:"id" jsonschema:"ID of the client"`
	Name                                *string   `json:"name,omitempty"`
	Notes                               *string   `json:"notes,omitempty" jsonschema:"Notes for admins about the app, such as how its sign-in is set up, which users never see"`
	CallbackURLs                        *[]string `json:"callbackURLs,omitempty" jsonschema:"URLs the app may redirect to after sign-in, replacing the current ones"`
	LogoutCallbackURLs                  *[]string `json:"logoutCallbackURLs,omitempty" jsonschema:"URLs the app may redirect to after sign-out, replacing the current ones"`
	BackchannelLogoutURL                *string   `json:"backchannelLogoutURL,omitempty" jsonschema:"URL Pocket ID calls to sign a user out of the app when their session ends, or an empty string to remove it. Plain http is only allowed for confidential clients"`
	IsPublic                            *bool     `json:"isPublic,omitempty"`
	PkceEnabled                         *bool     `json:"pkceEnabled,omitempty" jsonschema:"Whether the app must use PKCE, which is always on for public clients"`
	RequiresReauthentication            *bool     `json:"requiresReauthentication,omitempty" jsonschema:"Whether users must confirm with their passkey on every sign-in, even with a session"`
	RequiresPushedAuthorizationRequests *bool     `json:"requiresPushedAuthorizationRequests,omitempty" jsonschema:"Whether the app must start sign-ins with a pushed authorization request (PAR)"`
	SkipConsent                         *bool     `json:"skipConsent,omitempty" jsonschema:"Whether users sign in without being asked to approve the app"`
	DeviceCodeEnabled                   *bool     `json:"deviceCodeEnabled,omitempty" jsonschema:"Whether the app may sign users in with the device code flow, for devices without a browser such as TVs"`
	TokenSigningAlg                     *string   `json:"tokenSigningAlg,omitempty" jsonschema:"Algorithm that signs the app's ID tokens, logout tokens and the access tokens it receives for itself: RS256, PS256, ES256, ES384, ML-DSA-65 or ML-DSA-87, or an empty string for the default key's algorithm"`
	Disabled                            *bool     `json:"disabled,omitempty" jsonschema:"Whether the client is disabled. Disabling signs its users out of the app, hides it from their app lists and pauses its SCIM provisioning"`
	LaunchURL                           *string   `json:"launchURL,omitempty" jsonschema:"URL that opens the app from the user's app list, or an empty string to remove it"`
	LogoURL                             *string   `json:"logoUrl,omitempty" jsonschema:"http or https URL of a logo image, which Pocket ID downloads, or an empty string to remove the logo"`
	DarkLogoURL                         *string   `json:"darkLogoUrl,omitempty" jsonschema:"http or https URL of a logo image for the dark theme, which Pocket ID downloads, or an empty string to remove it"`
	ClaimMappingPolicyID                *string   `json:"claimMappingPolicyId,omitempty" jsonschema:"ID of the claim mapping policy that decides which claims the app receives, or an empty string for the default policy"`
	AllowedUserGroupIDs                 *[]string `json:"allowedUserGroupIds,omitempty" jsonschema:"IDs of the only groups whose members may sign in, replacing the current ones. An empty list lets every user sign in"`
}

type clientGroupsInput struct {
	ID       string   `json:"id" jsonschema:"ID of the client"`
	GroupIDs []string `json:"groupIds" jsonschema:"IDs of the user groups"`
}

// clientSummary is a client in a list, without the configuration that get_client returns
type clientSummary struct {
	ID                string           `json:"id"`
	Name              string           `json:"name"`
	LaunchURL         *string          `json:"launchURL"`
	IsPublic          bool             `json:"isPublic"`
	IsGroupRestricted bool             `json:"isGroupRestricted"`
	Disabled          bool             `json:"disabled"`
	ClientType        model.ClientType `json:"clientType"`
}

// clientResult refers to the allowed groups without their claims and member counts, which aren't loaded with the client
type clientResult struct {
	dto.ClientDto
	AllowedUserGroups []dto.UserGroupRefDto `json:"allowedUserGroups"`
	Issuer            string                `json:"issuer"`
	DiscoveryURL      string                `json:"discoveryUrl"`
}

type createdClientResult struct {
	clientResult
	ClientSecret string `json:"clientSecret,omitempty"`
	LogoError    string `json:"logoError,omitempty"`
}

func (h *clientHandler) searchClientsTool(ctx context.Context, _ mcp.Call, input searchClientsInput) (any, error) {
	options := input.Options()
	options.Sort.Column = "name"
	options.Sort.Direction = "asc"
	options.Filters = make(map[string][]any)
	if input.Disabled != nil {
		options.Filters["disabled"] = []any{*input.Disabled}
	}
	if input.IsGroupRestricted != nil {
		options.Filters["isGroupRestricted"] = []any{*input.IsGroupRestricted}
	}
	if input.ClientType != "" {
		if input.ClientType != model.ClientTypeStandard && input.ClientType != model.ClientTypeCIMD {
			return nil, apperror.ValidationMessage("clientType must be standard or cimd")
		}
		options.Filters["clientType"] = []any{input.ClientType}
	}

	clients, pagination, err := h.service.ListClients(ctx, input.Query, options)
	if err != nil {
		return nil, err
	}

	var summaries []clientSummary
	if err := dto.MapStructList(clients, &summaries); err != nil {
		return nil, err
	}
	return dto.Paginated[clientSummary]{Data: summaries, Pagination: pagination}, nil
}

func (h *clientHandler) getClientTool(ctx context.Context, _ mcp.Call, input clientIDInput) (any, error) {
	client, err := h.service.GetClient(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	return toClientResult(client)
}

func (h *clientHandler) createClientTool(ctx context.Context, call mcp.Call, input createClientInput) (any, error) {
	createDto := dto.ClientCreateDto{
		ID: input.ID,
		ClientUpdateDto: dto.ClientUpdateDto{
			Name:                                input.Name,
			Notes:                               input.Notes,
			CallbackURLs:                        input.CallbackURLs,
			LogoutCallbackURLs:                  input.LogoutCallbackURLs,
			BackchannelLogoutURL:                input.BackchannelLogoutURL,
			IsPublic:                            input.IsPublic,
			PkceEnabled:                         input.PkceEnabled,
			RequiresReauthentication:            input.RequiresReauthentication,
			RequiresPushedAuthorizationRequests: input.RequiresPushedAuthorizationRequests,
			SkipConsent:                         input.SkipConsent,
			DeviceCodeEnabled:                   input.DeviceCodeEnabled,
			TokenSigningAlg:                     input.TokenSigningAlg,
			LaunchURL:                           input.LaunchURL,
			ClaimMappingPolicyId:                input.ClaimMappingPolicyID,
			IsGroupRestricted:                   len(input.AllowedUserGroupIDs) > 0,
		},
	}
	if err := httpserver.Validate(&createDto); err != nil {
		return nil, err
	}

	// Check the groups before creating the client, because an error after that would lose the secret and leave a client nobody can sign in to
	if _, err := findUserGroups(ctx, h.service.db, input.AllowedUserGroupIDs); err != nil {
		return nil, err
	}

	// The secret is created regardless of the auto-create setting, because the assistant can't open the client page to create one
	client, createdSecret, err := h.service.CreateClient(ctx, createDto, auditlogs.OriginFromMCP(call), true)
	if err != nil {
		return nil, err
	}

	if createDto.IsGroupRestricted {
		_, err = h.service.UpdateAllowedUserGroups(ctx, client.ID, dto.ClientUpdateAllowedUserGroupsDto{UserGroupIDs: input.AllowedUserGroupIDs}, auditlogs.OriginFromMCP(call))
		if err != nil {
			return nil, err
		}
	}

	// The service would drop the secret when a download fails, so download the logos once the client exists and report a failure next to the secret
	var logoErrors []error
	if input.LogoURL != nil {
		logoErrors = append(logoErrors, h.service.downloadAndSaveLogoFromURL(ctx, client.ID, *input.LogoURL, true))
	}
	if input.DarkLogoURL != nil {
		logoErrors = append(logoErrors, h.service.downloadAndSaveLogoFromURL(ctx, client.ID, *input.DarkLogoURL, false))
	}

	// Reload the client so the result shows its groups and logos
	client, err = h.service.GetClient(ctx, client.ID)
	if err != nil {
		return nil, err
	}
	result := createdClientResult{ClientSecret: createdSecret}
	result.clientResult, err = toClientResult(client)
	if err != nil {
		return nil, err
	}

	// The logo errors reach the model, so they are reduced like every other tool error and only logged in full
	var logoMessages []string
	for _, err := range logoErrors {
		if err == nil {
			continue
		}
		classified := httpserver.ClassifyError(err)
		if classified.Code == apperror.CodeInternal {
			slog.ErrorContext(ctx, "Failed to set the logo of a client created by an MCP tool", slog.String("client_id", client.ID), slog.Any("error", err))
		}
		logoMessages = append(logoMessages, classified.Message)
	}
	if len(logoMessages) > 0 {
		result.LogoError = "The client was created, but its logo could not be set: " + strings.Join(logoMessages, "; ")
	}
	return result, nil
}

func (h *clientHandler) updateClientTool(ctx context.Context, call mcp.Call, input updateClientInput) (any, error) {
	if err := h.apiAccess.RequireAdminAccessForClients(ctx, nil, call.Principal, input.ID); err != nil {
		return nil, err
	}

	// Assign the groups before the update, so turning on the restriction never logs their members out of the client
	if input.AllowedUserGroupIDs != nil && len(*input.AllowedUserGroupIDs) > 0 {
		_, err := h.service.ChangeAllowedUserGroups(ctx, input.ID, func([]string) ([]string, error) {
			return *input.AllowedUserGroupIDs, nil
		}, auditlogs.OriginFromMCP(call))
		if err != nil {
			return nil, err
		}
	}

	// The service replaces every field, so start from the locked client and apply only the given fields
	_, err := h.service.UpdateClient(ctx, input.ID, func(current any) (dto.ClientUpdateDto, error) {
		var updateDto dto.ClientUpdateDto
		if err := dto.MapStruct(current, &updateDto); err != nil {
			return updateDto, err
		}
		// The mapping turns a credential's missing key list into an empty one, which the service refuses
		for i := range updateDto.Credentials.FederatedIdentities {
			if len(updateDto.Credentials.FederatedIdentities[i].PublicKeys) == 0 {
				updateDto.Credentials.FederatedIdentities[i].PublicKeys = nil
			}
		}
		currentDto := updateDto
		mcp.SetIfPresent(&updateDto.Name, input.Name)
		mcp.SetIfPresent(&updateDto.Notes, input.Notes)
		mcp.SetIfPresent(&updateDto.CallbackURLs, input.CallbackURLs)
		mcp.SetIfPresent(&updateDto.LogoutCallbackURLs, input.LogoutCallbackURLs)
		mcp.SetIfPresent(&updateDto.BackchannelLogoutURL, input.BackchannelLogoutURL)
		mcp.SetIfPresent(&updateDto.IsPublic, input.IsPublic)
		mcp.SetIfPresent(&updateDto.PkceEnabled, input.PkceEnabled)
		mcp.SetIfPresent(&updateDto.RequiresReauthentication, input.RequiresReauthentication)
		mcp.SetIfPresent(&updateDto.RequiresPushedAuthorizationRequests, input.RequiresPushedAuthorizationRequests)
		mcp.SetIfPresent(&updateDto.SkipConsent, input.SkipConsent)
		mcp.SetIfPresent(&updateDto.Disabled, input.Disabled)
		mcp.SetIfPresent(&updateDto.ClaimMappingPolicyId, input.ClaimMappingPolicyID)
		mcp.SetIfPresent(&updateDto.TokenSigningAlg, input.TokenSigningAlg)
		if input.DeviceCodeEnabled != nil {
			updateDto.DeviceCodeEnabled = input.DeviceCodeEnabled
		}
		// An empty launch URL removes it, which the service stores as no URL
		if input.LaunchURL != nil && *input.LaunchURL == "" {
			updateDto.LaunchURL = nil
		} else if input.LaunchURL != nil {
			updateDto.LaunchURL = input.LaunchURL
		}
		if input.AllowedUserGroupIDs != nil {
			updateDto.IsGroupRestricted = len(*input.AllowedUserGroupIDs) > 0
		}
		// An empty logo URL removes the logo below, the service would refuse it as a download URL
		if input.LogoURL != nil && *input.LogoURL != "" {
			updateDto.LogoURL = input.LogoURL
		}
		if input.DarkLogoURL != nil && *input.DarkLogoURL != "" {
			updateDto.DarkLogoURL = input.DarkLogoURL
		}
		return updateDto, dto.ValidateUpdate(&currentDto, &updateDto)
	}, auditlogs.OriginFromMCP(call))
	if err != nil {
		return nil, err
	}

	// Remove the logos given as empty, where a client without a logo already has what was asked for
	if input.LogoURL != nil && *input.LogoURL == "" {
		if err := h.service.DeleteClientLogo(ctx, input.ID); err != nil && !apperror.IsCode(err, apperror.CodeImageNotFound) {
			return nil, err
		}
	}
	if input.DarkLogoURL != nil && *input.DarkLogoURL == "" {
		if err := h.service.DeleteClientDarkLogo(ctx, input.ID); err != nil && !apperror.IsCode(err, apperror.CodeImageNotFound) {
			return nil, err
		}
	}

	// Reload the client so the result shows the logos as they are now
	client, err := h.service.GetClient(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	return toClientResult(client)
}

func (h *clientHandler) addClientGroupsTool(ctx context.Context, call mcp.Call, input clientGroupsInput) (any, error) {
	if err := h.apiAccess.RequireAdminAccessForClients(ctx, nil, call.Principal, input.ID); err != nil {
		return nil, err
	}

	client, err := h.service.ChangeAllowedUserGroups(ctx, input.ID, func(groupIDs []string) ([]string, error) {
		for _, groupID := range input.GroupIDs {
			if !slices.Contains(groupIDs, groupID) {
				groupIDs = append(groupIDs, groupID)
			}
		}
		return groupIDs, nil
	}, auditlogs.OriginFromMCP(call))
	if err != nil {
		return nil, err
	}
	return toClientResult(client)
}

func (h *clientHandler) removeClientGroupsTool(ctx context.Context, call mcp.Call, input clientGroupsInput) (any, error) {
	if err := h.apiAccess.RequireAdminAccessForClients(ctx, nil, call.Principal, input.ID); err != nil {
		return nil, err
	}

	// Removing a group that doesn't exist would change nothing, which hides a wrong ID from the caller
	if _, err := findUserGroups(ctx, h.service.db, input.GroupIDs); err != nil {
		return nil, err
	}

	client, err := h.service.ChangeAllowedUserGroups(ctx, input.ID, func(groupIDs []string) ([]string, error) {
		remaining := slices.DeleteFunc(slices.Clone(groupIDs), func(groupID string) bool {
			return slices.Contains(input.GroupIDs, groupID)
		})
		// A restricted client without groups lets nobody sign in, which is never what removing groups asks for
		if len(groupIDs) > 0 && len(remaining) == 0 {
			return nil, apperror.ValidationMessage("Removing these groups would leave the client without allowed groups, so nobody could sign in. To let every user sign in, call update_client with an empty allowedUserGroupIds")
		}
		return remaining, nil
	}, auditlogs.OriginFromMCP(call))
	if err != nil {
		return nil, err
	}
	return toClientResult(client)
}

func (h *clientHandler) deleteClientTool(ctx context.Context, call mcp.Call, input clientIDInput) (any, error) {
	if err := h.apiAccess.RequireAdminAccessForClients(ctx, nil, call.Principal, input.ID); err != nil {
		return nil, err
	}
	if err := h.service.DeleteClient(ctx, input.ID, auditlogs.OriginFromMCP(call)); err != nil {
		return nil, err
	}
	return mcp.Deleted, nil
}

func toClientResult(client model.Client) (clientResult, error) {
	result := clientResult{
		Issuer:       common.EnvConfig.AppURL,
		DiscoveryURL: common.EnvConfig.AppURL + "/.well-known/openid-configuration",
	}
	err := dto.MapStruct(client, &result)
	return result, err
}
