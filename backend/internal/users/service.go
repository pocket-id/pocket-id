package users

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"path"
	"slices"
	"time"
	"uuid"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/backchannellogout"
	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/customclaims"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/emailverification"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	profilepicture "github.com/pocket-id/pocket-id/backend/internal/utils/image"
)

type Service struct {
	db                *gorm.DB
	customClaims      CustomClaimUpdater
	appAssets         AppAssetProvider
	scimSyncScheduler ScimSyncScheduler
	backchannelLogout *backchannellogout.Service
	sessions          SessionTerminator
	fileStorage       storage.FileStorage
	cacheStorage      storage.FileStorage
	emailVerification EmailVerificationSender
	ownAccountLimiter OwnAccountLimiter
	auditLog          AuditLogger
	pocketIDClients   PocketIDClients
}

// ownEmailChange records how a user's change of their own email is handled once the update is committed
type ownEmailChange struct {
	// applied is set when the new email replaced the current one right away
	applied bool
	// deferred holds the new email when it only replaces the current one after the user confirms it
	deferred *string
}

func newService(deps Dependencies) *Service {
	return &Service{
		db:                deps.DB,
		customClaims:      deps.CustomClaims,
		appAssets:         deps.AppAssets,
		scimSyncScheduler: deps.ScimSync,
		backchannelLogout: deps.BackchannelLogout,
		sessions:          deps.Sessions,
		fileStorage:       deps.FileStorage,
		cacheStorage:      deps.CacheStorage,
		emailVerification: deps.EmailVerification,
		ownAccountLimiter: deps.OwnAccountLimiter,
		auditLog:          deps.AuditLog,
		pocketIDClients:   deps.PocketIDClients,
	}
}

// userFilter narrows down a list of users, where an empty field doesn't filter
type userFilter struct {
	search string
	// inGroup and notInGroup are IDs of groups
	inGroup    string
	notInGroup string
}

func (s *Service) ListUsers(ctx context.Context, filter userFilter, listRequestOptions utils.ListRequestOptions) ([]model.User, utils.PaginationResponse, error) {
	var users []model.User
	query := s.db.WithContext(ctx).
		Model(&model.User{}).
		Preload("UserGroups").
		Preload("CustomClaims")

	if filter.search != "" {
		// Emails and usernames ignore case on their own, names only do on SQLite
		query = query.Where(
			"email LIKE @pattern OR username LIKE @pattern OR LOWER(first_name) LIKE LOWER(@pattern) OR LOWER(last_name) LIKE LOWER(@pattern) OR LOWER(display_name) LIKE LOWER(@pattern)",
			sql.Named("pattern", "%"+filter.search+"%"))
	}
	if filter.inGroup != "" {
		query = query.Where("id IN (SELECT user_id FROM user_groups_users WHERE user_group_id = ?)", filter.inGroup)
	}
	if filter.notInGroup != "" {
		query = query.Where("id NOT IN (SELECT user_id FROM user_groups_users WHERE user_group_id = ?)", filter.notInGroup)
	}

	// Membership is an any-of filter applied before counting and pagination
	if values := listRequestOptions.Filters["userGroups"]; len(values) > 0 {
		groupIDs := make([]string, 0, len(values))
		for _, value := range values {
			id, ok := value.(string)
			if !ok || id == "" {
				return nil, utils.PaginationResponse{}, apperror.InvalidField("filters[userGroups]", "type", "must contain group IDs")
			}
			groupIDs = append(groupIDs, id)
		}
		membership := s.db.Table("user_groups_users").
			Select("user_id").
			Where("user_group_id IN ?", groupIDs)
		query = query.Where("users.id IN (?)", membership)
	}

	pagination, err := utils.PaginateFilterAndSort(listRequestOptions, query, &users)

	return users, pagination, err
}

func (s *Service) GetUser(ctx context.Context, userID string) (model.User, error) {
	return s.getUserInternal(ctx, userID, s.db)
}

func (s *Service) getUserInternal(ctx context.Context, userID string, tx *gorm.DB) (model.User, error) {
	var user model.User
	err := tx.
		WithContext(ctx).
		Preload("UserGroups").
		Preload("CustomClaims").
		Where("id = ?", userID).
		First(&user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, apperror.UserNotFound()
	}
	return user, err
}

// GetAccount returns a user without their groups and custom claims
func (s *Service) GetAccount(ctx context.Context, userID string) (user model.User, err error) {
	err = s.db.WithContext(ctx).First(&user, "id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, apperror.UserNotFound()
	}
	return user, err
}

