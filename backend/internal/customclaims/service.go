package customclaims

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
)

type Service struct {
	db *gorm.DB
}

// isReservedClaim checks if a claim key is reserved e.g. email, preferred_username
func isReservedClaim(key string) bool {
	reserved := []string{"given_name", "family_name", "name", "email", "email_verified", "preferred_username", "display_name", "picture", "groups"}
	return common.ContainsClaimName(reserved, key) || common.IsProtocolClaim(key)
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
	claims, err = change(claims)
	if err != nil {
		return nil, err
	}

	updatedClaims, err := s.updateCustomClaimsInternal(ctx, ownerType, ownerID, claims, tx)
	if err != nil {
		return nil, err
	}

	err = tx.Commit().Error
	if err != nil {
		return nil, err
	}

	return updatedClaims, nil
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
		if isReservedClaim(claim.Key) {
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

// GetCustomClaimsForUserWithUserGroups returns the custom claims of a user and all user groups the user is a member of, prioritizing the user's claims over user group claims with the same key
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

	// Store user's claims in a map to prioritize and prevent duplicates
	claimsMap := make(map[string]model.CustomClaim)
	for _, claim := range customClaims {
		claimsMap[claim.Key] = claim
	}

	// Get all user groups of the user
	var userGroupsOfUser []model.UserGroup
	err = tx.
		WithContext(ctx).
		Preload("CustomClaims").
		Joins("JOIN user_groups_users ON user_groups_users.user_group_id = user_groups.id").
		Where("user_groups_users.user_id = ?", userID).
		Find(&userGroupsOfUser).Error
	if err != nil {
		return nil, err
	}

	// Add only non-duplicate custom claims from user groups
	for _, userGroup := range userGroupsOfUser {
		for _, groupClaim := range userGroup.CustomClaims {
			// Only add claim if it does not exist in the user's claims
			if _, exists := claimsMap[groupClaim.Key]; !exists {
				claimsMap[groupClaim.Key] = groupClaim
			}
		}
	}

	// Convert the claimsMap back to a slice
	finalClaims := make([]model.CustomClaim, 0, len(claimsMap))
	for _, claim := range claimsMap {
		finalClaims = append(finalClaims, claim)
	}

	return finalClaims, nil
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
