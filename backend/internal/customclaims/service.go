package customclaims

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
)

type Service struct {
	db *gorm.DB
	// appConfig supplies the user field rules, nil skips them
	appConfig appconfig.AppConfigResolver
}

// idType is the type of the id used to identify the user or user group
type idType string

const (
	ownerUser      idType = "user_id"
	ownerUserGroup idType = "user_group_id"
)

// UpdateCustomClaimsForUser replaces the custom claims of a user
func (s *Service) UpdateCustomClaimsForUser(ctx context.Context, userID string, claims []CustomClaimCreateDto) ([]model.CustomClaim, error) {
	return s.changeCustomClaims(ctx, ownerUser, userID, func([]CustomClaimCreateDto) ([]CustomClaimCreateDto, error) { return claims, nil })
}

// UpdateCustomClaimsForUserGroup replaces the custom claims of a user group
func (s *Service) UpdateCustomClaimsForUserGroup(ctx context.Context, userGroupID string, claims []CustomClaimCreateDto) ([]model.CustomClaim, error) {
	return s.changeCustomClaims(ctx, ownerUserGroup, userGroupID, func([]CustomClaimCreateDto) ([]CustomClaimCreateDto, error) { return claims, nil })
}

// changeCustomClaims applies a change to the current custom claims of a user or user group in the transaction that saves them, so concurrent changes can't undo each other
func (s *Service) changeCustomClaims(ctx context.Context, ownerType idType, ownerID string, change func(claims []CustomClaimCreateDto) ([]CustomClaimCreateDto, error)) ([]model.CustomClaim, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	updatedClaims, err := s.changeCustomClaimsInTx(ctx, tx, ownerType, ownerID, change)
	if err != nil {
		return nil, err
	}

	return updatedClaims, tx.Commit().Error
}

// changeCustomClaimsInTx is changeCustomClaims within the caller's transaction
func (s *Service) changeCustomClaimsInTx(ctx context.Context, tx *gorm.DB, ownerType idType, ownerID string, change func(claims []CustomClaimCreateDto) ([]CustomClaimCreateDto, error)) ([]model.CustomClaim, error) {
	// Reject missing owners before replacing claims so invalid IDs cannot appear successful
	if err := lockCustomClaimOwner(ctx, tx, ownerType, ownerID); err != nil {
		return nil, err
	}

	// Compute the new claims from the ones saved while the owner is locked
	var currentClaims []model.CustomClaim
	err := tx.
		WithContext(ctx).
		Where(string(ownerType)+" = ?", ownerID).
		Find(&currentClaims).
		Error
	if err != nil {
		return nil, err
	}
	claims := make([]CustomClaimCreateDto, len(currentClaims))
	for i, claim := range currentClaims {
		claims[i] = CustomClaimCreateDto{Key: claim.Key, Value: claim.Value}
	}
	newClaims, err := change(claims)
	if err != nil {
		return nil, err
	}
	if ownerType == ownerUser {
		if err := s.validateUserFields(ctx, claims, newClaims); err != nil {
			return nil, err
		}
	}

	return s.updateCustomClaimsInternal(ctx, ownerType, ownerID, newClaims, tx)
}