func (s *Service) GetProfilePicture(ctx context.Context, userID string) (io.ReadCloser, int64, error) {
	// Validate the user ID to prevent directory traversal
	_, err := uuid.Parse(userID)
	if err != nil {
		return nil, 0, apperror.InvalidUserID()
	}

	user, err := s.GetAccount(ctx, userID)
	if err != nil {
		return nil, 0, err
	}

	profilePicturePath := path.Join("profile-pictures", userID+".png")

	// Try custom profile picture
	file, size, err := s.fileStorage.Open(ctx, profilePicturePath)
	if err == nil {
		return file, size, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, 0, err
	}

	// Try default global profile picture
	reader, size, _, err := s.appAssets.GetAsset(ctx, "default-profile-picture")
	if err == nil {
		return reader, size, nil
	}
	if !apperror.IsCode(err, apperror.CodeImageNotFound) {
		return nil, 0, err
	}

	// Try cached default for initials
	initials := profilepicture.Initials(user.FirstName, user.LastName, user.Username)
	defaultPicturePath := path.Join("profile-pictures", initials+".png")
	file, size, err = s.cacheStorage.Open(ctx, defaultPicturePath)
	if err == nil {
		return file, size, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, 0, err
	}

	// Create and return generated default with initials
	defaultPicture, err := profilepicture.CreateDefaultProfilePicture(initials)
	if err != nil {
		return nil, 0, err
	}

	// Save the default picture for future use (in a goroutine to avoid blocking)
	defaultPictureBytes := defaultPicture.Bytes()
	//#nosec G118 - We use a background context as this is running in background
	// nolint:contextcheck
	background.Go(func() {
		// Use bytes.NewReader because we need an io.ReadSeeker
		rErr := s.cacheStorage.Save(context.Background(), defaultPicturePath, bytes.NewReader(defaultPictureBytes))
		if rErr != nil {
			slog.Error("Failed to cache default profile picture", slog.String("initials", initials), slog.Any("error", rErr))
		}
	})

	return io.NopCloser(bytes.NewReader(defaultPictureBytes)), int64(len(defaultPictureBytes)), nil
}

func (s *Service) GetUserGroups(ctx context.Context, userID string) ([]model.UserGroup, error) {
	var user model.User
	err := s.db.
		WithContext(ctx).
		Preload("UserGroups").
		Where("id = ?", userID).
		First(&user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperror.UserNotFound()
	}
	if err != nil {
		return nil, err
	}
	return user.UserGroups, nil
}

// requireAdminAccessFor rejects a principal without admin access that acts on an admin, since changing an admin's account would hand over their access
func (s *Service) requireAdminAccessFor(ctx context.Context, principal authz.Principal, userID string) error {
	// An ID that names no user must not get through either, because sessions and tokens are also kept for clients under IDs of their own
	var user model.User
	err := s.db.WithContext(ctx).Select("is_admin").First(&user, "id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.UserNotFound()
	}
	if err != nil {
		return fmt.Errorf("failed to check whether the user is an admin: %w", err)
	}
	if !user.IsAdmin {
		return nil
	}
	return principal.RequireAdminAccess()
}

// UpdateProfilePicture converts the image into the user's square profile picture
// The source mark is stored in the picture for syncProfilePicture, and is empty for a picture that was uploaded
func (s *Service) UpdateProfilePicture(ctx context.Context, userID string, file io.ReadSeeker, sourceMark []byte) error {
	// Validate the user ID to prevent directory traversal
	_, err := uuid.Parse(userID)
	if err != nil {
		return apperror.InvalidUserID()
	}

	if _, err := s.GetAccount(ctx, userID); err != nil {
		return err
	}

	// Convert the image to a smaller square image
	profilePicture, err := profilepicture.CreateProfilePicture(ctx, file)
	if errors.Is(err, profilepicture.ErrInvalidImage) {
		return apperror.InvalidImage(err)
	}
	if err != nil {
		return err
	}

	profilePicturePath := path.Join("profile-pictures", userID+".png")
	err = s.fileStorage.Save(ctx, profilePicturePath, io.MultiReader(
		io.LimitReader(profilePicture, profilepicture.SourceMarkOffset),
		bytes.NewReader(sourceMark),
		profilePicture,
	))
	if err != nil {
		return err
	}

	return nil
}

// syncProfilePicture saves the picture of an external directory as the user's profile picture, unless the stored one was already made from it
func (s *Service) syncProfilePicture(ctx context.Context, userID string, picture []byte) error {
	sourceMark := profilepicture.SourceMark(picture)

	// A picture that is missing, can't be read or was uploaded in the meantime is replaced
	stored, err := s.fileStorage.OpenRange(ctx, path.Join("profile-pictures", userID+".png"), profilepicture.SourceMarkOffset, int64(len(sourceMark)))
	if err == nil {
		defer stored.Close()
		storedMark, err := io.ReadAll(stored)
		if err == nil && bytes.Equal(storedMark, sourceMark) {
			return nil
		}
	}

	return s.UpdateProfilePicture(ctx, userID, bytes.NewReader(picture), sourceMark)
}

