package usergroups

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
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
				err := groupService.ChangeUsers(t.Context(), group.ID, func(memberIDs []string) ([]string, error) {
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

	err := groupService.ChangeUsers(t.Context(), group.ID, replaceMembers([]string{joiner.ID}), auditlogs.Origin{})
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

// SQLite allows 32,766 variables in a statement
func TestUpdatesGroupWithThousandsOfMembers(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	groupService := newService(db, nil, nil, &fakeAuditLogger{}, noPocketIDClients{})
	group, err := groupService.Create(t.Context(), dto.UserGroupCreateDto{Name: "staff", FriendlyName: "Staff"}, auditlogs.Origin{})
	require.NoError(t, err)

	users := make([]model.User, 33_000)
	for i := range users {
		users[i] = model.User{Username: "user" + strconv.Itoa(i)}
	}
	require.NoError(t, db.CreateInBatches(&users, 500).Error)
	userIDs := make([]string, len(users))
	for i, user := range users {
		userIDs[i] = user.ID
	}

	err = groupService.ChangeUsers(t.Context(), group.ID, replaceMembers(userIDs), auditlogs.Origin{})
	require.NoError(t, err)
	_, err = groupService.Update(t.Context(), &appconfig.AppConfigModel{}, group.ID, dto.Replace(dto.UserGroupCreateDto{Name: "staff", FriendlyName: "All staff"}), auditlogs.Origin{})
	require.NoError(t, err)
	_, err = groupService.UpdateAllowedClient(t.Context(), group.ID, dto.UserGroupUpdateAllowedClientsDto{}, auditlogs.Origin{})
	require.NoError(t, err)

	err = groupService.AddUsers(t.Context(), group.ID, userIDs, auditlogs.Origin{})
	require.NoError(t, err)
	err = groupService.loadUsers(t.Context(), &group)
	require.NoError(t, err)
	require.Len(t, group.Users, len(users))

	err = groupService.ChangeUsers(t.Context(), group.ID, replaceMembers(userIDs[:1]), auditlogs.Origin{})
	require.NoError(t, err)
	memberIDs, err := groupService.memberIDs(t.Context(), db, group.ID)
	require.NoError(t, err)
	require.Equal(t, userIDs[:1], memberIDs)
}

// Postgres also finds an ID in uppercase, which must neither remove a member by accident nor add them a second time
func TestMemberChangesWithOtherSpellingOfAnID(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		auditLog := &fakeAuditLogger{}
		groupService := newService(db, nil, nil, auditLog, noPocketIDClients{})
		member := model.User{Username: "member"}
		require.NoError(t, db.Create(&member).Error)
		group := model.UserGroup{Name: "family", FriendlyName: "Family", Users: []model.User{member}}
		require.NoError(t, db.Omit("Users.*").Create(&group).Error)
		uppercaseID := strings.ToUpper(member.ID)

		requireMembers := func(expected ...string) {
			memberIDs, err := groupService.memberIDs(t.Context(), db, group.ID)
			require.NoError(t, err)
			require.ElementsMatch(t, expected, memberIDs)
		}

		err := groupService.ChangeUsers(t.Context(), group.ID, replaceMembers([]string{member.ID, uppercaseID}), auditlogs.Origin{})
		require.NoError(t, err)
		requireMembers(member.ID)

		// SQLite compares IDs as text, so an uppercase one belongs to no user
		if common.EnvConfig.DbProvider != common.DbProviderPostgres {
			err = groupService.AddUsers(t.Context(), group.ID, []string{uppercaseID}, auditlogs.Origin{})
			require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
			return
		}

		err = groupService.ChangeUsers(t.Context(), group.ID, replaceMembers([]string{uppercaseID}), auditlogs.Origin{})
		require.NoError(t, err)
		err = groupService.AddUsers(t.Context(), group.ID, []string{uppercaseID}, auditlogs.Origin{})
		require.NoError(t, err)
		requireMembers(member.ID)
		require.Empty(t, auditLog.entries)

		err = groupService.RemoveUser(t.Context(), group.ID, uppercaseID, auditlogs.Origin{})
		require.NoError(t, err)
		requireMembers()
	})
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

func (noPocketIDClients) RequireAdminAccessForNewMembers(context.Context, *gorm.DB, authz.Principal, []string, []string) error {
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
	err := groupService.ChangeUsers(t.Context(), group.ID, replaceMembers([]string{user.ID}), auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"create user_groups_users", "update user_groups"}, *writes)

	*writes = nil
	_, err = groupService.UpdateAllowedClient(t.Context(), group.ID, dto.UserGroupUpdateAllowedClientsDto{ClientIDs: []string{client.ID}}, auditlogs.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"create clients_allowed_user_groups"}, *writes)
}

