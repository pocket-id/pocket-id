package scimsync

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/emailverification"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

const (
	scimUserSchema  = "urn:ietf:params:scim:schemas:core:2.0:User"
	scimGroupSchema = "urn:ietf:params:scim:schemas:core:2.0:Group"
	scimContentType = "application/scim+json"
)

const (
	scimErrorBodyLimit      = 4 << 10 // 4KB
	syncProviderConcurrency = 4

	// scimBodyLimit caps what Pocket ID reads from all pages of one listing together
	scimBodyLimit = 64 << 20 // 64MB

	// scimPageSize is how many resources Pocket ID asks for per page of a listing
	scimPageSize = 1000

	// maxScimEmails caps the emails of one listed user, of which Pocket ID itself writes a single one
	maxScimEmails = 10

	// maxScimListedResources caps the resources of one listing, far above any directory Pocket ID syncs, because the byte budget alone admits millions of empty ones that take far more memory than their JSON
	maxScimListedResources = 250_000

	// scimResourceBodyLimit caps what Pocket ID reads of the provider's copy of a created user
	scimResourceBodyLimit = 1 << 20 // 1MB

	// maxScimResourceIDLength bounds the IDs the provider gives its resources, because they are kept for the whole sync and a user's ID is repeated in every group they belong to
	maxScimResourceIDLength = 1024

	// scimSyncTimeout caps how long one provider's sync may hold the sync actor's turn, because the provider decides how long its requests take
	scimSyncTimeout = time.Hour

	// scimListTimeout caps how long one listing may take, because a provider decides how many pages there are
	scimListTimeout = 10 * time.Minute

	// maxSyncErrors caps the errors kept for the users and the groups of one sync
	maxSyncErrors = 100

	// maxRetryDelay is the longest wait a rate-limiting provider may ask for before a request is retried
	maxRetryDelay = time.Minute
)

var errScimResourceIDTooLong = fmt.Errorf("SCIM provider returned an ID longer than %d bytes", maxScimResourceIDLength)

type scimSyncAction int

const (
	scimActionNone scimSyncAction = iota
	scimActionCreated
	scimActionUpdated
)

type scimSyncStats struct {
	Created int
	Updated int
	Deleted int
}

// Service handles SCIM provisioning to external service providers
type Service struct {
	db                       *gorm.DB
	httpClient               *http.Client
	skipCertVerifyHTTPClient *http.Client
	appConfig                appconfig.AppConfigResolver
}

func newService(db *gorm.DB, httpClient, skipCertVerifyHTTPClient *http.Client, appConfig appconfig.AppConfigResolver) *Service {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	return &Service{
		db:                       db,
		httpClient:               httpClient,
		skipCertVerifyHTTPClient: skipCertVerifyHTTPClient,
		appConfig:                appConfig,
	}
}

func (s *Service) GetServiceProvider(ctx context.Context, serviceProviderID string) (ServiceProvider, error) {
	return getServiceProvider(ctx, s.db, serviceProviderID)
}

func getServiceProvider(ctx context.Context, db *gorm.DB, serviceProviderID string) (ServiceProvider, error) {
	var provider ServiceProvider
	err := db.WithContext(ctx).
		Preload("Client").
		Preload("Client.AllowedUserGroups").
		First(&provider, "id = ?", serviceProviderID).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ServiceProvider{}, apperror.NotFound("SCIM service provider")
	} else if err != nil {
		return ServiceProvider{}, err
	}

	return provider, nil
}

func (s *Service) ListEnabledServiceProviders(ctx context.Context) ([]ServiceProvider, error) {
	var providers []ServiceProvider
	err := s.db.WithContext(ctx).
		Select("id").
		Where("disabled = ?", false).
		Find(&providers).
		Error
	if err != nil {
		return nil, err
	}

	return providers, nil
}

func (s *Service) GetServiceProviderByClient(ctx context.Context, clientID string) (ServiceProvider, error) {
	var provider ServiceProvider
	err := s.db.WithContext(ctx).
		First(&provider, "client_id = ?", clientID).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ServiceProvider{}, apperror.NotFound("SCIM service provider")
	} else if err != nil {
		return ServiceProvider{}, err
	}

	return provider, nil
}