func (s *Service) DeleteUser(ctx context.Context, dbConfig *appconfig.AppConfigModel, userID string, allowLdapDelete bool, origin auditlogs.Origin) error {
	// The user's authorizations are gone after the delete, so the clients to notify must be resolved inside the transaction
	notifyLogout := func() {}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if s.backchannelLogout != nil {
			var prepareErr error
			notifyLogout, prepareErr = s.backchannelLogout.PrepareUserNotifications(ctx, tx, []string{userID})
			if prepareErr != nil {
				// Notifications are best effort and must never block the deletion itself
				slog.ErrorContext(ctx, "Failed to prepare back-channel logout notifications for user", slog.String("userId", userID), slog.Any("error", prepareErr))
			}
		}

		return s.deleteUserInternal(ctx, dbConfig, tx, userID, allowLdapDelete, origin)
	})
	if err != nil {
		return fmt.Errorf("failed to delete user '%s': %w", userID, err)
	}
	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}
	notifyLogout()

	// A user created again with the same ID must not inherit the sessions and grants
	if s.sessions != nil {
		err = s.sessions.SignOutDeletedUser(ctx, userID)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to end the sessions of a deleted user", slog.String("userID", userID), slog.Any("error", err))
		}
	}

	// Storage operations must be executed outside of a transaction
	profilePicturePath := path.Join("profile-pictures", userID+".png")
	err = s.fileStorage.Delete(ctx, profilePicturePath)
	if err != nil && !storage.IsNotExist(err) {
		return fmt.Errorf("failed to delete profile picture for user '%s': %w", userID, err)
	}

	return nil
}

// deleteUserInternal deletes a user within an existing transaction
// Note that the caller is responsible for removing the user's profile picture from the storage layer, which must happen outside of the transaction
func (s *Service) deleteUserInternal(ctx context.Context, cfg *appconfig.AppConfigModel, tx *gorm.DB, userID string, allowLdapDelete bool, origin auditlogs.Origin) error {
	var user model.User
	err := tx.
		WithContext(ctx).
		Where("id = ?", userID).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.UserNotFound()
	}
	if err != nil {
		return fmt.Errorf("failed to load user to delete: %w", err)
	}

	// Disallow deleting the user if it is an LDAP user, LDAP is enabled, and the user is not disabled
	if !allowLdapDelete && !user.Disabled && user.LdapID != nil {
		if cfg.LdapEnabled.IsTrue() {
			return apperror.LdapUserUpdate()
		}
	}

	// Record the deletion first, so the username is kept on this entry as well
	s.auditLog.Record(ctx, auditlogs.EventAccountDeleted, origin, userID, nil, tx)
	err = s.auditLog.KeepUsername(ctx, userID, user.Username, tx)
	if err != nil {
		return fmt.Errorf("failed to keep the username in the audit log: %w", err)
	}

	err = tx.WithContext(ctx).Delete(&user).Error
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	return nil
}

