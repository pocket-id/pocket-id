package ldapsync

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/go-ldap/ldap/v3"
	"github.com/go-playground/validator/v10"
	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/i18n"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// Service performs the actual LDAP synchronization
// It is deliberately free of any actor concern: the sync actor only decides when a sync runs, while the reconciliation logic lives here and is called directly by the manual "sync now" endpoint too
type Service struct {
	db                *gorm.DB
	httpClient        *http.Client
	users             UserSyncer
	groups            GroupSyncer
	scimSync          ScimSyncScheduler
	backchannelLogout BackchannelLogoutNotifier
	sessions          SessionTerminator
	fileStorage       storage.FileStorage
	clientFactory     func(dbConfig *appconfig.AppConfigModel) (ldapClient, error)
}

type savePicture struct {
	userID   string
	username string
	picture  string
}

type ldapDesiredUser struct {
	ldapID     string
	input      dto.UserCreateDto
	picture    string
	attributes model.LDAPAttributes
}

type ldapDesiredGroup struct {
	ldapID        string
	input         dto.UserGroupCreateDto
	memberLdapIDs []string
}

// ldapUserIndex maps a user's DN and username in LDAP to its LDAP ID, for resolving group members
type ldapUserIndex struct {
	byDN       map[string]string
	byUsername map[string]string
}

type ldapDesiredState struct {
	users    []ldapDesiredUser
	userIDs  map[string]struct{}
	groups   []ldapDesiredGroup
	groupIDs map[string]struct{}
}

type ldapClient interface {
	Search(searchRequest *ldap.SearchRequest) (*ldap.SearchResult, error)
	Close() error
}

func newService(deps Dependencies) *Service {
	service := &Service{
		db:                deps.DB,
		httpClient:        deps.HTTPClient,
		users:             deps.Users,
		groups:            deps.Groups,
		scimSync:          deps.ScimSync,
		backchannelLogout: deps.BackchannelLogout,
		sessions:          deps.Sessions,
		fileStorage:       deps.FileStorage,
	}

	service.clientFactory = service.createClient
	return service
}

func (s *Service) createClient(dbConfig *appconfig.AppConfigModel) (ldapClient, error) {
	if !dbConfig.LdapEnabled.IsTrue() {
		return nil, apperror.LdapDisabled()
	}

	// Setup LDAP connection
	client, err := ldap.DialURL(dbConfig.LdapUrl.String(), ldap.DialWithTLSConfig(&tls.Config{
		InsecureSkipVerify: dbConfig.LdapSkipCertVerify.IsTrue(), //nolint:gosec
	}))
	if err != nil {
		return nil, fmt.Errorf("failed to connect to LDAP: %w", err)
	}

	// Without a timeout, a server that stops answering would block every later sync, and a large directory still needs minutes for a single search
	client.SetTimeout(5 * time.Minute)

	// Bind as service account
	err = client.Bind(dbConfig.LdapBindDn.String(), dbConfig.LdapBindPassword.String())
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("failed to bind to LDAP: %w", err)
	}
	return client, nil
}

// SyncAll synchronizes LDAP using the provided application configuration
func (s *Service) SyncAll(ctx context.Context, dbConfig *appconfig.AppConfigModel) error {
	// Setup LDAP connection
	client, err := s.clientFactory(dbConfig)
	if err != nil {
		return fmt.Errorf("failed to create LDAP client: %w", err)
	}
	defer client.Close()

	// First, we fetch all users and group from LDAP, which is our "desired state"
	desiredState, err := s.fetchDesiredState(ctx, client, dbConfig)
	if err != nil {
		return fmt.Errorf("failed to fetch LDAP state: %w", err)
	}

	// Start a transaction
	tx := s.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return fmt.Errorf("failed to begin database transaction: %w", tx.Error)
	}
	defer tx.Rollback()

	// Decide who is an admin before the users are saved
	err = s.applyAdminGroupMembership(ctx, tx, desiredState, dbConfig)
	if err != nil {
		return fmt.Errorf("failed to determine the admins: %w", err)
	}

	// Reconcile users
	savePictures, deleteFiles, endSessions, usersChanged, err := s.reconcileUsers(ctx, tx, desiredState.users, desiredState.userIDs, dbConfig)
	if err != nil {
		return fmt.Errorf("failed to sync users: %w", err)
	}

	// Reconcile groups
	usersRemovedFromGroups, groupsChanged, err := s.reconcileGroups(ctx, tx, desiredState.groups, desiredState.groupIDs, dbConfig)
	if err != nil {
		return fmt.Errorf("failed to sync groups: %w", err)
	}

	// Commit the changes
	err = tx.Commit().Error
	if err != nil {
		return fmt.Errorf("failed to commit changes to database: %w", err)
	}

	// Schedule downstream SCIM reconciliation only after the LDAP transaction releases its database locks
	// A sync that changed nothing leaves it to the recurring SCIM sync
	if s.scimSync != nil && (usersChanged || groupsChanged) {
		s.scimSync.ScheduleSync(ctx)
	}

	// End the sessions of users the sync deprovisioned or removed from a group, now that the transaction has committed
	endSessions()
	if s.backchannelLogout != nil {
		s.backchannelLogout.NotifyLostGroupAccess(ctx, usersRemovedFromGroups, "")
	}

	// Now that we've committed the transaction, we can perform operations on the storage layer
	// First, save all new pictures
	for _, sp := range savePictures {
		err = s.saveProfilePicture(ctx, sp.userID, sp.picture)
		if err != nil {
			// This is not a fatal error
			slog.Warn("Error saving profile picture for LDAP user", slog.String("username", sp.username), slog.Any("error", err))
		}
	}

	// Delete all old files
	for _, path := range deleteFiles {
		err = s.fileStorage.Delete(ctx, path)
		if err != nil {
			// This is not a fatal error
			slog.Error("Failed to delete file after LDAP sync", slog.String("path", path), slog.Any("error", err))
		}
	}

	return nil
}

