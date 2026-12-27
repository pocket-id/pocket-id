package usergroups

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/backchannellogout"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

type Service struct {
	db                *gorm.DB
	scimSyncScheduler ScimSyncScheduler
	backchannelLogout *backchannellogout.Service
	auditLog          AuditLogger
	pocketIDClients   PocketIDClients
}

func newService(db *gorm.DB, scimSyncScheduler ScimSyncScheduler, backchannelLogout *backchannellogout.Service, auditLog AuditLogger, pocketIDClients PocketIDClients) *Service {
	return &Service{db: db, scimSyncScheduler: scimSyncScheduler, backchannelLogout: backchannelLogout, auditLog: auditLog, pocketIDClients: pocketIDClients}
}

func (s *Service) List(ctx context.Context, name string, listRequestOptions utils.ListRequestOptions) (groups []model.UserGroup, response utils.PaginationResponse, err error) {
	query := s.db.
		WithContext(ctx).
		Preload("CustomClaims").
		Model(&model.UserGroup{})

	if name != "" {
		searchPattern := "%" + name + "%"
		query = query.Where("name LIKE ? OR friendly_name LIKE ?", searchPattern, searchPattern)
	}

	// As userCount is not a column we need to manually sort it
	if listRequestOptions.Sort.Column == "userCount" {
		query = query.Select("user_groups.*, COUNT(user_groups_users.user_id)").
			Joins("LEFT JOIN user_groups_users ON user_groups.id = user_groups_users.user_group_id").
			Group("user_groups.id").
			Order("COUNT(user_groups_users.user_id) " + utils.NormalizeSortDirection(listRequestOptions.Sort.Direction))
	}

	response, err = utils.PaginateFilterAndSort(listRequestOptions, query, &groups)
	return groups, response, err
}

func (s *Service) Get(ctx context.Context, id string) (group model.UserGroup, err error) {
	return s.getInternal(ctx, id, s.db)
}

// loadUsers fills the members of a group, which nothing else loads because a group can have thousands of them
func (s *Service) loadUsers(ctx context.Context, group *model.UserGroup) error {
	// A subquery instead of a preload, because a preload lists every ID and SQLite allows only 32,766 variables in a statement
	return s.db.
		WithContext(ctx).
		Where("id IN (SELECT user_id FROM user_groups_users WHERE user_group_id = ?)", group.ID).
		Find(&group.Users).
		Error
}

func (s *Service) getInternal(ctx context.Context, id string, tx *gorm.DB) (group model.UserGroup, err error) {
	err = tx.
		WithContext(ctx).
		Where("id = ?", id).
		Preload("CustomClaims").
		Preload("AllowedClients").
		First(&group).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UserGroup{}, apperror.NotFound("User group")
	}
	return group, err
}

func (s *Service) Delete(ctx context.Context, cfg *appconfig.AppConfigModel, id string, origin auditlogs.Origin) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	var group model.UserGroup
	err := tx.
		WithContext(ctx).
		Where("id = ?", id).
		First(&group).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.NotFound("User group")
	}
	if err != nil {
		return err
	}

	// Disallow deleting the group if it is an LDAP group and LDAP is enabled
	if group.LdapID != nil && cfg.LdapEnabled.IsTrue() {
		return apperror.LdapUserGroupUpdate()
	}

	// Capture the members before the delete, as they may lose access to clients restricted to this group
	// Notifications are best effort and must never block the deletion itself
	var memberIDs []string
	if s.backchannelLogout != nil {
		memberIDs, err = s.memberIDs(ctx, tx, id)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to find group members to notify for back-channel logout", slog.String("groupId", id), slog.Any("error", err))
		}
	}

	err = s.deleteInternal(ctx, group, origin, tx)
	if err != nil {
		return err
	}

	err = tx.Commit().Error
	if err != nil {
		return err
	}

	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	// Tell group-restricted clients that former members can no longer access to end their sessions
	if s.backchannelLogout != nil {
		s.backchannelLogout.NotifyLostGroupAccess(ctx, memberIDs, "")
	}

	return nil
}

// deleteInternal deletes a user group within an existing transaction
func (s *Service) deleteInternal(ctx context.Context, group model.UserGroup, origin auditlogs.Origin, tx *gorm.DB) error {
	err := tx.WithContext(ctx).Delete(&group).Error
	if err != nil {
		return err
	}
	s.auditLog.Record(ctx, auditlogs.EventGroupDeleted, origin, "", auditlogs.Data{"groupID": group.ID, "groupName": group.FriendlyName}, tx)
	return nil
}

// memberIDs returns the IDs of the users that are currently members of the group
func (s *Service) memberIDs(ctx context.Context, tx *gorm.DB, groupID string) ([]string, error) {
	var userIDs []string
	err := tx.
		WithContext(ctx).
		Table("user_groups_users").
		Where("user_group_id = ?", groupID).
		Pluck("user_id", &userIDs).
		Error
	if err != nil {
		return nil, err
	}
	return userIDs, nil
}

