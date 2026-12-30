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

// maxClaimsPerOwner bounds the claims of a user or user group, because saving 20,000 of them took 47 seconds, in which every other write of a SQLite instance waits
const maxClaimsPerOwner = 1000

// maxClaimsSize bounds the keys and values of a user or user group in bytes, because every token of the user or of the group's members loads all of them
const maxClaimsSize = 256 << 10

// updateCustomClaimsInternal keeps claim replacements within the caller's transaction
func (s *Service) updateCustomClaimsInternal(ctx context.Context, idType idType, value string, claims []CustomClaimCreateDto, tx *gorm.DB) ([]model.CustomClaim, error) {
	if len(claims) > maxClaimsPerOwner {
		return nil, apperror.ValidationMessage(fmt.Sprintf("A user or user group can have at most %d custom claims", maxClaimsPerOwner))
	}

	// Reject duplicate keys and oversized claims before changing persisted claims
	seenKeys := make(map[string]struct{})
	size := 0
	for _, claim := range claims {
		size += len(claim.Key) + len(claim.Value)
		if _, ok := seenKeys[claim.Key]; ok {
			return nil, apperror.DuplicateClaim(claim.Key)
		}
		seenKeys[claim.Key] = struct{}{}
	}
	if size > maxClaimsSize {
		return nil, apperror.ValidationMessage(fmt.Sprintf("The custom claims of a user or user group can have at most %d KB", maxClaimsSize>>10))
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
		if _, kept := seenKeys[existingClaim.Key]; !kept {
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

// GetCustomClaimsForUserWithUserGroups returns the custom claims of a user followed by those of the user's groups in group name order
// A key the user sets shadows that key in every group, while a key set by several groups is returned once per group so the caller can merge the values
func (s *Service) GetCustomClaimsForUserWithUserGroups(ctx context.Context, userID string, tx *gorm.DB) ([]model.CustomClaim, error) {
	// Load the claims of the user and of all its groups at once, with the groups ordered by name so merged values come out in a stable order
	var allClaims []model.CustomClaim
	err := tx.
		WithContext(ctx).
		Joins("LEFT JOIN user_groups ON user_groups.id = custom_claims.user_group_id").
		Where("custom_claims.user_id = ? OR custom_claims.user_group_id IN (SELECT user_group_id FROM user_groups_users WHERE user_id = ?)", userID, userID).
		Order("CASE WHEN custom_claims.user_id IS NULL THEN 1 ELSE 0 END, user_groups.name").
		Find(&allClaims).
		Error
	if err != nil {
		return nil, err
	}

	// Leave out the group claims whose key the user sets, which come after all claims of the user
	userKeys := make(map[string]struct{})
	customClaims := make([]model.CustomClaim, 0, len(allClaims))
	for _, claim := range allClaims {
		if claim.UserID != nil {
			userKeys[claim.Key] = struct{}{}
		} else if _, shadowed := userKeys[claim.Key]; shadowed {
			continue
		}
		customClaims = append(customClaims, claim)
	}
	return customClaims, nil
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
