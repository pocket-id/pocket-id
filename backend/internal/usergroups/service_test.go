package usergroups

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestGetReturnsUserGroupNotFound(t *testing.T) {
	groupService := newService(testutils.NewDatabaseForTest(t), nil, nil, &fakeAuditLogger{}, noPocketIDClients{})

	_, err := groupService.Get(t.Context(), "missing-group")
	require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "User group", appErr.Details()["resource"])
}

func TestUserGroupListSearchMatchesFriendlyName(t *testing.T) {
	groupService := newService(testutils.NewDatabaseForTest(t), nil, nil, &fakeAuditLogger{}, noPocketIDClients{})

	_, err := groupService.Create(t.Context(), dto.UserGroupCreateDto{
		Name:         "qa_team",
		FriendlyName: "QA Engineering",
	}, auditlogs.Origin{})

	require.NoError(t, err)

	// A search for the friendly name must find the group, since the
	// friendly name is the name shown in the UI.
	groups, pagination, err := groupService.List(t.Context(), "Engineering", utils.ListRequestOptions{})
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Equal(t, "QA Engineering", groups[0].FriendlyName)
	require.EqualValues(t, 1, pagination.TotalItems)

	// The internal name must remain searchable too.
	groups, _, err = groupService.List(t.Context(), "qa_team", utils.ListRequestOptions{})
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Equal(t, "QA Engineering", groups[0].FriendlyName)

	// A fragment matching neither field returns nothing.
	groups, _, err = groupService.List(t.Context(), "Design", utils.ListRequestOptions{})
	require.NoError(t, err)
	require.Empty(t, groups)
}

func TestChangeUsersKeepsConcurrentChanges(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		groupService := newService(db, nil, nil, &fakeAuditLogger{}, noPocketIDClients{})
		group, err := groupService.Create(t.Context(), dto.UserGroupCreateDto{Name: "family", FriendlyName: "Family"}, auditlogs.Origin{})
		require.NoError(t, err)

		userIDs := make([]string, 10)
		for i := range userIDs {
			user := model.User{Username: "user" + strconv.Itoa(i)}
			require.NoError(t, db.Create(&user).Error)
			userIDs[i] = user.ID
		}

		var wg sync.WaitGroup
		for _, userID := range userIDs {
			wg.Go(func() {
				_, err := groupService.ChangeUsers(t.Context(), group.ID, func(memberIDs []string) ([]string, error) {
					return append(memberIDs, userID), nil
				}, auditlogs.Origin{})
				assert.NoError(t, err)
			})
		}
		wg.Wait()

		memberIDs, err := groupService.memberIDs(t.Context(), db, group.ID)
		require.NoError(t, err)
		require.ElementsMatch(t, userIDs, memberIDs)
	})
}

type recordedEntry struct {
	event  auditlogs.Event
	userID string
	data   auditlogs.Data
}

type fakeAuditLogger struct {
	mu      sync.Mutex
	entries []recordedEntry
}

func (f *fakeAuditLogger) Record(_ context.Context, event auditlogs.Event, _ auditlogs.Origin, userID string, data auditlogs.Data, _ *gorm.DB) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, recordedEntry{event: event, userID: userID, data: data})
}

func TestMembershipAndClientChangesAreRecorded(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	auditLog := &fakeAuditLogger{}
	groupService := newService(db, nil, nil, auditLog, noPocketIDClients{})
	leaver := model.User{Username: "leaver"}
	joiner := model.User{Username: "joiner"}
	require.NoError(t, db.Create(&leaver).Error)
	require.NoError(t, db.Create(&joiner).Error)
	client := model.Client{Name: "Photos"}
	require.NoError(t, db.Create(&client).Error)
	group := model.UserGroup{Name: "family", FriendlyName: "Family", Users: []model.User{leaver}}
	require.NoError(t, db.Create(&group).Error)

	_, err := groupService.UpdateUsers(t.Context(), group.ID, []string{joiner.ID}, auditlogs.Origin{})
	require.NoError(t, err)
	_, err = groupService.UpdateAllowedClient(t.Context(), group.ID, dto.UserGroupUpdateAllowedClientsDto{ClientIDs: []string{client.ID}}, auditlogs.Origin{})
	require.NoError(t, err)

	assert.Equal(t, []recordedEntry{
		{event: auditlogs.EventGroupMemberAdded, userID: joiner.ID, data: auditlogs.Data{"groupID": group.ID, "groupName": "Family"}},
		{event: auditlogs.EventGroupMemberRemoved, userID: leaver.ID, data: auditlogs.Data{"groupID": group.ID, "groupName": "Family"}},
		{event: auditlogs.EventClientGroupAdded, data: auditlogs.Data{"clientID": client.ID, "clientName": "Photos", "groupID": group.ID, "groupName": "Family"}},
	}, auditLog.entries)

	// A rename is recorded with both names, a change of the notes alone is not
	auditLog.entries = nil
	_, err = groupService.Update(t.Context(), &appconfig.AppConfigModel{}, group.ID, dto.Replace(dto.UserGroupCreateDto{Name: "admins", FriendlyName: "Family", Notes: "Renamed"}), auditlogs.Origin{})
	require.NoError(t, err)
	_, err = groupService.Update(t.Context(), &appconfig.AppConfigModel{}, group.ID, dto.Replace(dto.UserGroupCreateDto{Name: "admins", FriendlyName: "Family"}), auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []recordedEntry{
		{event: auditlogs.EventGroupUpdated, data: auditlogs.Data{"groupID": group.ID, "groupName": "Family", "changes": "name: family → admins"}},
	}, auditLog.entries)
}