// knownUserIDs returns the given IDs that belong to a user, each once and as the database spells it
func (s *Service) knownUserIDs(ctx context.Context, tx *gorm.DB, userIDs []string) ([]string, error) {
	var knownIDs []string
	for chunk := range slices.Chunk(userIDs, 1000) {
		var ids []string
		err := tx.
			WithContext(ctx).
			Model(&model.User{}).
			Where("id IN ?", chunk).
			Pluck("id", &ids).
			Error
		if err != nil {
			return nil, err
		}
		knownIDs = append(knownIDs, ids...)
	}
	slices.Sort(knownIDs)
	return slices.Compact(knownIDs), nil
}

func (s *Service) Create(ctx context.Context, input dto.UserGroupCreateDto, origin auditlogs.Origin) (group model.UserGroup, err error) {
	group, err = s.createInternal(ctx, input, origin, s.db)
	if err != nil {
		return model.UserGroup{}, err
	}
	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	return group, nil
}

// createInternal creates a user group within an existing transaction
func (s *Service) createInternal(ctx context.Context, input dto.UserGroupCreateDto, origin auditlogs.Origin, tx *gorm.DB) (model.UserGroup, error) {
	group := model.UserGroup{
		FriendlyName: input.FriendlyName,
		Name:         input.Name,
		Notes:        input.Notes,
	}

	if input.LdapID != "" {
		group.LdapID = &input.LdapID
	}

	err := tx.
		WithContext(ctx).
		Preload("Users").
		Create(&group).
		Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.UserGroup{}, apperror.AlreadyInUse("name")
	} else if err != nil {
		return model.UserGroup{}, err
	}
	s.auditLog.Record(ctx, auditlogs.EventGroupCreated, origin, "", auditlogs.Data{"groupID": group.ID, "groupName": group.FriendlyName}, tx)

	return group, nil
}

func (s *Service) Update(ctx context.Context, cfg *appconfig.AppConfigModel, id string, update dto.Update[dto.UserGroupCreateDto], origin auditlogs.Origin) (group model.UserGroup, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Lock the group and compute the update from it, so a PATCH merges onto the state it saves over
	err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&group).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UserGroup{}, apperror.NotFound("User group")
	} else if err != nil {
		return model.UserGroup{}, err
	}
	input, err := update(group)
	if err != nil {
		return model.UserGroup{}, err
	}

	group, err = s.updateInternal(ctx, id, input, false, origin, tx, cfg)
	if err != nil {
		return model.UserGroup{}, err
	}

	err = tx.Commit().Error
	if err != nil {
		return model.UserGroup{}, err
	}
	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	return group, nil
}

func (s *Service) updateInternal(ctx context.Context, id string, input dto.UserGroupCreateDto, isLdapSync bool, origin auditlogs.Origin, tx *gorm.DB, cfg *appconfig.AppConfigModel) (group model.UserGroup, err error) {
	group, err = s.getInternal(ctx, id, tx)
	if err != nil {
		return model.UserGroup{}, err
	}

	// Disallow updating the group if it is an LDAP group and LDAP is enabled
	if !isLdapSync && group.LdapID != nil {
		if cfg.LdapEnabled.IsTrue() {
			return model.UserGroup{}, apperror.LdapUserGroupUpdate()
		}
	}

	// The other entries name a group as it was called at the time, so a rename is recorded with both names to keep them traceable
	var changes []string
	if group.Name != input.Name {
		changes = append(changes, fmt.Sprintf("name: %s → %s", group.Name, input.Name))
	}
	if group.FriendlyName != input.FriendlyName {
		changes = append(changes, fmt.Sprintf("friendlyName: %s → %s", group.FriendlyName, input.FriendlyName))
	}

	group.Name = input.Name
	group.FriendlyName = input.FriendlyName

	// LDAP doesn't know about notes, so a sync keeps the ones admins wrote
	if !isLdapSync {
		group.Notes = input.Notes
	}
	group.UpdatedAt = new(datatype.DateTime(time.Now()))

	err = tx.
		WithContext(ctx).
		Omit(clause.Associations).
		Save(&group).
		Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return model.UserGroup{}, apperror.AlreadyInUse("name")
	} else if err != nil {
		return model.UserGroup{}, err
	}
	if len(changes) > 0 {
		s.auditLog.Record(ctx, auditlogs.EventGroupUpdated, origin, "", auditlogs.Data{"groupID": group.ID, "groupName": group.FriendlyName, "changes": strings.Join(changes, ", ")}, tx)
	}

	return group, nil
}

