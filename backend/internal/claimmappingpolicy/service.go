package claimmappingpolicy

import (
	"context"
	"errors"
	"reflect"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// isValidUserFieldSource checks if a user field name can be used as a mapping source
func isValidUserFieldSource(field string) bool {
	switch UserField(field) {
	case UserFieldID,
		UserFieldEmail,
		UserFieldEmailVerified,
		UserFieldFirstName,
		UserFieldLastName,
		UserFieldFullName,
		UserFieldDisplayName,
		UserFieldUsername,
		UserFieldLocale,
		UserFieldPicture,
		UserFieldGroups,
		UserFieldClientGroups:
		return true
	default:
		return false
	}
}

type Service struct {
	db              *gorm.DB
	pocketIDClients PocketIDClients
}

func newService(db *gorm.DB, pocketIDClients PocketIDClients) *Service {
	return &Service{
		db:              db,
		pocketIDClients: pocketIDClients,
	}
}

// requireAdminAccessForPolicy rejects a caller without admin access that changes the claims of a client that may use Pocket ID's own API
// The default policy also applies to the clients without a policy of their own
func (s *Service) requireAdminAccessForPolicy(ctx context.Context, tx *gorm.DB, policyID string, isDefault bool) error {
	query := tx.WithContext(ctx).Model(&model.Client{}).Where("claim_mapping_policy_id = ?", policyID)
	if isDefault {
		query = query.Or("claim_mapping_policy_id IS NULL")
	}

	var clientIDs []string
	err := query.Pluck("id", &clientIDs).Error
	if err != nil {
		return err
	}
	return s.pocketIDClients.RequireAdminAccessForClients(ctx, tx, authz.PrincipalFromContext(ctx), clientIDs...)
}

// ListClaimMappingPolicy returns a paginated list of claim mapping policies with their metadata
func (s *Service) ListClaimMappingPolicy(ctx context.Context, name string, listRequestOptions utils.ListRequestOptions) ([]ClaimMappingPolicy, utils.PaginationResponse, error) {
	var claimMappingPolicies []ClaimMappingPolicy
	query := s.db.WithContext(ctx).Model(&ClaimMappingPolicy{})

	if name != "" {
		query = query.Where(`name LIKE ? ESCAPE '\'`, utils.LikeContainsPattern(name))
	}

	response, err := utils.PaginateFilterAndSort(listRequestOptions, query, &claimMappingPolicies)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	return claimMappingPolicies, response, err
}

// ClientCounts returns how many clients get their claims from each of the policies, where the default one also counts every client without a policy of its own
func (s *Service) ClientCounts(ctx context.Context, policies []ClaimMappingPolicy) (map[string]int64, error) {
	var rows []struct {
		ClaimMappingPolicyID *string
		Count                int64
	}
	err := s.db.WithContext(ctx).
		Model(&model.Client{}).
		Select("claim_mapping_policy_id, COUNT(*) AS count").
		Group("claim_mapping_policy_id").
		Scan(&rows).
		Error
	if err != nil {
		return nil, err
	}

	assigned := make(map[string]int64, len(rows))
	var unassigned int64
	for _, row := range rows {
		if row.ClaimMappingPolicyID == nil {
			unassigned = row.Count
		} else {
			assigned[*row.ClaimMappingPolicyID] = row.Count
		}
	}

	counts := make(map[string]int64, len(policies))
	for _, policy := range policies {
		counts[policy.ID] = assigned[policy.ID]
		if policy.IsDefault {
			counts[policy.ID] += unassigned
		}
	}
	return counts, nil
}

func (s *Service) GetClaimMappingPolicy(ctx context.Context, policyID string) (ClaimMappingPolicy, error) {
	return s.getClaimMappingPolicyInternal(ctx, s.db, policyID, false)
}

// getClaimMappingPolicyInternal loads a policy through the given handle, which lets callers read it inside their own transaction
// With forUpdate the row stays locked until the transaction ends, so concurrent writers on the same policy are serialized
func (s *Service) getClaimMappingPolicyInternal(ctx context.Context, tx *gorm.DB, policyID string, forUpdate bool) (ClaimMappingPolicy, error) {
	var claimMappingPolicy ClaimMappingPolicy
	q := tx.WithContext(ctx)
	if forUpdate {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.First(&claimMappingPolicy, "id = ?", policyID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ClaimMappingPolicy{}, apperror.NotFound("Claim mapping policy")
	}
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	return claimMappingPolicy, nil
}

// ListClientsByClaimMappingPolicy returns a paginated list of the clients assigned to a claim
// mapping policy, optionally filtered by client name
func (s *Service) ListClientsByClaimMappingPolicy(ctx context.Context, policyID string, name string, listRequestOptions utils.ListRequestOptions) ([]model.Client, utils.PaginationResponse, error) {
	// Resolve the policy first, so an unknown ID reports a 404 instead of an empty page
	_, err := s.GetClaimMappingPolicy(ctx, policyID)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	var clients []model.Client
	query := s.db.WithContext(ctx).
		Model(&model.Client{}).
		Where("claim_mapping_policy_id = ?", policyID)

	if name != "" {
		query = query.Where(`name LIKE ? ESCAPE '\'`, utils.LikeContainsPattern(name))
	}

	response, err := utils.PaginateFilterAndSort(listRequestOptions, query, &clients)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	return clients, response, nil
}

// ListAssignableClients returns a paginated list of the clients that are not on this claim
// mapping policy yet, so they can be offered for assignment
func (s *Service) ListAssignableClients(ctx context.Context, policyID string, name string, listRequestOptions utils.ListRequestOptions) ([]model.Client, utils.PaginationResponse, error) {
	// Resolve the policy first, so an unknown ID reports a 404 instead of listing every client
	_, err := s.GetClaimMappingPolicy(ctx, policyID)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	var clients []model.Client
	query := s.db.WithContext(ctx).
		Model(&model.Client{}).
		Where("claim_mapping_policy_id IS NULL OR claim_mapping_policy_id <> ?", policyID)

	if name != "" {
		query = query.Where(`name LIKE ? ESCAPE '\'`, utils.LikeContainsPattern(name))
	}

	response, err := utils.PaginateFilterAndSort(listRequestOptions, query, &clients)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	return clients, response, nil
}

// AssignClientToClaimMappingPolicy points a client at the policy. A client has a single policy, so
// this replaces whichever one it was on before.
func (s *Service) AssignClientToClaimMappingPolicy(ctx context.Context, policyID string, clientID string) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Lock the policy so a concurrent delete cannot remove it between the check and the assignment
	_, err := s.getClaimMappingPolicyInternal(ctx, tx, policyID, true)
	if err != nil {
		return err
	}

	err = s.pocketIDClients.RequireAdminAccessForClients(ctx, tx, authz.PrincipalFromContext(ctx), clientID)
	if err != nil {
		return err
	}

	// Point the client at the policy
	result := tx.WithContext(ctx).
		Model(&model.Client{}).
		Where("id = ?", clientID).
		Update("claim_mapping_policy_id", policyID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("Client")
	}

	return tx.Commit().Error
}

// RemoveClientFromClaimMappingPolicy detaches a client from the policy, which makes it fall back to
// the default one. The client must currently be on this policy, so a stale request cannot detach a
// client that has since been moved elsewhere.
func (s *Service) RemoveClientFromClaimMappingPolicy(ctx context.Context, policyID string, clientID string) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Lock the policy so the detach is serialized with assignments and deletion of the same policy
	_, err := s.getClaimMappingPolicyInternal(ctx, tx, policyID, true)
	if err != nil {
		return err
	}

	err = s.pocketIDClients.RequireAdminAccessForClients(ctx, tx, authz.PrincipalFromContext(ctx), clientID)
	if err != nil {
		return err
	}

	// Detach the client only if it is still on this policy
	result := tx.WithContext(ctx).
		Model(&model.Client{}).
		Where("id = ? AND claim_mapping_policy_id = ?", clientID, policyID).
		Update("claim_mapping_policy_id", nil)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("Client")
	}

	return tx.Commit().Error
}