func (s *Service) CreateServiceProvider(ctx context.Context, input *ScimServiceProviderCreateDTO) (ServiceProvider, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	err := ensureScimClientAvailable(ctx, tx, input.ClientID)
	if err != nil {
		return ServiceProvider{}, err
	}

	provider := ServiceProvider{
		Endpoint:       input.Endpoint,
		ClientID:       input.ClientID,
		SkipCertVerify: input.SkipCertVerify,
		SkipGroups:     input.SkipGroups,
		Disabled:       input.Disabled,
	}
	if input.Token != nil {
		provider.Token = datatype.EncryptedString(*input.Token)
	}

	err = tx.WithContext(ctx).Create(&provider).Error
	if err != nil {
		return ServiceProvider{}, fmt.Errorf("error creating service provider: %w", err)
	}

	err = tx.Commit().Error
	if err != nil {
		return ServiceProvider{}, fmt.Errorf("error committing transaction: %w", err)
	}

	return provider, nil
}

func (s *Service) UpdateServiceProvider(ctx context.Context, serviceProviderID string, update dto.Update[ScimServiceProviderCreateDTO]) (ServiceProvider, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	var provider ServiceProvider
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&provider, "id = ?", serviceProviderID).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ServiceProvider{}, apperror.NotFound("SCIM service provider")
	} else if err != nil {
		return ServiceProvider{}, fmt.Errorf("error loading SCIM service provider: %w", err)
	}

	// Compute the update from the locked provider without its stored token, so a PATCH that changes the endpoint has to send the token again like a PUT
	input, err := update(ScimServiceProviderCreateDTO{Endpoint: provider.Endpoint, ClientID: provider.ClientID, SkipCertVerify: provider.SkipCertVerify, SkipGroups: provider.SkipGroups, Disabled: provider.Disabled})
	if err != nil {
		return ServiceProvider{}, err
	}

	if input.ClientID != provider.ClientID {
		err = ensureScimClientAvailable(ctx, tx, input.ClientID)
		if err != nil {
			return ServiceProvider{}, err
		}
	}

	// Keeping the stored token for a new endpoint, or without certificate checks, would let anyone with write access send it to a server they control
	sendsTokenElsewhere := input.Endpoint != provider.Endpoint || (input.SkipCertVerify && !provider.SkipCertVerify)
	if input.Token == nil && provider.Token != "" && sendsTokenElsewhere {
		return ServiceProvider{}, apperror.ValidationMessage("Enter the token again when you change the endpoint or turn off certificate checks")
	}

	provider.Endpoint = input.Endpoint
	if input.Token != nil {
		provider.Token = datatype.EncryptedString(*input.Token)
	}
	provider.ClientID = input.ClientID
	provider.SkipCertVerify = input.SkipCertVerify
	provider.SkipGroups = input.SkipGroups
	provider.Disabled = input.Disabled

	err = tx.WithContext(ctx).Save(&provider).Error
	if err != nil {
		return ServiceProvider{}, fmt.Errorf("error saving SCIM service provider: %w", err)
	}

	err = tx.Commit().Error
	if err != nil {
		return ServiceProvider{}, fmt.Errorf("error committing transaction: %w", err)
	}

	return provider, nil
}

// ensureScimClientAvailable rejects a client that already has a provider, because only one is ever shown and another would keep receiving the directory unnoticed
func ensureScimClientAvailable(ctx context.Context, tx *gorm.DB, clientID string) error {
	// Locking the client keeps two requests from each adding a provider to it
	var client model.Client
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id").
		First(&client, "id = ?", clientID).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.NotFound("Client")
	} else if err != nil {
		return err
	}

	var count int64
	err = tx.WithContext(ctx).Model(&ServiceProvider{}).Where("client_id = ?", clientID).Count(&count).Error
	if err != nil {
		return err
	}
	if count > 0 {
		return apperror.AlreadyInUse("clientId")
	}
	return nil
}

func (s *Service) DeleteServiceProvider(ctx context.Context, serviceProviderID string) error {
	result := s.db.
		WithContext(ctx).
		Delete(&ServiceProvider{}, "id = ?", serviceProviderID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("SCIM service provider")
	}

	return nil
}