// UpdateUserFieldValues sets the values of the custom fields a user may edit and keeps the user's other claims, an empty value deletes the claim
// At signup requireAllRequired demands every required editable field, and ALLOW_OWN_ACCOUNT_EDIT does not apply
// Without a transaction it runs in one of its own
func (s *Service) UpdateUserFieldValues(ctx context.Context, cfg *appconfig.AppConfigModel, userID string, values map[string]string, requireAllRequired bool, tx *gorm.DB) ([]model.CustomClaim, error) {
	fields := cfg.ParsedUserFields()
	if !requireAllRequired {
		var err error
		fields, err = fields.ForUser(ctx, cmp.Or(tx, s.db), userID)
		if err != nil {
			return nil, err
		}
	}
	allowEdit := cfg.AllowOwnAccountEdit.IsTrue() || requireAllRequired
	keys := slices.Sorted(maps.Keys(values))
	for _, key := range keys {
		if field, ok := fields.Lookup(key); !ok || !field.UserCanEdit(allowEdit) {
			return nil, apperror.InvalidField(key, "not_editable", "cannot be edited")
		}
	}
	if requireAllRequired {
		for _, field := range fields.Custom() {
			if field.Required && field.UserCanEdit(true) && values[field.Key] == "" {
				return nil, apperror.MissingField(field.Key)
			}
		}
	}
	if len(values) == 0 {
		var claims []model.CustomClaim
		return claims, cmp.Or(tx, s.db).WithContext(ctx).Where("user_id = ?", userID).Find(&claims).Error
	}

	change := func(claims []CustomClaimCreateDto) ([]CustomClaimCreateDto, error) {
		merged := make([]CustomClaimCreateDto, 0, len(claims)+len(values))
		for _, claim := range claims {
			if _, ok := values[claim.Key]; !ok {
				merged = append(merged, claim)
			}
		}
		for _, key := range keys {
			if values[key] != "" {
				merged = append(merged, CustomClaimCreateDto{Key: key, Value: values[key]})
			}
		}
		return merged, nil
	}
	if tx == nil {
		return s.changeCustomClaims(ctx, ownerUser, userID, change)
	}
	return s.changeCustomClaimsInTx(ctx, tx, ownerUser, userID, change)
}

// validateUserFields checks the changed values of the defined user fields and that no required field is cleared
// Unchanged values are kept even when they no longer match the field
func (s *Service) validateUserFields(ctx context.Context, current, updated []CustomClaimCreateDto) error {
	if s.appConfig == nil {
		return nil
	}
	cfg, err := s.appConfig.GetConfig(ctx)
	if err != nil {
		return err
	}

	fields := cfg.ParsedUserFields()
	currentValues := make(map[string]string, len(current))
	for _, claim := range current {
		currentValues[claim.Key] = claim.Value
	}
	updatedValues := make(map[string]string, len(updated))
	for _, claim := range updated {
		updatedValues[claim.Key] = claim.Value
		field, ok := fields.Lookup(claim.Key)
		if !ok {
			continue
		}
		if oldValue, exists := currentValues[claim.Key]; exists && oldValue == claim.Value {
			continue
		}
		if err := field.ValidateValue(claim.Value); err != nil {
			return apperror.InvalidField(claim.Key, "invalid_format", err.Error())
		}
	}

	for _, field := range fields.Custom() {
		if field.Required && currentValues[field.Key] != "" && updatedValues[field.Key] == "" {
			return apperror.MissingField(field.Key)
		}
	}
	return nil
}

// lockCustomClaimOwner locks the owner of the claims, so concurrent replacements of its claims run one after the other
// The unique constraint on the claims cannot catch two rows with the same key, since one of the owner columns is always NULL and NULLs never conflict
func lockCustomClaimOwner(ctx context.Context, tx *gorm.DB, ownerType idType, ownerID string) error {
	// Select the owner model and corresponding client-safe not-found error
	var (
		target   any
		notFound error
	)
	switch ownerType {
	case ownerUser:
		target = &model.User{}
		notFound = apperror.UserNotFound()
	case ownerUserGroup:
		target = &model.UserGroup{}
		notFound = apperror.NotFound("User group")
	default:
		return fmt.Errorf("unsupported custom claim owner type %q", ownerType)
	}

	// Lock the owner in the active transaction before changing its claims
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
		Select("id").
		First(target, "id = ?", ownerID).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return notFound
	}

	return err
}