func (s *Service) CreateUser(ctx context.Context, dbConfig *appconfig.AppConfigModel, input dto.UserCreateDto, origin auditlogs.Origin) (model.User, error) {
	if input.IsAdmin {
		if err := origin.Principal.RequireAdminAccess(); err != nil {
			return model.User{}, err
		}
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	user, err := s.createUserInternal(ctx, input, false, tx, dbConfig)
	if err != nil {
		return model.User{}, err
	}
	s.auditLog.Record(ctx, auditlogs.EventAccountCreated, origin, user.ID, nil, tx)

	err = tx.Commit().Error
	if err != nil {
		return model.User{}, err
	}
	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	return user, nil
}

func (s *Service) createUserInternal(ctx context.Context, input dto.UserCreateDto, isLdapSync bool, tx *gorm.DB, cfg *appconfig.AppConfigModel) (model.User, error) {
	if cfg.RequireUserEmail.IsTrue() && input.Email == nil {
		return model.User{}, apperror.MissingField("email")
	}

	// Lock the groups the user joins, like a change of a group's members does, so that change cannot remove the new membership
	var userGroups []model.UserGroup
	if len(input.UserGroupIds) > 0 {
		err := tx.
			WithContext(ctx).
			Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
			Where("id IN ?", input.UserGroupIds).
			Order("id").
			Find(&userGroups).
			Error
		if err != nil {
			return model.User{}, err
		}
	}

	user := model.User{
		FirstName:     input.FirstName,
		LastName:      input.LastName,
		DisplayName:   input.DisplayName,
		Email:         input.Email,
		EmailVerified: input.EmailVerified,
		Username:      input.Username,
		IsAdmin:       input.IsAdmin,
		Locale:        input.Locale,
		Disabled:      input.Disabled,
		UserGroups:    userGroups,
	}
	if input.ID != "" {
		user.ID = input.ID
	}
	if input.LdapID != "" {
		user.LdapID = &input.LdapID
	}

	err := tx.WithContext(ctx).Omit("UserGroups.*").Create(&user).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		// Do not follow this path if we're using LDAP, as we don't want to roll-back the transaction here
		if !isLdapSync {
			tx.Rollback()
			// If we are here, the transaction is already aborted due to an error, so we pass s.db
			err = s.checkDuplicatedFields(ctx, user, s.db)
		} else {
			err = s.checkDuplicatedFields(ctx, user, tx)
		}

		return model.User{}, err
	} else if err != nil {
		return model.User{}, err
	}

	// Insert only the user ID so the preferences start at the defaults the schema sets
	err = tx.WithContext(ctx).Select("UserID").Create(&model.UserPreference{UserID: user.ID}).Error
	if err != nil {
		return model.User{}, err
	}

	// The signup and admins record the accounts they create themselves, but the LDAP sync has no request to record it with
	if isLdapSync {
		s.auditLog.Record(ctx, auditlogs.EventAccountCreated, auditlogs.LDAPSync, user.ID, nil, tx)
	}

	// Apply default groups and claims for new non-LDAP users
	if !isLdapSync {
		if len(input.UserGroupIds) == 0 {
			err = s.applyDefaultGroups(ctx, &user, tx, cfg)
			if err != nil {
				return model.User{}, err
			}
		}

		err = s.applyDefaultCustomClaims(ctx, &user, tx, cfg)
		if err != nil {
			return model.User{}, err
		}
	}

	return user, nil
}

func (s *Service) applyDefaultGroups(ctx context.Context, user *model.User, tx *gorm.DB, cfg *appconfig.AppConfigModel) error {
	var groupIDs []string
	v := cfg.SignupDefaultUserGroupIDs
	if v != "" && v != "[]" {
		err := json.Unmarshal([]byte(v), &groupIDs)
		if err != nil {
			return fmt.Errorf("invalid SignupDefaultUserGroupIDs JSON: %w", err)
		}
		if len(groupIDs) > 0 {
			// Lock the groups like for the groups given for the user
			var groups []model.UserGroup
			err = tx.WithContext(ctx).
				Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
				Where("id IN ?", groupIDs).
				Order("id").
				Find(&groups).
				Error
			if err != nil {
				return fmt.Errorf("failed to find default user groups: %w", err)
			}

			err = tx.WithContext(ctx).
				Model(user).
				Omit("UserGroups.*").
				Association("UserGroups").
				Replace(groups)
			if err != nil {
				return fmt.Errorf("failed to associate default user groups: %w", err)
			}
		}
	}
	return nil
}

func (s *Service) applyDefaultCustomClaims(ctx context.Context, user *model.User, tx *gorm.DB, cfg *appconfig.AppConfigModel) error {
	var claims []customclaims.CustomClaimCreateDto
	v := cfg.SignupDefaultCustomClaims
	if v != "" && v != "[]" {
		err := json.Unmarshal([]byte(v), &claims)
		if err != nil {
			return fmt.Errorf("invalid SignupDefaultCustomClaims JSON: %w", err)
		}
		if len(claims) > 0 {
			user.CustomClaims, err = s.customClaims.UpdateCustomClaimsForUserInternal(ctx, user.ID, claims, tx)
			if err != nil {
				return fmt.Errorf("failed to apply default custom claims: %w", err)
			}
		}
	}

	return nil
}