func (s *Service) fetchDesiredState(ctx context.Context, client ldapClient, dbConfig *appconfig.AppConfigModel) (ldapDesiredState, error) {
	// Fetch users first so we can use their DNs when resolving group members
	users, userIDs, userIndex, err := s.fetchUsersFromLDAP(client, dbConfig)
	if err != nil {
		return ldapDesiredState{}, err
	}

	// Then fetch groups to complete the desired LDAP state snapshot
	groups, groupIDs, err := s.fetchGroupsFromLDAP(ctx, client, userIndex, dbConfig)
	if err != nil {
		return ldapDesiredState{}, err
	}

	return ldapDesiredState{
		users:    users,
		userIDs:  userIDs,
		groups:   groups,
		groupIDs: groupIDs,
	}, nil
}

// applyAdminGroupMembership makes the members of the configured admin group admins
// It intentionally uses the configured group member attribute rather than relying on a user-side reverse-membership attribute such as memberOf
func (s *Service) applyAdminGroupMembership(ctx context.Context, tx *gorm.DB, desiredState ldapDesiredState, dbConfig *appconfig.AppConfigModel) error {
	adminGroupName := dbConfig.LdapAdminGroupName.String()
	if adminGroupName == "" {
		return nil
	}

	var adminGroups []ldapDesiredGroup
	for _, group := range desiredState.groups {
		if group.input.Name == adminGroupName {
			adminGroups = append(adminGroups, group)
		}
	}

	// A group name is only unique within its OU, so whoever may create groups in one OU could add a second admin group
	// Only the group that already holds the name in Pocket ID counts then
	if len(adminGroups) > 1 {
		slog.WarnContext(ctx, "Several LDAP groups have the name of the admin group", slog.String("name", adminGroupName))

		_, storedGroups, err := s.loadLDAPGroupsInDB(ctx, tx)
		if err != nil {
			return fmt.Errorf("failed to fetch groups from database: %w", err)
		}
		adminGroups = slices.DeleteFunc(adminGroups, func(group ldapDesiredGroup) bool {
			return storedGroups[group.ldapID].Name != adminGroupName
		})

		// If that doesn't single out one group, nobody gains or loses admin access until the name is unique again
		// None of the groups may take the name either, as the next sync would then trust it
		if len(adminGroups) != 1 {
			_, storedUsers, err := s.loadLDAPUsersInDB(ctx, tx)
			if err != nil {
				return fmt.Errorf("failed to fetch users from database: %w", err)
			}
			for i, user := range desiredState.users {
				desiredState.users[i].input.IsAdmin = storedUsers[user.ldapID].IsAdmin
			}
			for i, group := range desiredState.groups {
				if group.input.Name == adminGroupName {
					desiredState.groups[i].input.Name = ""
				}
			}
			return nil
		}
	}

	// Make exactly the members of the admin group admins
	adminLdapIDs := make(map[string]struct{})
	for _, group := range adminGroups {
		for _, ldapID := range group.memberLdapIDs {
			adminLdapIDs[ldapID] = struct{}{}
		}
	}
	for i, user := range desiredState.users {
		_, desiredState.users[i].input.IsAdmin = adminLdapIDs[user.ldapID]
	}
	return nil
}

