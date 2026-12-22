package oidc

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestUpdateClientToolKeepsFieldsThatWereNotGiven(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}
	h := clientHandler{service: s}

	launchURL := "https://photos.example.com"
	client, _, err := s.CreateClient(t.Context(), dto.ClientCreateDto{ClientUpdateDto: dto.ClientUpdateDto{
		Name:                       "Photos",
		CallbackURLs:               []string{"https://photos.example.com/callback"},
		LogoutCallbackURLs:         []string{"https://photos.example.com/logout"},
		PkceEnabled:                true,
		LaunchURL:                  &launchURL,
		AccessTokenDurationMinutes: 30,
		Credentials: dto.ClientCredentialsDto{FederatedIdentities: []dto.ClientFederatedIdentityDto{
			{Issuer: "https://issuer.example.com", Subject: "photos", JWKS: "https://issuer.example.com/jwks"},
		}},
	}}, auditlogs.Origin{}, false)
	require.NoError(t, err)

	group := model.UserGroup{FriendlyName: "Family", Name: "family"}
	require.NoError(t, db.Create(&group).Error)

	output, err := h.updateClientTool(t.Context(), mcp.Call{}, updateClientInput{
		ID:                  client.ID,
		Name:                new("Family photos"),
		AllowedUserGroupIDs: &[]string{group.ID},
	})
	require.NoError(t, err)
	updated := output.(clientResult)

	require.Equal(t, "Family photos", updated.Name)
	require.Equal(t, []string{"https://photos.example.com/callback"}, updated.CallbackURLs)
	require.Equal(t, []string{"https://photos.example.com/logout"}, updated.LogoutCallbackURLs)
	require.True(t, updated.PkceEnabled)
	require.Equal(t, &launchURL, updated.LaunchURL)
	require.EqualValues(t, 30, updated.AccessTokenDurationMinutes)
	require.Len(t, updated.Credentials.FederatedIdentities, 1)
	require.Equal(t, "https://issuer.example.com/jwks", updated.Credentials.FederatedIdentities[0].JWKS)
	require.True(t, updated.IsGroupRestricted)
	require.Len(t, updated.AllowedUserGroups, 1)

	// An empty group list lifts the restriction
	output, err = h.updateClientTool(t.Context(), mcp.Call{}, updateClientInput{ID: client.ID, AllowedUserGroupIDs: &[]string{}})
	require.NoError(t, err)
	require.False(t, output.(clientResult).IsGroupRestricted)
	require.Empty(t, output.(clientResult).AllowedUserGroups)

	// Removing a logo the client doesn't have is not an error
	output, err = h.updateClientTool(t.Context(), mcp.Call{}, updateClientInput{ID: client.ID, Disabled: new(true), DeviceCodeEnabled: new(false), LaunchURL: new(""), LogoURL: new("")})
	require.NoError(t, err)
	updated = output.(clientResult)
	require.Nil(t, updated.LaunchURL)
	require.True(t, updated.Disabled)
	require.False(t, updated.DeviceCodeEnabled)
	require.Equal(t, "Family photos", updated.Name)
	require.Equal(t, common.EnvConfig.AppURL+"/.well-known/openid-configuration", updated.DiscoveryURL)

	// Unknown groups fail before anything is saved
	_, err = h.updateClientTool(t.Context(), mcp.Call{}, updateClientInput{ID: client.ID, Name: new("Photos"), AllowedUserGroupIDs: &[]string{"missing"}})
	require.ErrorContains(t, err, "missing")
	current, err := s.GetClient(t.Context(), client.ID)
	require.NoError(t, err)
	require.Equal(t, "Family photos", current.Name)
	require.False(t, current.IsGroupRestricted)
}

// groupRecordingBackchannelLogout records the client's allowed groups whenever users who lost group access are logged out
type groupRecordingBackchannelLogout struct {
	BackchannelLogout
	db            *gorm.DB
	allowedGroups [][]string
}