func (s *Service) SyncAll(ctx context.Context) error {
	providers, err := s.ListEnabledServiceProviders(ctx)
	if err != nil {
		return err
	}

	return syncServiceProviders(ctx, providers, s.SyncServiceProvider)
}

func (s *Service) SyncServiceProvider(ctx context.Context, serviceProviderID string) error {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, scimSyncTimeout)
	defer cancel()

	// The configuration decides which accounts are waiting for their email to be verified
	cfg, err := s.appConfig.GetConfig(ctx)
	if err != nil {
		return err
	}

	// Load one consistent local snapshot and release the transaction before making remote requests
	snapshot, err := s.loadSyncSnapshot(ctx, serviceProviderID)
	if err != nil {
		return err
	}
	provider := snapshot.provider

	// Provisioning pauses while the client is disabled, so archiving an app neither deprovisions its users nor keeps calling an endpoint that may be gone
	if provider.Client.Disabled {
		slog.InfoContext(ctx, "Skipping SCIM sync because the client is disabled",
			slog.String("provider_id", provider.ID),
			slog.String("client_id", provider.ClientID),
		)
		return nil
	}

	slog.InfoContext(ctx, "Syncing SCIM service provider",
		slog.String("provider_id", provider.ID),
		slog.String("client_id", provider.ClientID),
	)

	// Load users and groups that already exist in the SCIM provider
	// A provider that only accepts users answers every group request with an error, so its groups are never requested
	userResources, err := listScimResources[ScimUser](s, ctx, provider, "/Users")
	if err != nil {
		return err
	}
	var groupResources ScimListResponse[ScimGroup]
	if !provider.SkipGroups {
		groupResources, err = listScimResources[ScimGroup](s, ctx, provider, "/Groups")
		if err != nil {
			return err
		}
	}

	var errs []error

	// Sync users first, so that groups can reference them
	userStats, err := s.syncUsers(ctx, cfg, provider, snapshot.users, &userResources)
	if err != nil {
		errs = append(errs, err)
	}

	var groupStats scimSyncStats
	if !provider.SkipGroups {
		groupStats, err = s.syncGroups(ctx, provider, snapshot.groups, snapshot.groupMembers, groupResources.Resources, userResources.Resources)
		if err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		err = errors.Join(errs...)
		slog.WarnContext(ctx, "SCIM sync completed with errors",
			slog.String("provider_id", provider.ID),
			slog.Int("error_count", len(errs)),
			slog.Int("users_created", userStats.Created),
			slog.Int("users_updated", userStats.Updated),
			slog.Int("users_deleted", userStats.Deleted),
			slog.Int("groups_created", groupStats.Created),
			slog.Int("groups_updated", groupStats.Updated),
			slog.Int("groups_deleted", groupStats.Deleted),
			slog.Duration("duration", time.Since(start)),
			slog.Any("error", err),
		)
		return err
	}

	lastSyncedAt := datatype.DateTime(time.Now())
	result := s.db.WithContext(ctx).
		Model(&ServiceProvider{}).
		Where("id = ?", provider.ID).
		Update("last_synced_at", &lastSyncedAt)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("SCIM service provider")
	}

	slog.InfoContext(ctx, "SCIM sync completed",
		slog.String("provider_id", provider.ID),
		slog.Int("users_created", userStats.Created),
		slog.Int("users_updated", userStats.Updated),
		slog.Int("users_deleted", userStats.Deleted),
		slog.Int("groups_created", groupStats.Created),
		slog.Int("groups_updated", groupStats.Updated),
		slog.Int("groups_deleted", groupStats.Deleted),
		slog.Duration("duration", time.Since(start)),
	)

	return nil
}

type syncSnapshot struct {
	provider ServiceProvider
	users    []model.User
	groups   []model.UserGroup
	// groupMembers holds the IDs of each group's users by group ID
	groupMembers map[string][]string
}