func (s *Service) fetchGroupsFromLDAP(ctx context.Context, client ldapClient, userIndex ldapUserIndex, dbConfig *appconfig.AppConfigModel) (desiredGroups []ldapDesiredGroup, ldapGroupIDs map[string]struct{}, err error) {
	// Query LDAP for all groups we want to manage
	searchAttrs := []string{
		dbConfig.LdapAttributeGroupName.String(),
		dbConfig.LdapAttributeGroupUniqueIdentifier.String(),
		dbConfig.LdapAttributeGroupMember.String(),
	}

	searchReq := ldap.NewSearchRequest(
		dbConfig.LdapBase.String(),
		ldap.ScopeWholeSubtree,
		0, 0, 0, false,
		dbConfig.LdapUserGroupSearchFilter.String(),
		searchAttrs,
		[]ldap.Control{},
	)
	result, err := client.Search(searchReq)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to query LDAP groups: %w", err)
	}

	// Build the in-memory desired state for groups
	ldapGroupIDs = make(map[string]struct{}, len(result.Entries))
	desiredGroups = make([]ldapDesiredGroup, 0, len(result.Entries))

	for _, value := range result.Entries {
		ldapID := convertLdapIdToString(value.GetAttributeValue(dbConfig.LdapAttributeGroupUniqueIdentifier.String()))

		// Skip groups without a valid LDAP ID
		if ldapID == "" {
			slog.Warn("Skipping LDAP group without a valid unique identifier", slog.String("attribute", dbConfig.LdapAttributeGroupUniqueIdentifier.String()))
			continue
		}

		ldapGroupIDs[ldapID] = struct{}{}

		// Get group members and add to the correct Group
		groupMembers := value.GetAttributeValues(dbConfig.LdapAttributeGroupMember.String())
		memberLdapIDs := make([]string, 0, len(groupMembers))
		for _, member := range groupMembers {
			// Members are matched by LDAP ID, as a username can be taken by another account or fall back to its stored value
			memberLdapID, exists := userIndex.byDN[normalizeLDAPDN(member)]
			if !exists {
				// posixGroup and similar store bare usernames instead of DNs
				// A DN that is unknown here belongs to an entry outside the user filter, whose username may be the one of an unrelated synced user
				_, err = ldap.ParseDN(member)
				if err != nil {
					memberLdapID = userIndex.byUsername[norm.NFC.String(member)]
				}
			}
			if memberLdapID == "" {
				continue
			}

			memberLdapIDs = append(memberLdapIDs, memberLdapID)
		}

		syncGroup := dto.UserGroupCreateDto{
			Name:         value.GetAttributeValue(dbConfig.LdapAttributeGroupName.String()),
			FriendlyName: value.GetAttributeValue(dbConfig.LdapAttributeGroupName.String()),
			LdapID:       ldapID,
		}
		dto.Normalize(&syncGroup)

		err = syncGroup.Validate()
		if err != nil {
			slog.WarnContext(ctx, "LDAP user group object is not valid", slog.Any("error", err))
			// Without a name, only the members of a group that is already stored are synced
			syncGroup.Name = ""
		}

		desiredGroups = append(desiredGroups, ldapDesiredGroup{
			ldapID:        ldapID,
			input:         syncGroup,
			memberLdapIDs: memberLdapIDs,
		})
	}

	return desiredGroups, ldapGroupIDs, nil
}

// selectedClaimAttributes excludes binary data and values whose meaning would depend on directory ordering
func selectedClaimAttributes(entry *ldap.Entry, names []string) model.LDAPAttributes {
	var attrs model.LDAPAttributes
	for _, name := range names {
		values := entry.GetEqualFoldAttributeValues(name)
		if len(values) != 1 || !model.ValidLDAPClaimValue(values[0]) {
			continue
		}
		if attrs == nil {
			attrs = make(model.LDAPAttributes)
		}
		attrs[strings.ToLower(name)] = values[0]
	}
	return attrs
}

func (s *Service) fetchUsersFromLDAP(client ldapClient, dbConfig *appconfig.AppConfigModel) (desiredUsers []ldapDesiredUser, ldapUserIDs map[string]struct{}, userIndex ldapUserIndex, err error) {
	// Query LDAP for all users we want to manage
	searchAttrs := []string{
		"sn",
		"cn",
		dbConfig.LdapAttributeUserUniqueIdentifier.String(),
		dbConfig.LdapAttributeUserUsername.String(),
		dbConfig.LdapAttributeUserEmail.String(),
		dbConfig.LdapAttributeUserFirstName.String(),
		dbConfig.LdapAttributeUserLastName.String(),
		dbConfig.LdapAttributeUserDisplayName.String(),
		dbConfig.LdapAttributeUserLanguage.String(),
	}
	// Pictures can make up most of the response, so they are only requested when the sync saves them
	if !dbConfig.LdapAllowProfilePictureOverride.IsTrue() {
		searchAttrs = append(searchAttrs, dbConfig.LdapAttributeUserProfilePicture.String())
	}

	// Keep the original spelling of profile mappings when they double as claim attributes
	claimNames, err := model.ParseLDAPClaimAttributes(dbConfig.LdapClaimAttributes.String())
	if err != nil {
		return nil, nil, ldapUserIndex{}, err
	}
	for _, name := range claimNames {
		if !slices.ContainsFunc(searchAttrs, func(attr string) bool { return strings.EqualFold(attr, name) }) {
			searchAttrs = append(searchAttrs, name)
		}
	}

	// Filters must start and finish with ()!
	searchReq := ldap.NewSearchRequest(
		dbConfig.LdapBase.String(),
		ldap.ScopeWholeSubtree,
		0, 0, 0, false,
		dbConfig.LdapUserSearchFilter.String(),
		searchAttrs,
		[]ldap.Control{},
	)

	result, err := client.Search(searchReq)
	if err != nil {
		return nil, nil, ldapUserIndex{}, fmt.Errorf("failed to query LDAP users: %w", err)
	}

	// Build the in-memory desired state for users and the lookups for group membership resolution
	ldapUserIDs = make(map[string]struct{}, len(result.Entries))
	userIndex = ldapUserIndex{
		byDN:       make(map[string]string, len(result.Entries)),
		byUsername: make(map[string]string, len(result.Entries)),
	}
	desiredUsers = make([]ldapDesiredUser, 0, len(result.Entries))

	for _, value := range result.Entries {
		ldapID := convertLdapIdToString(value.GetAttributeValue(dbConfig.LdapAttributeUserUniqueIdentifier.String()))

		// Skip users without a valid LDAP ID
		if ldapID == "" {
			slog.Warn("Skipping LDAP user without a valid unique identifier", slog.String("attribute", dbConfig.LdapAttributeUserUniqueIdentifier.String()))
			continue
		}

		ldapUserIDs[ldapID] = struct{}{}

		if normalizedDN := normalizeLDAPDN(value.DN); normalizedDN != "" {
			userIndex.byDN[normalizedDN] = ldapID
		}

		// A username that several LDAP users share maps to none of them, so a group member given by that username can't be attributed to the wrong user
		username := norm.NFC.String(value.GetAttributeValue(dbConfig.LdapAttributeUserUsername.String()))
		if existing, exists := userIndex.byUsername[username]; exists && existing != ldapID {
			userIndex.byUsername[username] = ""
		} else if username != "" {
			userIndex.byUsername[username] = ldapID
		}

		newUser := dto.UserCreateDto{
			Username:      value.GetAttributeValue(dbConfig.LdapAttributeUserUsername.String()),
			Email:         utils.PtrOrNil(value.GetAttributeValue(dbConfig.LdapAttributeUserEmail.String())),
			EmailVerified: true,
			FirstName:     value.GetAttributeValue(dbConfig.LdapAttributeUserFirstName.String()),
			LastName:      value.GetAttributeValue(dbConfig.LdapAttributeUserLastName.String()),
			DisplayName:   value.GetAttributeValue(dbConfig.LdapAttributeUserDisplayName.String()),
			Locale:        i18n.Match(value.GetAttributeValue(dbConfig.LdapAttributeUserLanguage.String())),
			// Admin status is computed after groups are loaded so it can use the
			// configured group member attribute instead of a hard-coded memberOf.
			IsAdmin: false,
			LdapID:  ldapID,
		}

		if newUser.DisplayName == "" {
			newUser.DisplayName = strings.TrimSpace(newUser.FirstName + " " + newUser.LastName)
		}

		dto.Normalize(&newUser)

		desiredUsers = append(desiredUsers, ldapDesiredUser{
			ldapID:     ldapID,
			input:      newUser,
			picture:    value.GetAttributeValue(dbConfig.LdapAttributeUserProfilePicture.String()),
			attributes: selectedClaimAttributes(value, claimNames),
		})
	}

	return desiredUsers, ldapUserIDs, userIndex, nil
}