func (s *Service) CreateClaimMappingPolicy(ctx context.Context, dto ClaimMappingPolicyDto) (ClaimMappingPolicy, error) {
	// Validate claim mappings
	err := ValidateClaimMappings(dto.ClaimMappings)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	err = validateMappingScopes(tx.WithContext(ctx), dto.ClaimMappings)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	// Unset the current default first, because the unique index allows only one default at a time
	if dto.IsDefault {
		err = lockDefaultChanges(ctx, tx)
		if err != nil {
			return ClaimMappingPolicy{}, err
		}
		err = tx.WithContext(ctx).Model(&ClaimMappingPolicy{}).Where("is_default = ?", true).Update("is_default", false).Error
		if err != nil {
			return ClaimMappingPolicy{}, err
		}
	}

	// Create the claim mapping policy
	claimMappingPolicy := ClaimMappingPolicy{}
	updateClaimMappingPolicyFromDto(&claimMappingPolicy, dto)

	err = tx.WithContext(ctx).Create(&claimMappingPolicy).Error
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	err = s.requireAdminAccessForPolicy(ctx, tx, claimMappingPolicy.ID, claimMappingPolicy.IsDefault)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	err = tx.Commit().Error
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	return claimMappingPolicy, nil
}

func (s *Service) UpdateClaimMappingPolicy(ctx context.Context, policyID string, update dto.Update[ClaimMappingPolicyDto]) (ClaimMappingPolicy, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// The update can move the default flag, so take that lock before the policy's own one
	err := lockDefaultChanges(ctx, tx)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	// Lock the policy so concurrent updates and deletes on it are serialized
	claimMappingPolicy, err := s.getClaimMappingPolicyInternal(ctx, tx, policyID, true)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	// Compute the update from the locked policy, so a PATCH merges onto the state it saves over, and validate its claim mappings
	input, err := update(claimMappingPolicy)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}
	err = ValidateClaimMappings(input.ClaimMappings)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}
	err = validateMappingScopes(tx.WithContext(ctx), input.ClaimMappings)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	// Apply the changes
	original := claimMappingPolicy
	updateClaimMappingPolicyFromDto(&claimMappingPolicy, input)

	// The built-in policy is rewritten from the code on every startup, so only its default flag may change
	if original.ID == BuiltInClaimMappingPolicyID &&
		(claimMappingPolicy.Name != original.Name || !reflect.DeepEqual(claimMappingPolicy.ClaimMappings, original.ClaimMappings)) {
		return ClaimMappingPolicy{}, apperror.BuiltInClaimMappingPolicyReadOnly("The built-in claim mapping policy can only be set as default")
	}

	// There must always be a default policy, and the built-in one is the fallback when the current default is unset
	unsetDefault := original.IsDefault && !claimMappingPolicy.IsDefault
	if unsetDefault && original.ID == BuiltInClaimMappingPolicyID {
		return ClaimMappingPolicy{}, apperror.BuiltInClaimMappingPolicyReadOnly("The built-in claim mapping policy can't be unset as default, set another policy as default instead")
	}

	err = s.requireAdminAccessForPolicy(ctx, tx, claimMappingPolicy.ID, original.IsDefault || claimMappingPolicy.IsDefault)
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	// Unset the current default first, because the unique index allows only one default at a time
	if claimMappingPolicy.IsDefault {
		err = tx.WithContext(ctx).Model(&ClaimMappingPolicy{}).Where("is_default = ? AND id != ?", true, claimMappingPolicy.ID).Update("is_default", false).Error
		if err != nil {
			return ClaimMappingPolicy{}, err
		}
	}

	err = tx.WithContext(ctx).Save(&claimMappingPolicy).Error
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	// Promote the built-in policy when the default one is unset, so clients without a policy keep getting claims
	if unsetDefault {
		err = tx.WithContext(ctx).Model(&ClaimMappingPolicy{}).Where("id = ?", BuiltInClaimMappingPolicyID).Update("is_default", true).Error
		if err != nil {
			return ClaimMappingPolicy{}, err
		}
	}

	err = tx.Commit().Error
	if err != nil {
		return ClaimMappingPolicy{}, err
	}

	return claimMappingPolicy, nil
}