// loadSyncSnapshot reads all local inputs from one point in time without holding the transaction across remote SCIM calls
func (s *Service) loadSyncSnapshot(ctx context.Context, serviceProviderID string) (snapshot syncSnapshot, oErr error) {
	oErr = s.db.
		WithContext(ctx).
		Transaction(
			func(tx *gorm.DB) (err error) {
				snapshot.provider, err = getServiceProvider(ctx, tx, serviceProviderID)
				if err != nil {
					return err
				}

				allowedGroupIDs := groupIDs(snapshot.provider.Client.AllowedUserGroups)
				snapshot.groups, err = groupsForClient(ctx, tx, snapshot.provider.Client, allowedGroupIDs)
				if err != nil {
					return err
				}

				snapshot.groupMembers, err = groupMembersForClient(ctx, tx, snapshot.provider.Client, allowedGroupIDs)
				if err != nil {
					return err
				}

				snapshot.users, err = usersForClient(ctx, tx, snapshot.provider.Client, allowedGroupIDs)
				return err
			},
			syncSnapshotTxOptions(s.db.Name()),
		)
	if oErr != nil {
		return syncSnapshot{}, oErr
	}

	return snapshot, nil
}

// syncSnapshotTxOptions pins a consistent read snapshot without taking SQLite's configured immediate write lock
func syncSnapshotTxOptions(provider string) *sql.TxOptions {
	opts := &sql.TxOptions{ReadOnly: true}
	if provider == "postgres" {
		opts.Isolation = sql.LevelRepeatableRead
	}

	return opts
}

func syncServiceProviders(ctx context.Context, providers []ServiceProvider, syncProvider func(context.Context, string) error) error {
	// Bound concurrency so several independent providers make progress without overwhelming the database or network
	semaphore := make(chan struct{}, syncProviderConcurrency)
	errs := make([]error, len(providers))
	var waitGroup sync.WaitGroup

	// Start each provider when a slot is available and retain its error in deterministic provider order
providerLoop:
	for i, provider := range providers {
		select {
		case semaphore <- struct{}{}:
		case <-ctx.Done():
			errs[i] = ctx.Err()
			break providerLoop
		}

		waitGroup.Go(func() {
			defer func() {
				<-semaphore
			}()

			err := syncProvider(ctx, provider.ID)
			if err != nil {
				errs[i] = fmt.Errorf("failed to sync SCIM provider %s: %w", provider.ID, err)
			}
		})
	}

	// Wait for every started provider so one failure never prevents the remaining providers from synchronizing
	waitGroup.Wait()

	return errors.Join(errs...)
}

func (s *Service) syncUsers(ctx context.Context, cfg *appconfig.AppConfigModel, provider ServiceProvider, users []model.User, resourceList *ScimListResponse[ScimUser]) (stats scimSyncStats, err error) {
	var errs []error

	// Update or create users
	existingUsers := indexByExternalID(resourceList.Resources)
	for _, u := range users {
		existing := existingUsers[u.ID]

		action, created, err := s.syncUser(ctx, cfg, provider, u, existing)
		if created != nil && existing == nil {
			resourceList.Resources = append(resourceList.Resources, *created)
		}
		if err != nil {
			errs = appendSyncError(errs, err)
			continue
		}

		// Update stats based on action taken by syncUser
		switch action {
		case scimActionCreated:
			stats.Created++
		case scimActionUpdated:
			stats.Updated++
		case scimActionNone:
		}
	}

	// Delete users that are present in SCIM provider but not locally
	userSet := make(map[string]struct{})
	for _, u := range users {
		userSet[u.ID] = struct{}{}
	}

	for _, r := range resourceList.Resources {
		if _, ok := userSet[r.ExternalID]; !ok {
			if err := s.deleteScimResource(ctx, provider, "/Users/"+url.PathEscape(r.ID)); err != nil {
				errs = appendSyncError(errs, err)
			} else {
				stats.Deleted++
			}
		}
	}

	return stats, errors.Join(errs...)
}

func (s *Service) syncGroups(ctx context.Context, provider ServiceProvider, groups []model.UserGroup, groupMembers map[string][]string, remoteGroups []ScimGroup, userResources []ScimUser) (stats scimSyncStats, err error) {
	var errs []error

	// Update or create groups
	existingGroups := indexByExternalID(remoteGroups)
	existingUsers := indexByExternalID(userResources)
	for _, g := range groups {
		action, err := s.syncGroup(ctx, provider, g, groupMembers[g.ID], existingGroups[g.ID], existingUsers)
		if err != nil {
			errs = appendSyncError(errs, err)
			continue
		}

		// Update stats based on action taken by syncGroup
		switch action {
		case scimActionCreated:
			stats.Created++
		case scimActionUpdated:
			stats.Updated++
		case scimActionNone:
		}

	}

	// Delete groups that are present in SCIM provider but not locally
	groupSet := make(map[string]struct{})
	for _, g := range groups {
		groupSet[g.ID] = struct{}{}
	}

	for _, r := range remoteGroups {
		if _, ok := groupSet[r.ExternalID]; !ok {
			if err := s.deleteScimResource(ctx, provider, "/Groups/"+url.PathEscape(r.GetID())); err != nil {
				errs = appendSyncError(errs, err)
			} else {
				stats.Deleted++
			}
		}
	}

	return stats, errors.Join(errs...)
}