func (s *Service) UpdateUser(ctx context.Context, cfg *appconfig.AppConfigModel, userID string, update dto.Update[dto.UserCreateDto], updateOwnUser bool, isLdapSync bool, origin auditlogs.Origin) (model.User, error) {
	// The limiters below are actors that write to the database, so they run before the transaction locks it on SQLite, on a preview of the update computed from an unlocked read
	var current model.User
	err := s.db.WithContext(ctx).Where("id = ?", userID).First(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, apperror.UserNotFound()
	} else if err != nil {
		return model.User{}, err
	}
	preview, err := update(current)
	if err != nil {
		return model.User{}, err
	}

	// Changing the own username or email reports whether another account already has it, so it's throttled to slow down probing for existing users
	if updateOwnUser && s.ownAccountLimiter != nil {
		emailChanged := preview.Email != nil && (current.Email == nil || *current.Email != *preview.Email)
		if (current.Username != preview.Username || emailChanged) && canEditProfile(cfg, &current, true, isLdapSync) {
			allowed, retryAfter, err := s.ownAccountLimiter.Allow(ctx, userID)
			if err != nil {
				// Fail open like the rate-limit middleware, so a limiter error does not block the update
				slog.WarnContext(ctx, "Rate limiter unavailable, allowing own account change", slog.String("userID", userID), slog.Any("error", err))
			} else if !allowed {
				return model.User{}, apperror.TooManyRequests().WithRetryAfter(retryAfter)
			}
		}
	}

	// A throttled change rejects the whole update instead of saving it without the email
	sendAllowed := false
	if updateOwnUser {
		change, err := s.prepareOwnEmailChange(ctx, cfg, userID, &preview, isLdapSync, s.db)
		if err != nil {
			return model.User{}, err
		}
		if change.deferred != nil {
			err = s.emailVerification.AllowSend(ctx, userID)
			if err != nil {
				return model.User{}, err
			}
			sendAllowed = true
		}
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Lock the user and compute the update from it, so a PATCH merges onto the state it saves over
	var locked model.User
	err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userID).First(&locked).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, apperror.UserNotFound()
	} else if err != nil {
		return model.User{}, err
	}
	updatedUser, err := update(locked)
	if err != nil {
		return model.User{}, err
	}

	// Editing an admin or making someone one decides who holds admin access
	// An admin moving their own email elsewhere counts too, since a login code sent to the new address signs in with all of their access
	// An email the user may not edit is ignored by the update, so leaving it out doesn't count as removing it
	emailChanged := canEditProfile(cfg, &locked, updateOwnUser, isLdapSync) && differ(locked.Email, updatedUser.Email)
	if !isLdapSync && ((!updateOwnUser && (locked.IsAdmin || updatedUser.IsAdmin)) || (updateOwnUser && locked.IsAdmin && emailChanged)) {
		if err := origin.Principal.RequireAdminAccess(); err != nil {
			return model.User{}, err
		}
	}

	// A login code mailed to the new address signs in to the whole account, which is more than a key or token that may edit the profile was given
	if updateOwnUser && emailChanged {
		if err := origin.Principal.RequireSession(); err != nil {
			return model.User{}, err
		}
	}

	// Only an admin setting the flag can disable a user, so the previous state is only needed to detect that transition
	wasDisabled := locked.Disabled

	// A user's own email change may have to be confirmed first, so that's decided before the update is applied
	var change ownEmailChange
	if updateOwnUser {
		change, err = s.prepareOwnEmailChange(ctx, cfg, userID, &updatedUser, isLdapSync, tx)
		if err != nil {
			return model.User{}, err
		}

		// The user changed between the check above and the lock, so no send was counted for this link
		if change.deferred != nil && !sendAllowed {
			return model.User{}, apperror.TooManyRequests()
		}
	}

	_, err = s.updateUserInternal(ctx, cfg, userID, updatedUser, updateOwnUser, isLdapSync, origin, tx)
	if err != nil {
		return model.User{}, err
	}

	// The update doesn't load the user's groups and claims, which callers return along with the changed fields
	user, err := s.getUserInternal(ctx, userID, tx)
	if err != nil {
		return model.User{}, err
	}

	err = tx.Commit().Error
	if err != nil {
		return model.User{}, err
	}
	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	// A disabled user cannot sign in again, so end their sessions and grants, which re-enabling the user must not bring back, and tell their clients
	if !updateOwnUser && !wasDisabled && user.Disabled {
		s.signOutDisabledUser(ctx, userID, origin)
	}

	// The verified email stays in effect until the user confirms the new address through the emailed link
	// The other changes are already saved, so the error tells the user that only the email change could not be started
	if change.deferred != nil {
		err = s.emailVerification.RequestEmailChange(ctx, cfg, userID, *change.deferred)
		if err != nil {
			return user, apperror.EmailChangeNotStarted(err)
		}
	}

	// A user whose new email still restricts the account needs the verification link right away
	if change.applied && emailverification.IsPending(cfg, &user) {
		err = s.emailVerification.Send(ctx, cfg, userID)
		if err != nil {
			slog.WarnContext(ctx, "Failed to send the email verification message after an email change", slog.String("userID", userID), slog.Any("error", err))
		}
	}

	return user, nil
}