// reconcileGroups returns the IDs of the users this sync removed from a group, which may cost them access to clients restricted to it, and whether it changed any group
func (s *Service) reconcileGroups(ctx context.Context, tx *gorm.DB, desiredGroups []ldapDesiredGroup, ldapGroupIDs map[string]struct{}, dbConfig *appconfig.AppConfigModel) (removedUserIDs []string, changed bool, err error) {
	// Load the current LDAP-managed state from the database
	ldapGroupsInDB, ldapGroupsByID, err := s.loadLDAPGroupsInDB(ctx, tx)
	if err != nil {
		return nil, false, fmt.Errorf("failed to fetch groups from database: %w", err)
	}

	_, ldapUsersByID, err := s.loadLDAPUsersInDB(ctx, tx)
	if err != nil {
		return nil, false, fmt.Errorf("failed to fetch users from database: %w", err)
	}

	// Load the memberships all at once, so only the groups whose members changed are saved
	membersByGroup, err := s.loadGroupMembers(ctx, tx, ldapGroupsInDB)
	if err != nil {
		return nil, false, fmt.Errorf("failed to fetch group members from database: %w", err)
	}
	removedMembers := map[string]struct{}{}

	// Delete groups that are no longer present in LDAP first, so a group re-created in LDAP under the same name can take over the name
	for _, group := range ldapGroupsInDB {
		if group.LdapID == nil {
			continue
		}

		if _, exists := ldapGroupIDs[*group.LdapID]; exists {
			continue
		}

		err = s.groups.DeleteInternal(ctx, group, tx)
		if err != nil {
			return nil, false, fmt.Errorf("failed to delete group '%s': %w", group.Name, err)
		}

		changed = true
		slog.Info("Deleted group", slog.String("group", group.Name))

		// Deleting the group removes every member from it
		for _, memberID := range membersByGroup[group.ID] {
			removedMembers[memberID] = struct{}{}
		}
	}

	// Apply creates and updates to match the desired LDAP group state
	for _, desiredGroup := range desiredGroups {
		// Keep the stored name if another group already uses the new one, or skip a group that has none yet
		// Checking up front keeps the transaction usable, as Postgres aborts it on a unique constraint violation
		var nameHolderIDs []string
		err = tx.WithContext(ctx).Model(&model.UserGroup{}).Where("name = ?", desiredGroup.input.Name).Pluck("id", &nameHolderIDs).Error
		if err != nil {
			return nil, false, fmt.Errorf("failed to check the name of group '%s': %w", desiredGroup.input.Name, err)
		}
		storedGroup := ldapGroupsByID[desiredGroup.ldapID]
		if len(nameHolderIDs) > 0 && nameHolderIDs[0] != storedGroup.ID {
			slog.WarnContext(ctx, "The name of an LDAP group is already used by another group", slog.String("name", desiredGroup.input.Name), slog.String("ldapID", desiredGroup.ldapID))
			if storedGroup.ID == "" {
				continue
			}
			desiredGroup.input.Name = storedGroup.Name
			desiredGroup.input.FriendlyName = storedGroup.FriendlyName
		}

		memberUserIDs := make([]string, 0, len(desiredGroup.memberLdapIDs))
		for _, ldapID := range desiredGroup.memberLdapIDs {
			databaseUser, exists := ldapUsersByID[ldapID]
			if !exists {
				// The user was skipped during user sync, so we ignore it
				continue
			}

			memberUserIDs = append(memberUserIDs, databaseUser.ID)
		}

		databaseGroup := ldapGroupsByID[desiredGroup.ldapID]
		if databaseGroup.ID == "" {
			if desiredGroup.input.Name == "" {
				continue
			}

			newGroup, err := s.groups.CreateInternal(ctx, desiredGroup.input, tx)
			if err != nil {
				return nil, false, fmt.Errorf("failed to create group '%s': %w", desiredGroup.input.Name, err)
			}
			changed = true
			ldapGroupsByID[desiredGroup.ldapID] = newGroup

			databaseGroup = newGroup
		} else if desiredGroup.input.Name != "" && (desiredGroup.input.Name != databaseGroup.Name || desiredGroup.input.FriendlyName != databaseGroup.FriendlyName) {
			// Keep the map current, as a later entry with the same LDAP ID is compared to the values saved here
			ldapGroupsByID[desiredGroup.ldapID], err = s.groups.UpdateInternal(ctx, dbConfig, databaseGroup.ID, desiredGroup.input, true, tx)
			if err != nil {
				return nil, false, fmt.Errorf("failed to update group '%s': %w", desiredGroup.input.Name, err)
			}
			changed = true
		}

		// Saving the members loads and locks a lot for a large group, so it's left out when they are the same
		added, removed := utils.Changes(membersByGroup[databaseGroup.ID], memberUserIDs, func(userID string) string { return userID })
		if len(added) == 0 && len(removed) == 0 {
			continue
		}
		err = s.groups.UpdateUsersInternal(ctx, ldapGroupsByID[desiredGroup.ldapID], memberUserIDs, tx)
		if err != nil {
			return nil, false, fmt.Errorf("failed to sync users for group '%s': %w", desiredGroup.input.Name, err)
		}
		changed = true
		membersByGroup[databaseGroup.ID] = memberUserIDs

		for _, memberID := range removed {
			removedMembers[memberID] = struct{}{}
		}
	}

	return slices.Collect(maps.Keys(removedMembers)), changed, nil
}