func (b *groupRecordingBackchannelLogout) NotifyLostGroupAccess(ctx context.Context, _ []string, clientID string) {
	var groupIDs []string
	b.db.WithContext(ctx).Table("clients_allowed_user_groups").Where("client_id = ?", clientID).Pluck("user_group_id", &groupIDs)
	b.allowedGroups = append(b.allowedGroups, groupIDs)
}

func TestUpdateClientToolKeepsMembersOfNewlyAllowedGroupsSignedIn(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	backchannelLogout := &groupRecordingBackchannelLogout{db: db}
	h := clientHandler{service: &clientService{db: db, backchannelLogout: backchannelLogout, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}}

	client := model.Client{Name: "Photos"}
	require.NoError(t, db.Create(&client).Error)
	group := model.UserGroup{FriendlyName: "Family", Name: "family"}
	require.NoError(t, db.Create(&group).Error)

	_, err := h.updateClientTool(t.Context(), mcp.Call{}, updateClientInput{ID: client.ID, AllowedUserGroupIDs: &[]string{group.ID}})
	require.NoError(t, err)

	require.NotEmpty(t, backchannelLogout.allowedGroups)
	for _, groupIDs := range backchannelLogout.allowedGroups {
		require.Equal(t, []string{group.ID}, groupIDs, "users were logged out before the group's members were allowed in")
	}
}

// deniedAdminAccess refuses every client as if it was granted access to Pocket ID's own API right before the transaction, which a check outside of it misses
type deniedAdminAccess struct {
	fakeAPIAccess
}

func (deniedAdminAccess) RequireAdminAccessForClients(_ context.Context, tx *gorm.DB, _ authz.Principal, _ ...string) error {
	if tx == nil {
		return nil
	}
	return apperror.MissingScope(string(authz.AdminAccessWrite))
}

func TestClientGroupsTools(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	auditLog := &fakeAuditLogger{}
	h := clientHandler{service: &clientService{db: db, auditLog: auditLog, apiAccess: fakeAPIAccess{}}}

	family := model.UserGroup{FriendlyName: "Family", Name: "family"}
	require.NoError(t, db.Create(&family).Error)
	friends := model.UserGroup{FriendlyName: "Friends", Name: "friends"}
	require.NoError(t, db.Create(&friends).Error)
	client := model.Client{Name: "Photos"}
	require.NoError(t, db.Create(&client).Error)

	allowedGroupIDs := func(output any) []string {
		var ids []string
		for _, group := range output.(clientResult).AllowedUserGroups {
			ids = append(ids, group.ID)
		}
		slices.Sort(ids)
		return ids
	}

	// An unknown group fails without restricting the client
	_, err := h.addClientGroupsTool(t.Context(), mcp.Call{}, clientGroupsInput{ID: client.ID, GroupIDs: []string{family.ID, "missing"}})
	require.ErrorContains(t, err, "missing")
	unchanged, err := h.service.GetClient(t.Context(), client.ID)
	require.NoError(t, err)
	require.False(t, unchanged.IsGroupRestricted)
	require.Empty(t, unchanged.AllowedUserGroups)

	// Adding groups to an unrestricted client restricts it to them
	output, err := h.addClientGroupsTool(t.Context(), mcp.Call{}, clientGroupsInput{ID: client.ID, GroupIDs: []string{family.ID, friends.ID, family.ID}})
	require.NoError(t, err)
	require.True(t, output.(clientResult).IsGroupRestricted)
	require.ElementsMatch(t, []string{family.ID, friends.ID}, allowedGroupIDs(output))
	require.Contains(t, auditLog.events, auditlogs.EventClientUpdated)

	// Removing keeps the other groups
	output, err = h.removeClientGroupsTool(t.Context(), mcp.Call{}, clientGroupsInput{ID: client.ID, GroupIDs: []string{friends.ID}})
	require.NoError(t, err)
	require.Equal(t, []string{family.ID}, allowedGroupIDs(output))

	// The last group stays, and so does a group given with an unknown one
	_, err = h.removeClientGroupsTool(t.Context(), mcp.Call{}, clientGroupsInput{ID: client.ID, GroupIDs: []string{family.ID}})
	require.ErrorContains(t, err, "update_client")
	_, err = h.removeClientGroupsTool(t.Context(), mcp.Call{}, clientGroupsInput{ID: client.ID, GroupIDs: []string{family.ID, "missing"}})
	require.ErrorContains(t, err, "missing")
	current, err := h.service.GetClient(t.Context(), client.ID)
	require.NoError(t, err)
	require.True(t, current.IsGroupRestricted)
	require.Len(t, current.AllowedUserGroups, 1)

	// Both tools need the same admin access as updating the client
	denied := clientHandler{service: &clientService{db: db, auditLog: auditLog, apiAccess: deniedAdminAccess{}}}
	_, err = denied.addClientGroupsTool(t.Context(), mcp.Call{}, clientGroupsInput{ID: client.ID, GroupIDs: []string{friends.ID}})
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden))
	_, err = denied.removeClientGroupsTool(t.Context(), mcp.Call{}, clientGroupsInput{ID: client.ID, GroupIDs: []string{family.ID}})
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden))
}