// lockDefaultChanges locks the built-in policy's row, which always exists, so concurrent changes of the default flag run one after another instead of failing on the unique index
// Callers take it before any other policy lock, so two transactions never wait on each other's locks
func lockDefaultChanges(ctx context.Context, tx *gorm.DB) error {
	var policies []ClaimMappingPolicy
	return tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id").
		Where("id = ?", BuiltInClaimMappingPolicyID).
		Find(&policies).
		Error
}

func updateClaimMappingPolicyFromDto(claimMappingPolicy *ClaimMappingPolicy, dto ClaimMappingPolicyDto) {
	claimMappingPolicy.Name = dto.Name
	claimMappingPolicy.IsDefault = dto.IsDefault
	claimMappingPolicy.ClaimMappings = ClaimMappingsFromDto(dto.ClaimMappings)
}

func ClaimMappingsFromDto(dtos []ClaimMappingDto) ClaimMappings {
	mappings := make(ClaimMappings, len(dtos))
	for i, mapping := range dtos {
		mappings[i] = ClaimMapping{
			ClaimName:   mapping.ClaimName,
			SourceType:  ClaimMappingSourceType(mapping.SourceType),
			SourceValue: mapping.SourceValue,
			Scope:       mapping.Scope,
			AccessToken: mapping.AccessToken,
			IDToken:     mapping.IDToken,
			UserInfo:    mapping.UserInfo,
		}
	}
	return mappings
}