// loadGroupMembers returns the IDs of the users that are currently members of the given groups, indexed by group ID
func (s *Service) loadGroupMembers(ctx context.Context, tx *gorm.DB, groups []model.UserGroup) (map[string][]string, error) {
	if len(groups) == 0 {
		return map[string][]string{}, nil
	}

	groupIDs := make([]string, len(groups))
	for i, group := range groups {
		groupIDs[i] = group.ID
	}

	var memberships []struct {
		UserGroupID string
		UserID      string
	}
	err := tx.
		WithContext(ctx).
		Table("user_groups_users").
		Select("user_group_id", "user_id").
		Where("user_group_id IN (?)", groupIDs).
		Find(&memberships).
		Error
	if err != nil {
		return nil, err
	}

	membersByGroup := make(map[string][]string, len(groups))
	for _, membership := range memberships {
		membersByGroup[membership.UserGroupID] = append(membersByGroup[membership.UserGroupID], membership.UserID)
	}
	return membersByGroup, nil
}

//nolint:gocognit
func (s *Service) reconcileUsers(ctx context.Context, tx *gorm.DB, desiredUsers []ldapDesiredUser, ldapUserIDs map[string]struct{}, dbConfig *appconfig.AppConfigModel) (savePictures []savePicture, deleteFiles []string, endSessions func(), changed bool, err error) {
	notifyLogout := func() {}

	// Load the current LDAP-managed state from the database
	ldapUsersInDB, ldapUsersByID, err := s.loadLDAPUsersInDB(ctx, tx)
	if err != nil {
		return nil, nil, nil, false, fmt.Errorf("failed to fetch users from database: %w", err)
	}

	// Apply creates and updates to match the desired LDAP user state
	savePictures = make([]savePicture, 0, len(desiredUsers))
	snapshots := make(map[string]model.LDAPAttributes)

	for _, desiredUser := range desiredUsers {
		databaseUser := ldapUsersByID[desiredUser.ldapID]

		// Keep the stored value of each attribute the database would reject, so one bad attribute doesn't stop the rest of the user, including the admin flag, from syncing
		input, err := keepRejectedFields(ctx, tx, desiredUser.input, databaseUser, dbConfig.RequireUserEmail.IsTrue())
		if err != nil {
			return nil, nil, nil, false, fmt.Errorf("failed to check LDAP user '%s': %w", desiredUser.input.Username, err)
		}

		// A language saved in Pocket ID wins, so the directory's only fills in a missing one and never undoes the user's own pick
		if databaseUser.Locale != nil {
			input.Locale = databaseUser.Locale
		}

		// Skip a new user without a usable username or a required email, as there is no stored value to fall back to and creating it would fail and abort the whole sync
		if databaseUser.ID == "" && (input.Username == "" || (dbConfig.RequireUserEmail.IsTrue() && input.Email == nil)) {
			slog.WarnContext(ctx, "Skipping new LDAP user without a usable username or a required email address", slog.String("username", desiredUser.input.Username))
			continue
		}

		userID := databaseUser.ID
		if databaseUser.ID == "" {
			createdUser, err := s.users.CreateUserInternal(ctx, dbConfig, input, true, tx)
			if err != nil {
				return nil, nil, nil, false, fmt.Errorf("error creating user '%s': %w", input.Username, err)
			}

			changed = true
			userID = createdUser.ID
			ldapUsersByID[desiredUser.ldapID] = createdUser
		} else if !isUpToDate(databaseUser, input) {
			// Keep the map current, as a later entry with the same LDAP ID falls back to the values saved here
			updatedUser, err := s.users.UpdateUserInternal(ctx, dbConfig, databaseUser.ID, input, false, true, tx)
			if err != nil {
				return nil, nil, nil, false, fmt.Errorf("error updating user '%s': %w", input.Username, err)
			}
			changed = true
			ldapUsersByID[desiredUser.ldapID] = updatedUser
		}

		// Independent attributes can change even when every profile field stayed the same
		if len(desiredUser.attributes) > 0 {
			snapshots[userID] = desiredUser.attributes
		} else {
			delete(snapshots, userID)
		}

		// Collect the picture to save after the transaction commits
		// When the profile picture override is enabled, users manage their own picture, so the LDAP sync must not overwrite it
		if desiredUser.picture != "" && !dbConfig.LdapAllowProfilePictureOverride.IsTrue() {
			savePictures = append(savePictures, savePicture{
				userID:   userID,
				username: input.Username,
				picture:  desiredUser.picture,
			})
		}
	}

	// Replace snapshots in the same transaction so a failed sync preserves the last successful values
	if err := reconcileClaimAttributes(tx, snapshots); err != nil {
		return nil, nil, nil, false, fmt.Errorf("failed to sync LDAP claim attributes: %w", err)
	}

	// The authorizations of deleted users are gone once the transaction commits, so the clients to notify must be resolved before deprovisioning
	// Signing out a disabled user everywhere notifies their clients itself
	if s.backchannelLogout != nil && !dbConfig.LdapSoftDeleteUsers.IsTrue() {
		deprovisionedUserIDs := make([]string, 0, len(ldapUsersInDB))
		for _, user := range ldapUsersInDB {
			if isDeprovisioned(user, ldapUserIDs) {
				deprovisionedUserIDs = append(deprovisionedUserIDs, user.ID)
			}
		}

		notifyLogout, err = s.backchannelLogout.PrepareUserNotifications(ctx, tx, deprovisionedUserIDs)
		if err != nil {
			// Notifications are best effort and must never fail the sync
			slog.Warn("Failed to prepare back-channel logout notifications for deprovisioned LDAP users", slog.Any("error", err))
		}
	}

	// Disable or delete users that are no longer present in LDAP
	deleteFiles = make([]string, 0, len(ldapUsersInDB))
	var disabledUserIDs, deletedUserIDs []string
	for _, user := range ldapUsersInDB {
		if !isDeprovisioned(user, ldapUserIDs) {
			continue
		}

		if dbConfig.LdapSoftDeleteUsers.IsTrue() {
			err = s.users.DisableUserInternal(ctx, tx, user.ID)
			if err != nil {
				return nil, nil, nil, false, fmt.Errorf("failed to disable user %s: %w", user.Username, err)
			}
			if !user.Disabled {
				changed = true
				disabledUserIDs = append(disabledUserIDs, user.ID)
			}

			slog.Info("Disabled user", slog.String("username", user.Username))
			continue
		}

		err = s.users.DeleteUserInternal(ctx, dbConfig, tx, user.ID, true)
		if err != nil {
			if apperror.IsCode(err, apperror.CodeLdapUserUpdate) {
				return nil, nil, nil, false, fmt.Errorf("failed to delete user %s: LDAP user must be disabled before deletion", user.Username)
			}
			return nil, nil, nil, false, fmt.Errorf("failed to delete user %s: %w", user.Username, err)
		}

		changed = true
		slog.Info("Deleted user", slog.String("username", user.Username))
		deleteFiles = append(deleteFiles, path.Join("profile-pictures", user.ID+".png"))
		deletedUserIDs = append(deletedUserIDs, user.ID)
	}

	// Sessions are ended through actors, which must not be invoked while the transaction is open
	endSessions = func() {
		// Re-enabling a user in LDAP must not bring back the sessions and grants they had before they were disabled
		if s.sessions != nil {
			for _, userID := range disabledUserIDs {
				err := s.sessions.SignOutEverywhere(ctx, userID, auditlogs.LDAPSync)
				if err != nil {
					slog.ErrorContext(ctx, "Failed to end the sessions of a disabled LDAP user", slog.String("userID", userID), slog.Any("error", err))
				}
			}

			// Neither must creating a user with the ID of a deleted one
			for _, userID := range deletedUserIDs {
				err := s.sessions.SignOutDeletedUser(ctx, userID)
				if err != nil {
					slog.ErrorContext(ctx, "Failed to end the sessions of a deleted LDAP user", slog.String("userID", userID), slog.Any("error", err))
				}
			}
		}
		notifyLogout()
	}

	return savePictures, deleteFiles, endSessions, changed, nil
}