func TestCreateClientToolRejectsUnknownGroups(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := clientHandler{service: &clientService{db: db, auditLog: &fakeAuditLogger{}, apiAccess: fakeAPIAccess{}}}

	_, err := h.createClientTool(t.Context(), mcp.Call{}, createClientInput{Name: "Photos", AllowedUserGroupIDs: []string{"missing"}})
	require.ErrorContains(t, err, "missing")

	var count int64
	require.NoError(t, db.Model(&model.Client{}).Count(&count).Error)
	require.Zero(t, count)
}

// The logo error reaches the model, so internal details such as resolved addresses stay in the log
func TestCreateClientToolHidesInternalLogoErrors(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	transport := &testutils.MockRoundTripper{Err: errors.New("dial tcp 10.0.0.5:443: blocked by OUTBOUND_ALLOWED_HOSTS_LOGOS")}
	h := clientHandler{service: &clientService{db: db, auditLog: &fakeAuditLogger{}, httpClient: &http.Client{Transport: transport}, apiAccess: fakeAPIAccess{}}}

	output, err := h.createClientTool(t.Context(), mcp.Call{}, createClientInput{Name: "Photos", LogoURL: new("https://logo.example.com/logo.png")})
	require.NoError(t, err)

	logoError := output.(createdClientResult).LogoError
	require.NotEmpty(t, logoError)
	require.NotContains(t, logoError, "10.0.0.5")
	require.NotContains(t, logoError, "OUTBOUND_ALLOWED_HOSTS")
}

func TestSearchClientsToolFilters(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := clientHandler{service: &clientService{db: db}}

	require.NoError(t, db.Create(&[]model.Client{
		{Name: "photos"},
		{Name: "Notes", Disabled: true},
		{Name: "Agent", ClientType: model.ClientTypeCIMD},
	}).Error)

	search := func(input searchClientsInput) []string {
		output, err := h.searchClientsTool(t.Context(), mcp.Call{}, input)
		require.NoError(t, err)
		var names []string
		for _, client := range output.(dto.Paginated[clientSummary]).Data {
			names = append(names, client.Name)
		}
		return names
	}

	require.Equal(t, []string{"Agent", "Notes", "photos"}, search(searchClientsInput{}))
	require.Equal(t, []string{"Notes"}, search(searchClientsInput{Disabled: new(true)}))
	require.Equal(t, []string{"Agent"}, search(searchClientsInput{ClientType: model.ClientTypeCIMD}))

	_, err := h.searchClientsTool(t.Context(), mcp.Call{}, searchClientsInput{ClientType: "custom"})
	require.Error(t, err)
}