// prepareOwnEmailChange decides how a user's change of their own email is handled
// A deferred change keeps the current email in the update, so the new address only takes effect once the user confirms it
func (s *Service) prepareOwnEmailChange(ctx context.Context, cfg *appconfig.AppConfigModel, userID string, updatedUser *dto.UserCreateDto, isLdapSync bool, tx *gorm.DB) (ownEmailChange, error) {
	var change ownEmailChange
	if s.emailVerification == nil || updatedUser.Email == nil {
		return change, nil
	}

	// Lock the user, so the decision below still holds when the update is applied
	var user model.User
	err := tx.
		WithContext(ctx).
		Where("id = ?", userID).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return change, apperror.UserNotFound()
	}
	if err != nil {
		return change, err
	}

	// The update ignores an email the user may not edit, so there's nothing to verify then
	emailChanged := user.Email == nil || *user.Email != *updatedUser.Email
	if !emailChanged || !canEditProfile(cfg, &user, true, isLdapSync) {
		return change, nil
	}

	if !emailverification.DefersEmailChange(cfg, &user) {
		change.applied = true
		return change, nil
	}

	// The address is checked now, so the user doesn't wait for a link to find out it's taken
	taken, err := isEmailTaken(ctx, tx, user.ID, *updatedUser.Email)
	if err != nil {
		return change, err
	}
	if taken {
		return change, apperror.AlreadyInUse("email")
	}

	change.deferred = updatedUser.Email
	updatedUser.Email = user.Email
	return change, nil
}

// differ reports whether an optional value was set, replaced or removed
func differ[T comparable](previous, updated *T) bool {
	if previous == nil || updated == nil {
		return previous != updated
	}
	return *previous != *updated
}

// canEditProfile reports whether an update may change the user's personal fields, such as their name and email
// LDAP users are managed by the directory and users may be barred from editing their own account, while the LDAP sync itself can always update them
func canEditProfile(cfg *appconfig.AppConfigModel, user *model.User, updateOwnUser bool, isLdapSync bool) bool {
	if isLdapSync {
		return true
	}

	isLdapUser := user.LdapID != nil && cfg.LdapEnabled.IsTrue()
	return !isLdapUser && (!updateOwnUser || cfg.AllowOwnAccountEdit.IsTrue())
}

// canEditOwnProfilePicture reports whether a user may change their own profile picture
// Only users who may edit their own account can change it, and the directory provides an LDAP user's picture unless the override is enabled
func canEditOwnProfilePicture(cfg *appconfig.AppConfigModel, user *model.User) bool {
	isLdapUser := user.LdapID != nil && cfg.LdapEnabled.IsTrue()
	return cfg.AllowOwnAccountEdit.IsTrue() && (!isLdapUser || cfg.LdapAllowProfilePictureOverride.IsTrue())
}

// updateUserInternal updates a user within an existing transaction
func (s *Service) updateUserInternal(ctx context.Context, cfg *appconfig.AppConfigModel, userID string, updatedUser dto.UserCreateDto, updateOwnUser bool, isLdapSync bool, origin auditlogs.Origin, tx *gorm.DB) (model.User, error) {
	var user model.User
	err := tx.
		WithContext(ctx).
		Where("id = ?", userID).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, apperror.UserNotFound()
	}
	if err != nil {
		return model.User{}, err
	}

	// A user who has no email, because the setting was turned on later, can still be changed or disabled
	// The LDAP sync keeps the stored email when the directory has none
	if cfg.RequireUserEmail.IsTrue() && updatedUser.Email == nil && user.Email != nil && !isLdapSync {
		return model.User{}, apperror.MissingField("email")
	}

	wasAdmin, wasDisabled := user.IsAdmin, user.Disabled
	var emailChange auditlogs.Data
	if !canEditProfile(cfg, &user, updateOwnUser, isLdapSync) {
		// Restricted update: Only locale can be changed when:
		// - User is from LDAP, OR
		// - User is editing their own account but global setting disallows self-editing
		user.Locale = updatedUser.Locale
	} else {
		// Full update: Allow updating all personal fields
		user.FirstName = updatedUser.FirstName
		user.LastName = updatedUser.LastName
		user.DisplayName = updatedUser.DisplayName
		user.Username = updatedUser.Username
		user.Locale = updatedUser.Locale

		if differ(user.Email, updatedUser.Email) {
			emailChange = auditlogs.Data{}
			if user.Email != nil {
				emailChange["previousEmail"] = *user.Email
			}
			if updatedUser.Email != nil {
				emailChange["email"] = *updatedUser.Email

				// A new email has to be verified again
				user.EmailVerified = cfg.EmailsVerified.IsTrue()
				user.EmailUnconfirmed = updateOwnUser
			}
		}

		user.Email = updatedUser.Email

		// Admin-only fields: Only allow updates when not updating own account
		if !updateOwnUser {
			user.IsAdmin = updatedUser.IsAdmin
			user.EmailVerified = updatedUser.EmailVerified
			user.Disabled = updatedUser.Disabled
		}
	}

	// A verified account is no longer deleted for missing the signup verification deadline and may get login codes by email
	if user.EmailVerified {
		user.EmailVerificationDeadline = nil
		user.EmailUnconfirmed = false
	}

	user.UpdatedAt = new(datatype.DateTime(time.Now()))

	err = tx.
		WithContext(ctx).
		Save(&user).
		Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		// Do not follow this path if we're using LDAP, as we don't want to roll-back the transaction here
		if !isLdapSync {
			tx.Rollback()
			// If we are here, the transaction is already aborted due to an error, so we pass s.db
			err = s.checkDuplicatedFields(ctx, user, s.db)
		} else {
			err = s.checkDuplicatedFields(ctx, user, tx)
		}

		return user, err
	} else if err != nil {
		return user, err
	}

	if emailChange != nil {
		s.auditLog.Record(ctx, auditlogs.EventEmailChanged, origin, userID, emailChange, tx)
	}
	if user.IsAdmin != wasAdmin {
		event := auditlogs.EventAdminRevoked
		if user.IsAdmin {
			event = auditlogs.EventAdminGranted
		}
		s.auditLog.Record(ctx, event, origin, userID, nil, tx)
	}
	if user.Disabled != wasDisabled {
		event := auditlogs.EventAccountEnabled
		if user.Disabled {
			event = auditlogs.EventAccountDisabled
		}
		s.auditLog.Record(ctx, event, origin, userID, nil, tx)
	}

	return user, nil
}