// keepRejectedFields replaces each attribute that is invalid, missing while required or already used by another user with the user's stored value, which is empty for a new user
// A stored email keeps its verified flag, because the directory doesn't vouch for an address the user entered themselves while LDAP was off
func keepRejectedFields(ctx context.Context, tx *gorm.DB, input dto.UserCreateDto, stored model.User, requireEmail bool) (dto.UserCreateDto, error) {
	// Fall back for every attribute that fails validation
	err := input.Validate()
	validationErrs, ok := errors.AsType[validator.ValidationErrors](err)
	if err != nil && !ok {
		return input, err
	}

	for _, fieldErr := range validationErrs {
		slog.WarnContext(ctx, "Keeping the stored value of an invalid LDAP user attribute", slog.String("username", input.Username), slog.String("field", fieldErr.Field()), slog.Any("error", fieldErr))

		switch fieldErr.StructField() {
		case "Username":
			input.Username = stored.Username
		case "Email":
			input.Email, input.EmailVerified = stored.Email, stored.EmailVerified
		case "FirstName":
			input.FirstName = stored.FirstName
		case "LastName":
			input.LastName = stored.LastName
		case "DisplayName":
			input.DisplayName = stored.DisplayName
		}
	}

	// Fall back for a username or email that another user already uses, which can't be the case for the ones the user already has
	// Checking up front keeps the transaction usable, as Postgres aborts it on a unique constraint violation
	others := tx.WithContext(ctx).Model(&model.User{})
	if stored.ID != "" {
		others = others.Where("id != ?", stored.ID)
	}
	others = others.Session(&gorm.Session{})

	var usernameTaken, emailTaken int64
	if input.Username != stored.Username {
		err = others.Where("username = ?", input.Username).Count(&usernameTaken).Error
		if err != nil {
			return input, err
		}
	}
	if !reflect.DeepEqual(input.Email, stored.Email) {
		err = others.Where("email = ?", input.Email).Count(&emailTaken).Error
		if err != nil {
			return input, err
		}
	}

	if usernameTaken > 0 {
		slog.WarnContext(ctx, "Keeping the stored username of an LDAP user because another user already uses it", slog.String("username", input.Username))
		input.Username = stored.Username
	}
	if emailTaken > 0 {
		slog.WarnContext(ctx, "Keeping the stored email of an LDAP user because another user already uses it", slog.String("username", input.Username))
		input.Email, input.EmailVerified = stored.Email, stored.EmailVerified
	}

	// When emails are required, a user whose email was removed in LDAP keeps the stored one
	if requireEmail && input.Email == nil {
		input.Email, input.EmailVerified = stored.Email, stored.EmailVerified
	}

	return input, nil
}