// AddUsers adds users to a group and keeps its other members
// An ID without a user is rejected, because the caller would otherwise believe that everyone was added
func (s *Service) AddUsers(ctx context.Context, id string, userIDs []string, origin auditlogs.Origin) error {
	knownIDs, err := s.knownUserIDs(ctx, s.db, userIDs)
	if err != nil {
		return err
	}
	// Postgres also finds an ID in uppercase
	unknownIDs, _ := utils.Changes(knownIDs, userIDs, strings.ToLower)
	if len(unknownIDs) > 0 {
		return apperror.InvalidField("userIds", "not_found", "contains IDs without a user: "+strings.Join(unknownIDs, ", "))
	}

	return s.ChangeUsers(ctx, id, func(memberIDs []string) ([]string, error) { return append(memberIDs, userIDs...), nil }, origin)
}

// RemoveUser removes a user from a group and keeps its other members, where someone who isn't a member needs no change
func (s *Service) RemoveUser(ctx context.Context, id string, userID string, origin auditlogs.Origin) error {
	// The members are compared to the ID as the database spells it
	knownIDs, err := s.knownUserIDs(ctx, s.db, []string{userID})
	if err != nil {
		return err
	}

	return s.ChangeUsers(ctx, id, func(memberIDs []string) ([]string, error) {
		return slices.DeleteFunc(memberIDs, func(memberID string) bool { return slices.Contains(knownIDs, memberID) }), nil
	}, origin)
}

// replaceMembers is a change for ChangeUsers that makes the given users the only members
func replaceMembers(userIDs []string) func([]string) ([]string, error) {
	return func([]string) ([]string, error) { return userIDs, nil }
}

// ChangeUsers applies a change to the current members of a group in the transaction that saves them, so concurrent changes can't undo each other
func (s *Service) ChangeUsers(ctx context.Context, id string, change func(memberIDs []string) ([]string, error), origin auditlogs.Origin) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Lock the group so concurrent member changes on Postgres wait for each other instead of starting from the same members
	// SQLite needs no lock, because its transactions start as immediate and already run one after the other
	var group model.UserGroup
	err := tx.
		WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&group, "id = ?", id).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.NotFound("User group")
	} else if err != nil {
		return err
	}

	added, removed, err := s.changeUsersInternal(ctx, group, change, origin, tx)
	if err != nil {
		return err
	}

	// Adding an admin lets the group's clients act for them, which needs admin access when one of the clients may use Pocket ID's own API
	for chunk := range slices.Chunk(added, 1000) {
		err = s.pocketIDClients.RequireAdminAccessForNewMembers(ctx, tx, origin.Principal, []string{id}, chunk)
		if err != nil {
			return err
		}
	}

	err = tx.Commit().Error
	if err != nil {
		return err
	}
	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	// Removed members may lose access to clients restricted to this group, so tell those clients to end their sessions
	if s.backchannelLogout != nil {
		for chunk := range slices.Chunk(removed, 1000) {
			s.backchannelLogout.NotifyLostGroupAccess(ctx, chunk, "")
		}
	}

	return nil
}

// groupMember is a row of the join table between groups and users
type groupMember struct {
	UserGroupID string
	UserID      string
}

func (groupMember) TableName() string { return "user_groups_users" }

// changeUsersInternal applies a change to the members of a user group within an existing transaction and returns who was added and removed
func (s *Service) changeUsersInternal(ctx context.Context, group model.UserGroup, change func(memberIDs []string) ([]string, error), origin auditlogs.Origin, tx *gorm.DB) (added, removed []string, err error) {
	memberIDs, err := s.memberIDs(ctx, tx, group.ID)
	if err != nil {
		return nil, nil, err
	}
	requestedIDs, err := change(slices.Clone(memberIDs))
	if err != nil {
		return nil, nil, err
	}

	// Only new IDs are looked up, which leaves out those without a user
	// Postgres also accepts other spellings of an ID, so a new one can turn out to be a current member
	sameID := func(userID string) string { return userID }
	newIDs, removed := utils.Changes(memberIDs, requestedIDs, sameID)
	knownIDs, err := s.knownUserIDs(ctx, tx, newIDs)
	if err != nil {
		return nil, nil, err
	}
	added, _ = utils.Changes(memberIDs, knownIDs, sameID)
	_, removed = utils.Changes(removed, knownIDs, sameID)

	// Write only what changed, in batches that stay below the variable limits of SQLite and Postgres
	members := make([]groupMember, len(added))
	for i, userID := range added {
		members[i] = groupMember{UserGroupID: group.ID, UserID: userID}
	}
	err = tx.WithContext(ctx).CreateInBatches(members, 1000).Error
	if err != nil {
		return nil, nil, err
	}
	for chunk := range slices.Chunk(removed, 1000) {
		err = tx.
			WithContext(ctx).
			Where("user_group_id = ? AND user_id IN ?", group.ID, chunk).
			Delete(&groupMember{}).
			Error
		if err != nil {
			return nil, nil, err
		}
	}

	for _, userID := range added {
		s.auditLog.Record(ctx, auditlogs.EventGroupMemberAdded, origin, userID, auditlogs.Data{"groupID": group.ID, "groupName": group.FriendlyName}, tx)
	}
	for _, userID := range removed {
		s.auditLog.Record(ctx, auditlogs.EventGroupMemberRemoved, origin, userID, auditlogs.Data{"groupID": group.ID, "groupName": group.FriendlyName}, tx)
	}

	err = tx.
		WithContext(ctx).
		Model(&group).
		Update("updated_at", datatype.DateTime(time.Now())).
		Error
	if err != nil {
		return nil, nil, err
	}

	return added, removed, nil
}