func TestUpdatesGroupWithThousandsOfMembers(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	groupService := newService(db, nil, nil, &fakeAuditLogger{}, noPocketIDClients{})
	group, err := groupService.Create(t.Context(), dto.UserGroupCreateDto{Name: "staff", FriendlyName: "Staff"}, auditlogs.Origin{})
	require.NoError(t, err)

	users := make([]model.User, 2500)
	for i := range users {
		users[i] = model.User{Username: "user" + strconv.Itoa(i)}
	}
	require.NoError(t, db.CreateInBatches(&users, 500).Error)
	userIDs := make([]string, len(users))
	for i, user := range users {
		userIDs[i] = user.ID
	}

	_, err = groupService.UpdateUsers(t.Context(), group.ID, userIDs, auditlogs.Origin{})
	require.NoError(t, err)
	_, err = groupService.Update(t.Context(), &appconfig.AppConfigModel{}, group.ID, dto.Replace(dto.UserGroupCreateDto{Name: "staff", FriendlyName: "All staff"}), auditlogs.Origin{})
	require.NoError(t, err)
	_, err = groupService.UpdateAllowedClient(t.Context(), group.ID, dto.UserGroupUpdateAllowedClientsDto{}, auditlogs.Origin{})
	require.NoError(t, err)

	memberIDs, err := groupService.memberIDs(t.Context(), db, group.ID)
	require.NoError(t, err)
	require.ElementsMatch(t, userIDs, memberIDs)
}

func TestLdapSyncKeepsGroupNotes(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	groupService := newService(db, nil, nil, &fakeAuditLogger{}, noPocketIDClients{})
	group, err := groupService.Create(t.Context(), dto.UserGroupCreateDto{Name: "staff", FriendlyName: "Staff", Notes: "Everyone on payroll"}, auditlogs.Origin{})
	require.NoError(t, err)

	// LDAP sends no notes, so a sync must not clear the ones an admin wrote
	group, err = groupService.updateInternal(t.Context(), group.ID, dto.UserGroupCreateDto{Name: "staff", FriendlyName: "All staff"}, true, auditlogs.LDAPSync, db, &appconfig.AppConfigModel{})
	require.NoError(t, err)
	require.Equal(t, "All staff", group.FriendlyName)
	require.Equal(t, "Everyone on payroll", group.Notes)
}

// noPocketIDClients treats every client as one without access to Pocket ID's own API
type noPocketIDClients struct{}

func (noPocketIDClients) RequireAdminAccessForClients(context.Context, *gorm.DB, authz.Principal, ...string) error {
	return nil
}

func TestMembershipAndClientSavesWriteOnlyReferences(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	groupService := newService(db, nil, nil, &fakeAuditLogger{}, noPocketIDClients{})
	user := model.User{Username: "member"}
	require.NoError(t, db.Create(&user).Error)
	client := model.Client{Name: "Photos"}
	require.NoError(t, db.Create(&client).Error)
	group := model.UserGroup{Name: "family", FriendlyName: "Family"}
	require.NoError(t, db.Create(&group).Error)

	writes := testutils.RecordWrites(t, db)
	_, err := groupService.UpdateUsers(t.Context(), group.ID, []string{user.ID}, auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"create user_groups_users", "update user_groups"}, *writes)

	*writes = nil
	_, err = groupService.UpdateAllowedClient(t.Context(), group.ID, dto.UserGroupUpdateAllowedClientsDto{ClientIDs: []string{client.ID}}, auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"create clients_allowed_user_groups"}, *writes)
}

func TestFillMemberCounts(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	groupService := newService(db, nil, nil, &fakeAuditLogger{}, noPocketIDClients{})
	alice := model.User{Username: "alice"}
	bob := model.User{Username: "bob"}
	require.NoError(t, db.Create(&alice).Error)
	require.NoError(t, db.Create(&bob).Error)
	family := model.UserGroup{Name: "family", FriendlyName: "Family", Users: []model.User{alice, bob}}
	friends := model.UserGroup{Name: "friends", FriendlyName: "Friends"}
	require.NoError(t, db.Create(&family).Error)
	require.NoError(t, db.Create(&friends).Error)

	groups := []dto.UserGroupMinimalDto{{ID: family.ID}, {ID: friends.ID}}
	require.NoError(t, groupService.FillMemberCounts(t.Context(), groups))
	assert.Equal(t, int64(2), groups[0].UserCount)
	assert.Equal(t, int64(0), groups[1].UserCount)
}