func reconcileClaimAttributes(tx *gorm.DB, desired map[string]model.LDAPAttributes) error {
	// Compare in bulk and remove snapshots for users or attributes no longer in the directory
	var stored []model.LDAPClaimAttributes
	if err := tx.Find(&stored).Error; err != nil {
		return err
	}
	var removed []string
	for _, row := range stored {
		if next, ok := desired[row.UserID]; !ok {
			removed = append(removed, row.UserID)
		} else if maps.Equal(row.Attributes, next) {
			delete(desired, row.UserID)
		}
	}
	for ids := range slices.Chunk(removed, 500) {
		if err := tx.Where("user_id IN ?", ids).Delete(&model.LDAPClaimAttributes{}).Error; err != nil {
			return err
		}
	}

	// Batch only the new and changed rows to keep large directory syncs bounded
	if len(desired) == 0 {
		return nil
	}
	rows := make([]model.LDAPClaimAttributes, 0, len(desired))
	for id, attrs := range desired {
		rows = append(rows, model.LDAPClaimAttributes{UserID: id, Attributes: attrs})
	}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"attributes"})}).CreateInBatches(rows, 250).Error
}

// isUpToDate reports whether the stored user already has everything the sync would save, so an unchanged directory causes no writes
func isUpToDate(stored model.User, input dto.UserCreateDto) bool {
	return stored.Username == input.Username &&
		reflect.DeepEqual(stored.Email, input.Email) &&
		stored.EmailVerified == input.EmailVerified &&
		stored.FirstName == input.FirstName &&
		stored.LastName == input.LastName &&
		stored.DisplayName == input.DisplayName &&
		stored.IsAdmin == input.IsAdmin &&
		reflect.DeepEqual(stored.Locale, input.Locale) &&
		stored.Disabled == input.Disabled &&
		// Saving a verified user also clears these
		(!input.EmailVerified || (stored.EmailVerificationDeadline == nil && !stored.EmailUnconfirmed))
}