// FillMemberCounts sets the member count of each group with one query
func (s *Service) FillMemberCounts(ctx context.Context, groups []dto.UserGroupMinimalDto) error {
	if len(groups) == 0 {
		return nil
	}

	ids := make([]string, len(groups))
	for i, group := range groups {
		ids[i] = group.ID
	}

	var rows []struct {
		UserGroupID string
		Count       int64
	}
	err := s.db.
		WithContext(ctx).
		Table("user_groups_users").
		Select("user_group_id, COUNT(*) AS count").
		Where("user_group_id IN ?", ids).
		Group("user_group_id").
		Scan(&rows).
		Error
	if err != nil {
		return err
	}

	// Groups without members have no row and keep a count of zero
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.UserGroupID] = row.Count
	}
	for i := range groups {
		groups[i].UserCount = counts[groups[i].ID]
	}
	return nil
}

func (s *Service) UpdateAllowedClient(ctx context.Context, id string, input dto.UserGroupUpdateAllowedClientsDto, origin auditlogs.Origin) (group model.UserGroup, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Lock the requested and the current clients of the group before reading the group
	// Every other change of which groups may use a client locks it as well, so this one sees the outcome instead of undoing it unnoticed
	// Locking in the order of the IDs prevents deadlocks between concurrent requests
	var clients []model.Client
	err = tx.
		WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN (?) OR id IN (SELECT client_id FROM clients_allowed_user_groups WHERE user_group_id = ?)", input.ClientIDs, id).
		Order("id").
		Find(&clients).
		Error
	if err != nil {
		return model.UserGroup{}, err
	}
	clients = slices.DeleteFunc(clients, func(client model.Client) bool { return !slices.Contains(input.ClientIDs, client.ID) })

	group, err = s.getInternal(ctx, id, tx)
	if err != nil {
		return model.UserGroup{}, err
	}

	// Dropping a client from the group's allowed list revokes access for the members that reach it through this group only
	// Clients that are not group restricted are reachable either way, so they are left out
	var removedClientIDs []string
	if s.backchannelLogout != nil {
		for _, client := range group.AllowedClients {
			if client.IsGroupRestricted && !slices.Contains(input.ClientIDs, client.ID) {
				removedClientIDs = append(removedClientIDs, client.ID)
			}
		}
	}

	// Replace the current clients with the new set of clients
	previousClients := group.AllowedClients
	err = tx.
		WithContext(ctx).
		Model(&group).
		Omit("AllowedClients.*").
		Association("AllowedClients").
		Replace(clients)
	if err != nil {
		return model.UserGroup{}, err
	}

	added, removed := utils.Changes(previousClients, clients, func(client model.Client) string { return client.ID })

	// Changing which groups may use a client is a change to that client, which needs admin access when it may use Pocket ID's own API
	changedClientIDs := make([]string, 0, len(added)+len(removed))
	for _, client := range slices.Concat(added, removed) {
		changedClientIDs = append(changedClientIDs, client.ID)
	}
	err = s.pocketIDClients.RequireAdminAccessForClients(ctx, tx, origin.Principal, changedClientIDs...)
	if err != nil {
		return model.UserGroup{}, err
	}

	for _, client := range added {
		s.auditLog.Record(ctx, auditlogs.EventClientGroupAdded, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name, "groupID": group.ID, "groupName": group.FriendlyName}, tx)
	}
	for _, client := range removed {
		s.auditLog.Record(ctx, auditlogs.EventClientGroupRemoved, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name, "groupID": group.ID, "groupName": group.FriendlyName}, tx)
	}

	err = tx.Commit().Error
	if err != nil {
		return model.UserGroup{}, err
	}

	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	// Tell the clients that lost this group that the members who can no longer reach them should be signed out
	for _, clientID := range removedClientIDs {
		s.backchannelLogout.NotifyLostGroupAccess(ctx, nil, clientID)
	}

	return group, nil
}