// appendSyncError keeps only the first errors of a sync, since a provider can fail a request for every resource it lists
func appendSyncError(errs []error, err error) []error {
	if len(errs) == maxSyncErrors {
		return errs
	}
	return append(errs, err)
}

func (s *Service) syncUser(ctx context.Context, cfg *appconfig.AppConfigModel, provider ServiceProvider, user model.User, userResource *ScimUser) (scimSyncAction, *ScimUser, error) {
	// An account that still has to verify its email can't sign in to the client, so it gets no account there either
	pending := emailverification.IsPending(cfg, &user)
	if pending && userResource == nil {
		return scimActionNone, nil, nil
	}

	payload := ScimUser{
		Schemas:    []string{scimUserSchema},
		ExternalID: user.ID,
		UserName:   user.Username,
		Name: &ScimName{
			GivenName:  user.FirstName,
			FamilyName: user.LastName,
		},
		Display: user.DisplayName,
		Active:  !user.Disabled && !pending,
	}

	if user.Email != nil {
		payload.Emails = []ScimEmail{{
			Value:   *user.Email,
			Type:    "work",
			Primary: true,
		}}
	}

	// An account that may not sign in is only deactivated and keeps the profile the provider has
	// So a value the provider refuses can't hold the deactivation back, and an unverified address never reaches it
	if !payload.Active && userResource != nil {
		payload.UserName = userResource.UserName
		payload.Name = userResource.Name
		payload.Display = userResource.Display
		payload.Emails = userResource.Emails
	}

	// If the user exists on the SCIM provider, update it unless the provider already has the current data
	// meta.lastModified can't tell, because it also moves when the resource is changed at the provider
	if userResource != nil {
		if scimUserUpToDate(*userResource, payload) {
			return scimActionNone, nil, nil
		}

		path := "/Users/" + url.PathEscape(userResource.GetID())
		err := s.writeScimResource(ctx, provider, http.MethodPut, path, payload)
		if err != nil {
			return scimActionNone, nil, err
		}

		return scimActionUpdated, nil, nil
	}

	// Otherwise, create a new SCIM user
	userResource, err := s.createScimUser(ctx, provider, payload)
	if err != nil {
		return scimActionNone, nil, err
	}

	return scimActionCreated, userResource, nil
}

func (s *Service) syncGroup(ctx context.Context, provider ServiceProvider, group model.UserGroup, memberIDs []string, groupResource *ScimGroup, existingUsers map[string]*ScimUser) (scimSyncAction, error) {
	// Leave out members the provider has no account for, so one user it refuses can't hold back the removal of the others
	// The failed creation of that user already fails the sync
	members := make([]ScimGroupMember, 0, len(memberIDs))
	for _, userID := range memberIDs {
		userResource := existingUsers[userID]
		if userResource != nil {
			members = append(members, ScimGroupMember{Value: userResource.GetID()})
		}
	}

	groupPayload := ScimGroup{
		Schemas:    []string{scimGroupSchema},
		ExternalID: group.ID,
		Display:    group.FriendlyName,
		Members:    members,
	}

	// If the group exists on the SCIM provider, update it unless the provider already has the current data
	// meta.lastModified can't tell, because it also moves when the resource is changed at the provider
	if groupResource != nil {
		if scimGroupUpToDate(*groupResource, groupPayload) {
			return scimActionNone, nil
		}

		path := "/Groups/" + url.PathEscape(groupResource.GetID())
		err := s.writeScimResource(ctx, provider, http.MethodPut, path, groupPayload)
		if err != nil {
			return scimActionNone, err
		}

		return scimActionUpdated, nil
	}

	// Otherwise, create a new SCIM group
	err := s.writeScimResource(ctx, provider, http.MethodPost, "/Groups", groupPayload)
	if err != nil {
		return scimActionNone, err
	}

	return scimActionCreated, nil
}