func (s *Service) DeleteClaimMappingPolicy(ctx context.Context, policyID string) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// Deleting the default promotes the built-in policy, so take that lock before the policy's own one
	err := lockDefaultChanges(ctx, tx)
	if err != nil {
		return err
	}

	// Lock the policy so no client can be assigned to it, and it cannot become the default, while it is being deleted
	claimMappingPolicy, err := s.getClaimMappingPolicyInternal(ctx, tx, policyID, true)
	if err != nil {
		return err
	}

	// The built-in policy is the fallback default and must always exist
	if claimMappingPolicy.ID == BuiltInClaimMappingPolicyID {
		return apperror.BuiltInClaimMappingPolicyReadOnly("The built-in claim mapping policy can't be deleted")
	}

	err = s.requireAdminAccessForPolicy(ctx, tx, claimMappingPolicy.ID, claimMappingPolicy.IsDefault)
	if err != nil {
		return err
	}

	// The foreign key clears the policy of its clients, so they fall back to the default one
	err = tx.WithContext(ctx).Delete(&claimMappingPolicy).Error
	if err != nil {
		return err
	}

	// Promote the built-in policy when the default one is deleted, so clients without a policy keep getting claims
	if claimMappingPolicy.IsDefault {
		err = tx.WithContext(ctx).Model(&ClaimMappingPolicy{}).Where("id = ?", BuiltInClaimMappingPolicyID).Update("is_default", true).Error
		if err != nil {
			return err
		}
	}

	return tx.Commit().Error
}

// ValidateClaimMappings checks the rules the request binding cannot express, such as duplicate and reserved claim names
func ValidateClaimMappings(mappings []ClaimMappingDto) error {
	seenClaims := make(map[string]bool)

	for _, mapping := range mappings {
		if seenClaims[mapping.ClaimName] {
			return apperror.ValidationMessage("duplicate claim mapping for '" + mapping.ClaimName + "'")
		}
		seenClaims[mapping.ClaimName] = true

		if common.IsProtocolClaim(mapping.ClaimName) {
			return apperror.ValidationMessage("cannot remap reserved claim '" + mapping.ClaimName + "'")
		}

		if mapping.SourceType == string(MappingSourceUserField) && !isValidUserFieldSource(mapping.SourceValue) {
			return apperror.ValidationMessage("invalid user field '" + mapping.SourceValue + "' for mapping")
		}

		if !mapping.AccessToken && !mapping.IDToken && !mapping.UserInfo {
			return apperror.ValidationMessage("claim mapping for '" + mapping.ClaimName + "' must target at least one of the access token, ID token or userinfo")
		}
	}

	return nil
}