// updateCustomClaimsInternal keeps claim replacements within the caller's transaction
func (s *Service) updateCustomClaimsInternal(ctx context.Context, idType idType, value string, claims []CustomClaimCreateDto, tx *gorm.DB) ([]model.CustomClaim, error) {
	// Reject duplicate keys before changing persisted claims
	seenKeys := make(map[string]struct{})
	for _, claim := range claims {
		if _, ok := seenKeys[claim.Key]; ok {
			return nil, apperror.DuplicateClaim(claim.Key)
		}
		seenKeys[claim.Key] = struct{}{}
	}

	var existingClaims []model.CustomClaim
	err := tx.
		WithContext(ctx).
		Where(string(idType), value).
		Find(&existingClaims).
		Error
	if err != nil {
		return nil, err
	}

	// Remove stale claims before applying the requested replacement set
	for _, existingClaim := range existingClaims {
		found := false
		for _, claim := range claims {
			if claim.Key == existingClaim.Key {
				found = true
				break
			}
		}

		if !found {
			err = tx.
				WithContext(ctx).
				Delete(&existingClaim).
				Error
			if err != nil {
				return nil, err
			}
		}
	}

	// Reject reserved keys and persist each requested claim
	for _, claim := range claims {
		if common.IsReservedCustomClaim(claim.Key) {
			return nil, apperror.ReservedClaim(claim.Key)
		}
		customClaim := model.CustomClaim{
			Key:   claim.Key,
			Value: claim.Value,
		}

		switch idType {
		case ownerUser:
			customClaim.UserID = &value
		case ownerUserGroup:
			customClaim.UserGroupID = &value
		}

		// Preserve claim identity when updating an existing owner and key pair
		err = tx.
			WithContext(ctx).
			Where(string(idType)+" = ? AND key = ?", value, claim.Key).
			Assign(&customClaim).
			FirstOrCreate(&model.CustomClaim{}).
			Error
		if err != nil {
			return nil, err
		}
	}

	// Return the persisted replacement set to the caller
	var updatedClaims []model.CustomClaim
	err = tx.
		WithContext(ctx).
		Where(string(idType)+" = ?", value).
		Find(&updatedClaims).
		Error
	if err != nil {
		return nil, err
	}

	return updatedClaims, nil
}

// GetCustomClaimsForUserWithUserGroups returns the custom claims of a user followed by those of the user's groups in group name order
// A key the user sets shadows that key in every group, unless PREFER_GROUP_CUSTOM_CLAIMS is on and the groups shadow the user's value, while a key set by several groups is returned once per group so the caller can merge the values
func (s *Service) GetCustomClaimsForUserWithUserGroups(ctx context.Context, userID string, tx *gorm.DB) ([]model.CustomClaim, error) {
	// Get the custom claims of the user
	var customClaims []model.CustomClaim
	err := tx.
		WithContext(ctx).
		Where("user_id = ?", userID).
		Find(&customClaims).
		Error
	if err != nil {
		return nil, err
	}

	// Get all user groups of the user, ordered by name so merged values come out in a stable order
	var userGroupsOfUser []model.UserGroup
	err = tx.
		WithContext(ctx).
		Preload("CustomClaims").
		Joins("JOIN user_groups_users ON user_groups_users.user_group_id = user_groups.id").
		Where("user_groups_users.user_id = ?", userID).
		Order("user_groups.name").
		Find(&userGroupsOfUser).Error
	if err != nil {
		return nil, err
	}

	preferGroups := false
	if s.appConfig != nil {
		cfg, err := s.appConfig.GetConfig(ctx)
		if err != nil {
			return nil, err
		}
		preferGroups = cfg.PreferGroupCustomClaims.IsTrue()
	}

	// Whichever side wins a key, the other side's values for it are dropped
	var groupClaims []model.CustomClaim
	for _, userGroup := range userGroupsOfUser {
		groupClaims = append(groupClaims, userGroup.CustomClaims...)
	}
	winners, others := customClaims, groupClaims
	if preferGroups {
		winners, others = groupClaims, customClaims
	}
	winnerKeys := make(map[string]struct{}, len(winners))
	for _, claim := range winners {
		winnerKeys[claim.Key] = struct{}{}
	}
	others = slices.DeleteFunc(slices.Clone(others), func(claim model.CustomClaim) bool {
		_, set := winnerKeys[claim.Key]
		return set
	})
	if preferGroups {
		return append(others, winners...), nil
	}
	return append(winners, others...), nil
}

// GetSuggestions returns a list of custom claim keys that have been used before
func (s *Service) GetSuggestions(ctx context.Context) ([]string, error) {
	var customClaimsKeys []string

	err := s.db.
		WithContext(ctx).
		Model(&model.CustomClaim{}).
		Group("key").
		Order("COUNT(*) DESC").
		Pluck("key", &customClaimsKeys).Error

	return customClaimsKeys, err
}