// scimUserUpToDate reports whether the provider's copy of a user already has the attributes the payload would write
func scimUserUpToDate(remote ScimUser, payload ScimUser) bool {
	var remoteName, payloadName ScimName
	if remote.Name != nil {
		remoteName = *remote.Name
	}
	if payload.Name != nil {
		payloadName = *payload.Name
	}

	// The email type isn't compared, so a provider that stores another one isn't sent the same user on every sync
	return remote.UserName == payload.UserName &&
		remoteName == payloadName &&
		remote.Display == payload.Display &&
		remote.Active == payload.Active &&
		slices.EqualFunc(remote.Emails, payload.Emails, func(a, b ScimEmail) bool {
			return a.Value == b.Value && a.Primary == b.Primary
		})
}

// scimGroupUpToDate reports whether the provider's copy of a group already has the name and the members the payload would write
func scimGroupUpToDate(remote ScimGroup, payload ScimGroup) bool {
	// A provider that leaves members out of its list says nothing about them, which must not pass for an empty group
	return remote.Display == payload.Display &&
		remote.Members != nil &&
		slices.Equal(sortedMemberValues(remote.Members), sortedMemberValues(payload.Members))
}

// sortedMemberValues returns the members' IDs in a fixed order, because the provider may list them in any order
func sortedMemberValues(members []ScimGroupMember) []string {
	values := make([]string, len(members))
	for i, member := range members {
		values[i] = member.Value
	}
	slices.Sort(values)
	return values
}

func groupIDs(groups []model.UserGroup) []string {
	ids := make([]string, len(groups))
	for i, g := range groups {
		ids[i] = g.ID
	}
	return ids
}

func groupsForClient(ctx context.Context, db *gorm.DB, client model.Client, allowedGroupIDs []string) ([]model.UserGroup, error) {
	var groups []model.UserGroup

	query := db.WithContext(ctx).Model(&model.UserGroup{})
	if client.IsGroupRestricted {
		if len(allowedGroupIDs) == 0 {
			return groups, nil
		}
		query = query.Where("id IN ?", allowedGroupIDs)
	}

	err := query.Find(&groups).Error
	if err != nil {
		return nil, err
	}
	return groups, nil
}

func usersForClient(ctx context.Context, db *gorm.DB, client model.Client, allowedGroupIDs []string) ([]model.User, error) {
	var users []model.User

	query := db.WithContext(ctx).Model(&model.User{})
	if client.IsGroupRestricted {
		if len(allowedGroupIDs) == 0 {
			return users, nil
		}
		query = query.
			Joins("JOIN user_groups_users ON users.id = user_groups_users.user_id").
			Where("user_groups_users.user_group_id IN ?", allowedGroupIDs).
			Select("users.*").
			Distinct()
	}

	err := query.Find(&users).Error
	if err != nil {
		return nil, err
	}
	return users, nil
}

// groupMembersForClient returns the IDs of each group's users by group ID
// It reads the membership table itself, because a preload binds one SQL variable per loaded row and fails once a client has more users than the database allows variables
func groupMembersForClient(ctx context.Context, db *gorm.DB, client model.Client, allowedGroupIDs []string) (map[string][]string, error) {
	query := db.WithContext(ctx).Table("user_groups_users")
	if client.IsGroupRestricted {
		query = query.Where("user_group_id IN ?", allowedGroupIDs)
	}

	var memberships []struct {
		UserGroupID string
		UserID      string
	}
	err := query.Find(&memberships).Error
	if err != nil {
		return nil, err
	}

	members := make(map[string][]string)
	for _, membership := range memberships {
		members[membership.UserGroupID] = append(members[membership.UserGroupID], membership.UserID)
	}
	return members, nil
}

// indexByExternalID maps each external ID to the first resource that has it
func indexByExternalID[T ScimResource](resources []T) map[string]*T {
	index := make(map[string]*T, len(resources))
	for i := range resources {
		externalID := resources[i].GetExternalID()
		if _, exists := index[externalID]; !exists {
			index[externalID] = &resources[i]
		}
	}
	return index
}