// changedPocketIDClients rejects every change to the groups of a client, like for a principal without admin access when all clients may use Pocket ID's own API
type changedPocketIDClients struct{}

var errAdminAccessRequired = errors.New("admin access required")

func (changedPocketIDClients) RequireAdminAccessForClients(_ context.Context, _ *gorm.DB, _ authz.Principal, clientIDs ...string) error {
	if len(clientIDs) > 0 {
		return errAdminAccessRequired
	}
	return nil
}

func (changedPocketIDClients) RequireAdminAccessForNewMembers(_ context.Context, _ *gorm.DB, _ authz.Principal, _, userIDs []string) error {
	if len(userIDs) > 0 {
		return errAdminAccessRequired
	}
	return nil
}

func TestUpdateUsersChecksOnlyNewMembers(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	member := model.User{Username: "member"}
	joiner := model.User{Username: "joiner"}
	require.NoError(t, db.Create(&joiner).Error)
	group := model.UserGroup{Name: "operators", FriendlyName: "Operators", Users: []model.User{member}}
	require.NoError(t, db.Create(&group).Error)
	memberID := group.Users[0].ID
	groupService := newService(db, nil, nil, &fakeAuditLogger{}, changedPocketIDClients{})

	err := groupService.ChangeUsers(t.Context(), group.ID, replaceMembers([]string{memberID, joiner.ID}), auditlogs.Origin{})
	require.ErrorIs(t, err, errAdminAccessRequired)
	memberIDs, err := groupService.memberIDs(t.Context(), db, group.ID)
	require.NoError(t, err)
	require.Equal(t, []string{memberID}, memberIDs)

	// Keeping or removing members gives no client access to anyone
	for _, userIDs := range [][]string{{memberID}, nil} {
		err = groupService.ChangeUsers(t.Context(), group.ID, replaceMembers(userIDs), auditlogs.Origin{})
		require.NoError(t, err)
	}
}

// Only Postgres runs both transactions at the same time, because a SQLite transaction takes the write lock before it reads
func TestUpdateAllowedClientCannotUndoAConcurrentRemoval(t *testing.T) {
	db := testutils.NewPostgresDatabaseForTest(t)

	// Column types such as DateTime pick their encoding from the configured provider
	previousProvider := common.EnvConfig.DbProvider
	common.EnvConfig.DbProvider = common.DbProviderPostgres
	t.Cleanup(func() {
		common.EnvConfig.DbProvider = previousProvider
	})

	waiting := func(count int64) func() bool {
		return func() bool {
			var current int64
			err := db.Raw(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&current).Error
			return err == nil && current == count
		}
	}

	// An admin can remove the group from the client or the client from the group
	for _, side := range []string{"client", "group"} {
		t.Run(side, func(t *testing.T) {
			group := model.UserGroup{Name: side, FriendlyName: side}
			require.NoError(t, db.Create(&group).Error)
			client := model.Client{Name: "Admin CLI", AllowedUserGroups: []model.UserGroup{group}}
			require.NoError(t, db.Create(&client).Error)

			update := func(clients PocketIDClients, clientIDs ...string) <-chan error {
				updated := make(chan error, 1)
				go func() {
					_, err := newService(db, nil, nil, &fakeAuditLogger{}, clients).UpdateAllowedClient(t.Context(), group.ID, dto.UserGroupUpdateAllowedClientsDto{ClientIDs: clientIDs}, auditlogs.Origin{})
					updated <- err
				}()
				return updated
			}

			// The removal holds the client and hasn't committed yet
			holder := db.Begin()
			defer holder.Rollback()
			require.NoError(t, holder.Clauses(clause.Locking{Strength: "UPDATE"}).First(&model.Client{}, "id = ?", client.ID).Error)
			queued := int64(1)
			var removed <-chan error
			if side == "client" {
				require.NoError(t, holder.Exec("DELETE FROM clients_allowed_user_groups WHERE user_group_id = ?", group.ID).Error)
			} else {
				removed = update(noPocketIDClients{})
				require.Eventually(t, waiting(queued), 5*time.Second, 10*time.Millisecond)
				queued++
			}

			// Someone without admin access saves the clients the group had before
			restored := update(changedPocketIDClients{}, client.ID)
			require.Eventually(t, waiting(queued), 5*time.Second, 10*time.Millisecond)

			require.NoError(t, holder.Commit().Error)
			if removed != nil {
				require.NoError(t, <-removed)
			}
			require.ErrorIs(t, <-restored, errAdminAccessRequired)
		})
	}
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