// GetPreferences returns the user's preferences
func (s *Service) GetPreferences(ctx context.Context, userID string) (preference model.UserPreference, err error) {
	err = s.db.WithContext(ctx).Where("user_id = ?", userID).First(&preference).Error
	return preference, err
}

// UpdatePreferences applies the update to the user's preferences
func (s *Service) UpdatePreferences(ctx context.Context, principal authz.Principal, update dto.Update[dto.UserPreferencesDto]) (model.UserPreference, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Lock the row so a PATCH merges onto the state it saves over
	var preference model.UserPreference
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Where("user_id = ?", principal.UserID).First(&preference).Error
	if err != nil {
		return model.UserPreference{}, err
	}

	// Apply the update to the locked row
	updated, err := update(preference)
	if err != nil {
		return model.UserPreference{}, err
	}

	// Emailed login codes open the whole account to whoever reads the mailbox, which is more than a key or token that may edit the profile was given
	if differ(preference.EmailLoginCodes, updated.EmailLoginCodes) {
		err = principal.RequireSession()
		if err != nil {
			return model.UserPreference{}, err
		}
	}

	preference.SignInNotifications = updated.SignInNotifications
	preference.APIKeyExpiryEmails = updated.APIKeyExpiryEmails
	preference.EmailLoginCodes = updated.EmailLoginCodes
	preference.PinnedApps = updated.PinnedApps
	preference.BackupPasskeyReminderDismissedAt = updated.BackupPasskeyReminderDismissedAt
	err = tx.WithContext(ctx).Save(&preference).Error
	if err != nil {
		return model.UserPreference{}, err
	}

	return preference, tx.Commit().Error
}

func (s *Service) UpdateUserGroups(ctx context.Context, id string, userGroupIds []string, origin auditlogs.Origin) (user model.User, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Lock the groups the user leaves or joins, like a change of a group's members does, so neither change puts back a membership the other one removed
	err = lockGroupsOfUser(ctx, tx, id, userGroupIds)
	if err != nil {
		return model.User{}, err
	}

	user, err = s.getUserInternal(ctx, id, tx)
	if err != nil {
		return model.User{}, err
	}

	// Remember the current groups, because the groups the user leaves change their membership too
	previousGroups := slices.Clone(user.UserGroups)

	// Fetch the groups based on userGroupIds
	var groups []model.UserGroup
	if len(userGroupIds) > 0 {
		err := tx.
			WithContext(ctx).
			Where("id IN (?)", userGroupIds).
			Find(&groups).
			Error
		if err != nil {
			return model.User{}, err
		}
	}

	// Replace the current groups with the new set of groups
	err = tx.
		WithContext(ctx).
		Model(&user).
		Omit("UserGroups.*").
		Association("UserGroups").
		Replace(groups)
	if err != nil {
		return model.User{}, err
	}

	joined, left := utils.Changes(previousGroups, groups, func(group model.UserGroup) string { return group.ID })

	// Adding an admin to a group lets its clients act for them, which needs admin access when one of the clients may use Pocket ID's own API
	joinedGroupIDs := make([]string, len(joined))
	for i, group := range joined {
		joinedGroupIDs[i] = group.ID
	}
	err = s.pocketIDClients.RequireAdminAccessForNewMembers(ctx, tx, origin.Principal, joinedGroupIDs, []string{id})
	if err != nil {
		return model.User{}, err
	}

	for _, group := range joined {
		s.auditLog.Record(ctx, auditlogs.EventGroupMemberAdded, origin, id, auditlogs.Data{"groupID": group.ID, "groupName": group.FriendlyName}, tx)
	}
	for _, group := range left {
		s.auditLog.Record(ctx, auditlogs.EventGroupMemberRemoved, origin, id, auditlogs.Data{"groupID": group.ID, "groupName": group.FriendlyName}, tx)
	}

	err = tx.Commit().Error
	if err != nil {
		return model.User{}, err
	}

	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	// Losing a group can revoke access to group-restricted clients, so tell those clients to end the user's sessions
	if s.backchannelLogout != nil && len(left) > 0 {
		s.backchannelLogout.NotifyLostGroupAccess(ctx, []string{id}, "")
	}

	return user, nil
}