func listScimResources[T ScimResource](s *Service, ctx context.Context, provider ServiceProvider, path string) (result ScimListResponse[T], err error) {
	// Bound the listing in time and size, so a provider that keeps reporting more results can neither hold the sync forever nor exhaust memory
	ctx, cancel := context.WithTimeout(ctx, scimListTimeout)
	defer cancel()
	body := &io.LimitedReader{N: scimBodyLimit}

	// Use SCIM pagination to avoid missing resources on large providers
	startIndex := 1
	for {
		page, err := fetchScimListPage[T](s, ctx, provider, path, startIndex, body)
		if err != nil {
			return ScimListResponse[T]{}, err
		}

		// The total of the first page is the one that counts, so a provider can't extend the listing by raising it on later pages
		if startIndex == 1 {
			result.TotalResults = page.TotalResults
		}
		result.Resources = append(result.Resources, page.Resources...)
		if len(result.Resources) > maxScimListedResources {
			return ScimListResponse[T]{}, fmt.Errorf("SCIM listing exceeds %d resources", maxScimListedResources)
		}
		if len(result.Resources) >= result.TotalResults || len(page.Resources) == 0 {
			break
		}

		// Advance by what the page held, since itemsPerPage is optional
		startIndex += len(page.Resources)
	}

	return result, nil
}

// fetchScimListPage requests the page of a listing that starts at startIndex and reads it from body, the budget the whole listing shares
func fetchScimListPage[T ScimResource](s *Service, ctx context.Context, provider ServiceProvider, path string, startIndex int, body *io.LimitedReader) (page ScimListResponse[T], err error) {
	queryParams := map[string]string{
		"startIndex": strconv.Itoa(startIndex),
		"count":      strconv.Itoa(scimPageSize),
	}
	resp, err := s.scimRequest(ctx, provider, http.MethodGet, path, nil, queryParams)
	if err != nil {
		return page, err
	}
	defer resp.Body.Close()

	err = ensureScimStatus(ctx, resp, provider, http.StatusOK)
	if err != nil {
		return page, err
	}

	body.R = resp.Body
	err = json.NewDecoder(body).Decode(&page)
	if err != nil && body.N == 0 {
		return page, fmt.Errorf("SCIM listing exceeds %d bytes", scimBodyLimit)
	}
	if err != nil {
		return page, fmt.Errorf("failed to decode SCIM list response: %w", err)
	}
	for _, resource := range page.Resources {
		if len(resource.GetID()) > maxScimResourceIDLength {
			return page, errScimResourceIDTooLong
		}
	}
	return page, nil
}