// isDeprovisioned reports whether an LDAP-managed user is no longer present in the directory and is therefore disabled or deleted by this sync
func isDeprovisioned(user model.User, ldapUserIDs map[string]struct{}) bool {
	if user.LdapID == nil {
		return false
	}

	_, exists := ldapUserIDs[*user.LdapID]
	return !exists
}

func (s *Service) loadLDAPUsersInDB(ctx context.Context, tx *gorm.DB) (users []model.User, byLdapID map[string]model.User, err error) {
	// Load all LDAP-managed users and index them by LDAP ID
	err = tx.
		WithContext(ctx).
		Where("ldap_id IS NOT NULL").
		Find(&users).
		Error
	if err != nil {
		return nil, nil, err
	}

	byLdapID = make(map[string]model.User, len(users))
	for i := range users {
		// SQLite can hold binary IDs that earlier versions stored unencoded, and a user who isn't matched by theirs would be disabled
		users[i].LdapID = new(convertLdapIdToString(*users[i].LdapID))
		byLdapID[*users[i].LdapID] = users[i]
	}

	return users, byLdapID, nil
}

func (s *Service) loadLDAPGroupsInDB(ctx context.Context, tx *gorm.DB) ([]model.UserGroup, map[string]model.UserGroup, error) {
	var groups []model.UserGroup

	// Load all LDAP-managed groups and index them by LDAP ID
	err := tx.
		WithContext(ctx).
		Select("id, name, friendly_name, ldap_id").
		Where("ldap_id IS NOT NULL").
		Find(&groups).
		Error
	if err != nil {
		return nil, nil, err
	}

	groupsByID := make(map[string]model.UserGroup, len(groups))
	for i := range groups {
		// SQLite can hold binary IDs that earlier versions stored unencoded, and a group that isn't matched by its ID would be deleted
		groups[i].LdapID = new(convertLdapIdToString(*groups[i].LdapID))
		groupsByID[*groups[i].LdapID] = groups[i]
	}

	return groups, groupsByID, nil
}

func (s *Service) saveProfilePicture(parentCtx context.Context, userId string, pictureString string) error {
	var picture []byte

	// Accept either a URL, a base64-encoded payload, or raw binary data
	_, err := url.ParseRequestURI(pictureString)
	if err == nil {
		ctx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
		defer cancel()

		var req *http.Request
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, pictureString, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		var res *http.Response
		res, err = s.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("failed to download profile picture: %w", err)
		}
		defer res.Body.Close()

		const maxProfilePictureSize int64 = 2 * 1024 * 1024 // 2MB
		if res.ContentLength > maxProfilePictureSize {
			return errors.New("profile picture must not exceed 2 MB")
		}

		picture, err = io.ReadAll(http.MaxBytesReader(nil, res.Body, maxProfilePictureSize))
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			return errors.New("profile picture must not exceed 2 MB")
		} else if err != nil {
			return fmt.Errorf("failed to read profile picture: %w", err)
		}
	} else if decodedPhoto, err := base64.StdEncoding.DecodeString(pictureString); err == nil {
		// If the photo is a base64 encoded string, decode it
		picture = decodedPhoto
	} else {
		// If the photo is a string, we assume that it's a binary string
		picture = []byte(pictureString)
	}

	// Update the profile picture
	err = s.users.SyncProfilePicture(parentCtx, userId, picture)
	if err != nil {
		return fmt.Errorf("failed to update profile picture: %w", err)
	}

	return nil
}

// normalizeLDAPDN returns a canonical form of a DN with ASCII letters lowercased, for use as a map key
// Escaping preserves the distinction between separators and literal characters inside attribute values
func normalizeLDAPDN(dn string) string {
	// Parse components so equivalent formatting shares a cache key
	parsed, err := ldap.ParseDN(dn)
	if err != nil {
		return lowerASCII(strings.TrimSpace(dn))
	}

	// Preserve case-insensitive lookups while letting the LDAP serializer escape values and sort multi-valued RDNs
	for _, rdn := range parsed.RDNs {
		for _, attr := range rdn.Attributes {
			attr.Type = lowerASCII(attr.Type)
			attr.Value = lowerASCII(attr.Value)
		}
	}

	return parsed.String()
}

// lowerASCII lowercases only A to Z, because strings.ToLower maps some non-ASCII letters onto ASCII ones (U+0130 to "i", U+212A to "k") and can change the string's length
func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}

	return string(b)
}

// convertLdapIdToString converts LDAP IDs to valid UTF-8 strings.
// LDAP servers may return binary UUIDs (16 bytes) or other non-UTF-8 data.
// A binary UUID can be valid UTF-8 by chance, and one with a NUL byte can't be stored in Postgres.
func convertLdapIdToString(ldapId string) string {
	if utf8.ValidString(ldapId) {
		// Normalizing comes first, so an ID that was stored normalized but unencoded is encoded to the same string as the one from the directory
		ldapId = norm.NFC.String(ldapId)
		if !strings.Contains(ldapId, "\x00") {
			return ldapId
		}
	}

	// Try to parse as binary UUID (16 bytes)
	if len(ldapId) == 16 {
		return uuid.UUID([]byte(ldapId)).String()
	}

	// As a last resort, encode as base64 to make it UTF-8 safe
	return base64.StdEncoding.EncodeToString([]byte(ldapId))
}
