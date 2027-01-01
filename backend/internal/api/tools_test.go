package api

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func callWith(scopes ...authz.Scope) mcp.Call {
	return mcp.Call{Principal: authz.Principal{Kind: authz.KindAPIKey, Scopes: authz.NewScopeSet(scopes...)}}
}

func TestPermissionToolsChangeOnlyTheGivenPermissions(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := newHandler(New(Dependencies{DB: db}).service)

	description := "Read orders"
	orders, err := h.service.Create(t.Context(), apiCreateDto{Name: "Orders", Resource: "https://orders.example.com"})
	require.NoError(t, err)
	orders, err = h.service.UpdatePermissions(t.Context(), orders.ID, apiPermissionsUpdateDto{Permissions: []apiPermissionInputDto{
		{Key: "read:orders", Name: "Read", Description: &description, Icon: "eye"},
		{Key: "write:orders", Name: "Write"},
	}})
	require.NoError(t, err)
	require.NoError(t, db.Create(&model.Client{ID: "shop", Name: "Shop"}).Error)
	_, err = h.service.SetAPIClientAccess(t.Context(), orders.ID, "shop", APIClientGrant{UserDelegatedPermissionIDs: []string{findPermission(orders, "read:orders").ID}})
	require.NoError(t, err)

	// Renaming an existing permission keeps its description, icon and grants
	_, err = h.addAPIPermissionsTool(t.Context(), mcp.Call{}, addAPIPermissionsInput{ID: orders.ID, Permissions: []permissionInput{
		{Key: "read:orders", Name: "Read orders"},
		{Key: "delete:orders", Name: "Delete"},
	}})
	require.NoError(t, err)
	orders, err = h.service.Get(t.Context(), nil, orders.ID)
	require.NoError(t, err)
	require.Len(t, orders.Permissions, 3)
	read := findPermission(orders, "read:orders")
	require.Equal(t, "Read orders", read.Name)
	require.Equal(t, &description, read.Description)
	require.Equal(t, "eye", read.Icon)
	require.Equal(t, []string{"read:orders"}, clientGrantKeys(t, h, "shop", orders.ID))

	// A key the API doesn't have is rejected instead of ignored, and nothing is removed
	_, err = h.removeAPIPermissionsTool(t.Context(), mcp.Call{}, removeAPIPermissionsInput{ID: orders.ID, Keys: []string{"write:orders", "missing"}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)

	output, err := h.removeAPIPermissionsTool(t.Context(), mcp.Call{}, removeAPIPermissionsInput{ID: orders.ID, Keys: []string{"write:orders"}})
	require.NoError(t, err)
	remaining := output.(apiResult).Permissions
	require.Len(t, remaining, 2)
	require.Equal(t, "eye", remaining[1].Icon)
	require.Equal(t, []string{"read:orders"}, clientGrantKeys(t, h, "shop", orders.ID))
}

func TestPermissionToolsLimitHowMuchTheyProcess(t *testing.T) {
	h := newHandler(New(Dependencies{DB: testutils.NewDatabaseForTest(t)}).service)
	orders, err := h.service.Create(t.Context(), apiCreateDto{Name: "Orders", Resource: "https://orders.example.com"})
	require.NoError(t, err)

	permissions := make([]permissionInput, 1000)
	for i := range permissions {
		permissions[i] = permissionInput{Key: fmt.Sprintf("key-%d", i), Name: "Permission"}
	}
	_, err = h.addAPIPermissionsTool(t.Context(), mcp.Call{}, addAPIPermissionsInput{ID: orders.ID, Permissions: permissions})
	require.NoError(t, err)

	_, err = h.addAPIPermissionsTool(t.Context(), mcp.Call{}, addAPIPermissionsInput{ID: orders.ID, Permissions: []permissionInput{{Key: "one-more", Name: "Permission"}}})
	require.ErrorContains(t, err, "'max'")

	repeated := slices.Repeat([]string{"key-0"}, 1001)
	_, err = h.removeAPIPermissionsTool(t.Context(), mcp.Call{}, removeAPIPermissionsInput{ID: orders.ID, Keys: repeated})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
	_, err = h.updateAPITool(t.Context(), mcp.Call{}, updateAPIInput{ID: orders.ID, CIMDPermissionKeys: &repeated})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
}

func TestUpdateAPIToolKeepsFieldsThatWereNotGiven(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := newHandler(New(Dependencies{DB: db}).service)
	orders, err := h.service.Create(t.Context(), apiCreateDto{Name: "Orders", Resource: "https://orders.example.com"})
	require.NoError(t, err)

	output, err := h.updateAPITool(t.Context(), mcp.Call{}, updateAPIInput{ID: orders.ID, AccessTokenSigningAlg: new("ES384")})
	require.NoError(t, err)
	require.Equal(t, "Orders", output.(apiResult).Name)
	require.Equal(t, "ES384", output.(apiResult).AccessTokenSigningAlg)

	require.NoError(t, db.Create(&model.Client{ID: "server", Name: "Server"}).Error)
	_, err = h.updateAPITool(t.Context(), mcp.Call{}, updateAPIInput{ID: orders.ID, ClientID: new("server")})
	require.NoError(t, err)

	output, err = h.updateAPITool(t.Context(), mcp.Call{}, updateAPIInput{ID: orders.ID, Name: new("Shop orders")})
	require.NoError(t, err)
	require.Equal(t, "Shop orders", output.(apiResult).Name)
	require.Equal(t, "ES384", output.(apiResult).AccessTokenSigningAlg)
	require.Equal(t, new("server"), output.(apiResult).ClientID)

	// The schema has no null, so an empty string removes the client
	output, err = h.updateAPITool(t.Context(), mcp.Call{}, updateAPIInput{ID: orders.ID, ClientID: new("")})
	require.NoError(t, err)
	require.Nil(t, output.(apiResult).ClientID)
}

func TestUpdateAPIClientAccessToolKeepsFieldsThatWereNotGiven(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := newHandler(New(Dependencies{DB: db}).service)

	orders, err := h.service.Create(t.Context(), apiCreateDto{Name: "Orders", Resource: "https://orders.example.com"})
	require.NoError(t, err)
	_, err = h.service.UpdatePermissions(t.Context(), orders.ID, apiPermissionsUpdateDto{Permissions: []apiPermissionInputDto{
		{Key: "read:orders", Name: "Read"},
		{Key: "write:orders", Name: "Write"},
	}})
	require.NoError(t, err)
	require.NoError(t, db.Create(&model.Client{ID: "shop", Name: "Shop"}).Error)
	require.NoError(t, db.Create(&model.Client{ID: "spa", Name: "SPA", IsPublic: true}).Error)

	update := func(input updateAPIClientAccessInput) (grantResult, error) {
		output, err := h.updateAPIClientAccessTool(t.Context(), mcp.Call{}, input)
		if err != nil {
			return grantResult{}, err
		}
		return output.(grantResult), nil
	}

	_, err = update(updateAPIClientAccessInput{APIID: orders.ID, ClientID: "shop", UserDelegatedPermissionKeys: &[]string{"read:orders"}})
	require.NoError(t, err)
	grant, err := update(updateAPIClientAccessInput{APIID: orders.ID, ClientID: "shop", ClientPermissionKeys: &[]string{"write:orders"}})
	require.NoError(t, err)
	require.Equal(t, grantResult{
		UserDelegatedAccess:         true,
		UserDelegatedPermissionKeys: []string{"read:orders"},
		ClientAccess:                true,
		ClientPermissionKeys:        []string{"write:orders"},
	}, grant)

	// A key the API doesn't have is rejected instead of ignored
	_, err = update(updateAPIClientAccessInput{APIID: orders.ID, ClientID: "shop", UserDelegatedPermissionKeys: &[]string{"read:orders", "missing"}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)

	// Client access for a public client is rejected instead of dropped
	_, err = update(updateAPIClientAccessInput{APIID: orders.ID, ClientID: "spa", ClientPermissionKeys: &[]string{"write:orders"}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)
}

func TestToolsChangingAccessToTheBuiltInAPIRequireAdminAccess(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := newHandler(New(Dependencies{DB: db, Issuer: bootstrapTestAppURL}).service)
	require.NoError(t, Bootstrap(t.Context(), db, bootstrapTestAppURL))
	require.NoError(t, db.Create(&model.Client{ID: "automation", Name: "Automation"}).Error)
	orders, err := h.service.Create(t.Context(), apiCreateDto{Name: "Orders", Resource: "https://orders.example.com"})
	require.NoError(t, err)

	cimdAccess := func(apiID string) updateAPIInput {
		return updateAPIInput{ID: apiID, AllowCIMDClients: new(true)}
	}
	clientAccess := func(apiID string) updateAPIClientAccessInput {
		return updateAPIClientAccessInput{APIID: apiID, ClientID: "automation", ClientPermissionKeys: &[]string{string(authz.UsersRead)}}
	}

	// Without admin access only the custom API's access may change
	apisWrite := callWith(authz.APIsWrite)
	_, err = h.updateAPITool(t.Context(), apisWrite, cimdAccess(BuiltInAPIID))
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)
	_, err = h.updateAPIClientAccessTool(t.Context(), apisWrite, clientAccess(BuiltInAPIID))
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)
	_, err = h.removeAPIClientAccessTool(t.Context(), apisWrite, apiClientInput{APIID: BuiltInAPIID, ClientID: "automation"})
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)
	_, err = h.updateAPITool(t.Context(), apisWrite, cimdAccess(orders.ID))
	require.NoError(t, err)

	// With admin access, the built-in API's metadata document client access changes without a rename, which it refuses
	adminAccess := callWith(authz.APIsWrite, authz.AdminAccessWrite)
	output, err := h.updateAPITool(t.Context(), adminAccess, updateAPIInput{ID: BuiltInAPIID, CIMDPermissionKeys: &[]string{string(authz.AccountRead)}})
	require.NoError(t, err)
	updated := output.(apiResult)
	require.True(t, updated.BuiltIn)
	require.False(t, updated.AllowCIMDClients)
	for _, permission := range updated.Permissions {
		require.Equal(t, permission.Key == string(authz.AccountRead), permission.AllowedForCIMDClients, permission.Key)
	}
	_, err = h.updateAPIClientAccessTool(t.Context(), adminAccess, clientAccess(BuiltInAPIID))
	require.NoError(t, err)
	_, err = h.removeAPIClientAccessTool(t.Context(), adminAccess, apiClientInput{APIID: BuiltInAPIID, ClientID: "automation"})
	require.NoError(t, err)
}

func clientGrantKeys(t *testing.T, h *handler, clientID, apiID string) []string {
	t.Helper()
	output, err := h.getClientAPIAccessTool(t.Context(), mcp.Call{}, clientAPIAccessInput{ClientID: clientID})
	require.NoError(t, err)
	for _, access := range output.(clientAPIAccessListResult).APIs {
		if access.API.ID == apiID {
			return access.UserDelegatedPermissionKeys
		}
	}
	return nil
}