// createScimUser creates a user and returns it with the ID from the provider, which the group memberships of this sync refer to
func (s *Service) createScimUser(ctx context.Context, provider ServiceProvider, payload ScimUser) (*ScimUser, error) {
	resp, err := s.scimRequest(ctx, provider, http.MethodPost, "/Users", payload, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	err = ensureScimStatus(ctx, resp, provider, http.StatusOK, http.StatusCreated)
	if err != nil {
		return nil, err
	}

	// Keep nothing else of the provider's copy, since it can take a multiple of its JSON in memory
	var resource struct {
		ID string `json:"id"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, scimResourceBodyLimit)).Decode(&resource)
	if err != nil {
		return nil, fmt.Errorf("failed to decode SCIM create response: %w", err)
	}
	if len(resource.ID) > maxScimResourceIDLength {
		return nil, errScimResourceIDTooLong
	}

	payload.ID = resource.ID
	return &payload, nil
}

// writeScimResource creates or replaces a resource without reading the provider's copy of it, which nothing uses
func (s *Service) writeScimResource(ctx context.Context, provider ServiceProvider, method, path string, payload any) error {
	resp, err := s.scimRequest(ctx, provider, method, path, payload, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return ensureScimStatus(ctx, resp, provider, http.StatusOK, http.StatusCreated)
}

func (s *Service) deleteScimResource(ctx context.Context, provider ServiceProvider, path string) error {
	resp, err := s.scimRequest(ctx, provider, http.MethodDelete, path, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil
	}

	err = ensureScimStatus(ctx, resp, provider, http.StatusOK, http.StatusNoContent)
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) scimRequest(ctx context.Context, provider ServiceProvider, method, path string, payload any, queryParams map[string]string) (*http.Response, error) {
	urlString, err := scimURL(provider.Endpoint, path, queryParams)
	if err != nil {
		return nil, err
	}

	var bodyBytes []byte
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("failed to encode SCIM payload: %w", err)
		}
		bodyBytes = encoded
	}

	retryAttempts := 3
	for attempt := 1; attempt <= retryAttempts; attempt++ {
		var body io.Reader
		if bodyBytes != nil {
			body = bytes.NewReader(bodyBytes)
		}

		req, err := http.NewRequestWithContext(ctx, method, urlString, body)
		if err != nil {
			return nil, err
		}

		req.Header.Set("Accept", scimContentType)
		if payload != nil {
			req.Header.Set("Content-Type", scimContentType)
		}
		token := string(provider.Token)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}

		slog.Debug("Sending SCIM request",
			slog.String("method", method),
			slog.String("url", req.URL.Redacted()),
			slog.String("provider_id", provider.ID),
		)

		client := s.httpClient
		if provider.SkipCertVerify {
			client = s.skipCertVerifyHTTPClient
		}
		resp, err := client.Do(req)
		if err != nil {
			// The error can quote megabytes of the provider's response headers, which a mere substring would keep in memory
			return nil, errors.New(strings.Clone(utils.Truncate(err.Error(), 1024)))
		}

		// Only retry on 429 to avoid masking other errors
		// A provider that asks for a longer wait is left to the next sync, because the wait happens inside the actor's turn and holds up the sync of the others
		retryDelay := scimRetryDelay(resp.Header.Get("Retry-After"), attempt)
		if resp.StatusCode != http.StatusTooManyRequests || attempt == retryAttempts || retryDelay > maxRetryDelay {
			return resp, nil
		}

		slog.WarnContext(ctx, "SCIM provider rate-limited, retrying",
			slog.String("provider_id", provider.ID),
			slog.String("method", method),
			slog.String("url", req.URL.Redacted()),
			slog.Int("attempt", attempt),
			slog.Duration("retry_after", retryDelay),
		)

		resp.Body.Close()
		err = utils.SleepWithContext(ctx, retryDelay)
		if err != nil {
			return nil, err
		}
	}

	return nil, errors.New("scim request retry attempts exceeded")
}

func scimRetryDelay(retryAfter string, attempt int) time.Duration {
	// Back off exponentially unless the provider names a delay
	delay := 500 * time.Millisecond * (time.Duration(1) << (attempt - 1)) //nolint:gosec // attempt is bounded 1-3
	if seconds, err := strconv.Atoi(retryAfter); err == nil {
		delay = time.Duration(seconds) * time.Second
	} else if t, err := http.ParseTime(retryAfter); err == nil && time.Until(t) > 0 {
		delay = time.Until(t)
	}
	return delay
}

func scimURL(endpoint, p string, queryParams map[string]string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("invalid scim endpoint: %w", err)
	}

	// JoinPath keeps the escaping of p, where assigning Path would escape an already escaped resource ID a second time
	u = u.JoinPath(p) //nolint:gosec // G125 false positive: the callers escape the resource ID in p

	q := u.Query()
	for key, value := range queryParams {
		q.Set(key, value)
	}
	u.RawQuery = q.Encode()

	return u.String(), nil
}

func ensureScimStatus(ctx context.Context, resp *http.Response, provider ServiceProvider, allowedStatuses ...int) error {
	if slices.Contains(allowedStatuses, resp.StatusCode) {
		return nil
	}

	body := readScimErrorBody(resp.Body)

	slog.ErrorContext(ctx, "SCIM request failed",
		slog.String("provider_id", provider.ID),
		slog.String("method", resp.Request.Method),
		slog.String("url", resp.Request.URL.Redacted()),
		slog.Int("status", resp.StatusCode),
		slog.String("response_body", body),
	)

	// The errors of a sync are kept until it ends, so the body only goes to the log
	return fmt.Errorf("scim request failed with status %d", resp.StatusCode)
}

func readScimErrorBody(body io.Reader) string {
	payload, err := io.ReadAll(io.LimitReader(body, scimErrorBodyLimit))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(payload))
}