// lockGroupsOfUser locks the current groups of the user and the requested ones, ordered by ID so concurrent calls do not deadlock
// It locks again until it holds every current group, since the user may have joined another group before the first locks were taken
// Those later locks are out of order, but they are only needed in that rare case, and Postgres aborts one of the transactions should they deadlock
func lockGroupsOfUser(ctx context.Context, tx *gorm.DB, userID string, requestedGroupIDs []string) error {
	locked := map[string]struct{}{}
	toLock := slices.Clone(requestedGroupIDs)
	for {
		var currentGroupIDs []string
		err := tx.WithContext(ctx).Table("user_groups_users").Where("user_id = ?", userID).Pluck("user_group_id", &currentGroupIDs).Error
		if err != nil {
			return err
		}
		toLock = slices.DeleteFunc(append(toLock, currentGroupIDs...), func(id string) bool {
			_, ok := locked[id]
			return ok
		})
		if len(toLock) == 0 {
			return nil
		}

		err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Select("id").Where("id IN ?", toLock).Order("id").Find(&[]model.UserGroup{}).Error
		if err != nil {
			return err
		}
		for _, id := range toLock {
			locked[id] = struct{}{}
		}
		toLock = nil
	}
}

func (s *Service) checkDuplicatedFields(ctx context.Context, user model.User, tx *gorm.DB) error {
	if user.Email != nil {
		taken, err := isEmailTaken(ctx, tx, user.ID, *user.Email)
		if err != nil {
			return err
		}
		if taken {
			return apperror.AlreadyInUse("email")
		}
	}

	var result struct {
		Found bool
	}
	err := tx.
		WithContext(ctx).
		Raw(`SELECT EXISTS(SELECT 1 FROM users WHERE id != ? AND username = ?) AS found`, user.ID, user.Username).
		First(&result).
		Error
	if err != nil {
		return err
	}
	if result.Found {
		return apperror.AlreadyInUse("username")
	}

	return nil
}

// ResetProfilePicture deletes a user's custom profile picture
func (s *Service) ResetProfilePicture(ctx context.Context, userID string) error {
	// Validate the user ID to prevent directory traversal
	_, err := uuid.Parse(userID)
	if err != nil {
		return apperror.InvalidUserID()
	}

	_, err = s.GetAccount(ctx, userID)
	if err != nil {
		return err
	}

	profilePicturePath := path.Join("profile-pictures", userID+".png")
	err = s.fileStorage.Delete(ctx, profilePicturePath)
	if err != nil {
		return fmt.Errorf("failed to delete profile picture: %w", err)
	}
	return nil
}

// signOutDisabledUser ends every session and grant of a user who was just disabled and tells their clients
// It must be called after the disable has been committed, and logs instead of failing because the user is already disabled
func (s *Service) signOutDisabledUser(ctx context.Context, userID string, origin auditlogs.Origin) {
	if s.sessions != nil {
		err := s.sessions.SignOutEverywhere(ctx, userID, origin)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to end the sessions of a disabled user", slog.String("userID", userID), slog.Any("error", err))
		}
	}
}

// disableUserInternal disables a user within an existing transaction
func (s *Service) disableUserInternal(ctx context.Context, tx *gorm.DB, userID string, origin auditlogs.Origin) error {
	// Only a user who is still enabled is changed, so the audit entry is recorded once
	result := tx.
		WithContext(ctx).
		Model(&model.User{}).
		Where("id = ? AND disabled = ?", userID, false).
		Updates(map[string]any{
			"disabled":   true,
			"updated_at": datatype.DateTime(time.Now()),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		s.auditLog.Record(ctx, auditlogs.EventAccountDisabled, origin, userID, nil, tx)
	}

	return nil
}

// isEmailTaken reports whether a user other than the given one already uses the email
func isEmailTaken(ctx context.Context, tx *gorm.DB, userID, email string) (bool, error) {
	var result struct {
		Found bool
	}
	err := tx.
		WithContext(ctx).
		Raw(`SELECT EXISTS(SELECT 1 FROM users WHERE id != ? AND email = ?) AS found`, userID, email).
		First(&result).
		Error
	return result.Found, err
}
