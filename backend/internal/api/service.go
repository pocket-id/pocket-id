package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/pocket-id/fosite/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/oidc"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// isPermissionKeyReserved reports whether the key is a scope or claim name owned by Pocket ID's built-in identity layer
// A custom API permission must not reuse one, otherwise its scope string would collide with a standard OIDC scope or claim
func isPermissionKeyReserved(key string) bool {
	switch strings.ToLower(key) {
	case "openid", "profile", "email", "email_verified", "groups", "client_groups", "offline_access":
		return true
	default:
		return false
	}
}

// isValidPermissionKey reports whether the key consists only of RFC 6749 scope-token characters, which are printable ASCII without space, double-quote or backslash
// This keeps a key safe as a space-delimited value in the token scope claim and free of the control character used to qualify consent records
func isValidPermissionKey(key string) bool {
	return fosite.IsValidScopeToken(key)
}

// Service holds the business logic for managing APIs and their permissions
type Service struct {
	db     *gorm.DB
	issuer string
}

func newService(db *gorm.DB, issuer string) *Service {
	return &Service{db: db, issuer: issuer}
}

func permissionsByKey(db *gorm.DB) *gorm.DB {
	return db.Order("api_permissions.key")
}

// isReservedAudience reports whether the audience refers to Pocket ID itself, either as the issuer or as the built-in API
// A custom API must not claim the issuer, otherwise its tokens would be indistinguishable from Pocket ID's own identity tokens
// Nor may it claim one of the built-in API's resources, otherwise its tokens could call Pocket ID's API
func isReservedAudience(audience, issuer string) bool {
	if issuer == "" {
		return false
	}
	audience = strings.ToLower(strings.TrimRight(audience, "/"))
	return audience == issuer || audience == authz.ResourceURI(issuer) || audience == authz.MCPResourceURI(issuer)
}

func (s *Service) List(ctx context.Context, search string, listRequestOptions utils.ListRequestOptions) (apis []API, response utils.PaginationResponse, err error) {
	query := s.db.
		WithContext(ctx).
		Preload("Permissions", permissionsByKey).
		Model(&API{})

	if listRequestOptions.Sort.Column == "resource" {
		listRequestOptions.Sort.Column = "audience"
	}

	if search != "" {
		like := "%" + search + "%"
		query = query.Where("name LIKE ? OR audience LIKE ?", like, like)
	}

	// Without a chosen sort, the built-in API leads and the others follow by name
	if listRequestOptions.Sort.Column == "" {
		query = query.Clauses(clause.OrderBy{Expression: clause.Expr{
			SQL:  "CASE WHEN id = ? THEN 0 ELSE 1 END, LOWER(name)",
			Vars: []any{BuiltInAPIID},
		}})
	}

	response, err = utils.PaginateFilterAndSort(listRequestOptions, query, &apis)
	return apis, response, err
}

// Get loads an API and its permissions
func (s *Service) Get(ctx context.Context, tx *gorm.DB, id string) (api API, err error) {
	query := s.db.WithContext(ctx)
	if tx != nil {
		query = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"})
	}

	err = query.
		Preload("Permissions", permissionsByKey).
		Where("id = ?", id).
		First(&api).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return API{}, apperror.NotFound("API")
	}
	return api, err
}

func (s *Service) Create(ctx context.Context, input apiCreateDto) (api API, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	resource, err := s.checkResource(ctx, tx, input.Resource)
	if err != nil {
		return API{}, err
	}

	api = API{
		Name:     input.Name,
		Audience: resource,
	}
	err = tx.WithContext(ctx).Create(&api).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return API{}, apperror.AlreadyInUse("resource")
	}
	if err != nil {
		return API{}, err
	}

	// Grants and consents a former API with this resource left behind must not carry over to the new one
	if err = oidc.RetireAudience(ctx, tx, resource, ""); err != nil {
		return API{}, err
	}

	if err = tx.Commit().Error; err != nil {
		return API{}, err
	}

	return api, nil
}

// checkResource returns the canonical form of a resource a custom API wants to claim, or an error when it may not
func (s *Service) checkResource(ctx context.Context, db *gorm.DB, resource string) (string, error) {
	// Store one canonical resource identifier so trailing-slash variants cannot create separate audiences
	resource = strings.TrimRight(resource, "/")

	if isReservedAudience(resource, s.issuer) {
		return "", apperror.InvalidField("resource", "reserved", "is reserved by Pocket ID and cannot be used for a custom API")
	}

	// A client's login tokens carry its ID as their audience, so an API on that ID would accept them without an API grant
	var clients int64
	err := db.WithContext(ctx).Model(&model.Client{}).Where("RTRIM(id, '/') = ?", resource).Count(&clients).Error
	if err != nil {
		return "", fmt.Errorf("failed to check the client IDs: %w", err)
	}
	if clients > 0 {
		return "", apperror.InvalidField("resource", "clientID", "must not be the ID of a client")
	}

	return resource, nil
}

func (s *Service) Update(ctx context.Context, id string, update dto.Update[apiUpdateDto]) (api API, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	api, err = s.Get(ctx, tx, id)
	if err != nil {
		return API{}, err
	}
	if api.ID == BuiltInAPIID {
		return API{}, apperror.BuiltInAPIReadOnly("The built-in Pocket ID API can't be changed")
	}

	// Compute the update from the locked API, so a PATCH merges onto the state it saves over
	input, err := update(api)
	if err != nil {
		return API{}, err
	}

	// A changed resource is checked like a new one, because the API gives up its old audience
	previousResource := api.Audience
	resource := strings.TrimRight(input.Resource, "/")
	if resource != previousResource {
		resource, err = s.checkResource(ctx, tx, resource)
		if err != nil {
			return API{}, err
		}
	}

	// A public client doesn't authenticate, so anyone could exchange a stolen token in its name
	if input.ClientID != nil {
		client, err := loadClient(ctx, tx.Clauses(clause.Locking{Strength: "SHARE"}), *input.ClientID)
		if err != nil {
			return API{}, err
		}
		if client.IsPublic {
			return API{}, apperror.InvalidField("clientId", "public_client", "must not be a public client, which can't exchange tokens")
		}
	}

	api.Name = input.Name
	api.Audience = resource
	api.AccessTokenSigningAlg = input.AccessTokenSigningAlg
	api.ClientID = input.ClientID
	api.UpdatedAt = new(datatype.DateTime(time.Now()))

	err = tx.WithContext(ctx).Save(&api).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return API{}, apperror.AlreadyInUse("resource")
	}
	if err != nil {
		return API{}, err
	}

	// Tokens issued for the old resource name an audience the API no longer answers to, so their grants end while the consents follow the API
	// Whatever a former API with the new resource left behind is cleared first, so it doesn't carry over
	if resource != previousResource {
		if err = oidc.RetireAudience(ctx, tx, resource, ""); err != nil {
			return API{}, err
		}
		if err = oidc.RetireAudience(ctx, tx, previousResource, resource); err != nil {
			return API{}, err
		}
	}

	if err = tx.Commit().Error; err != nil {
		return API{}, err
	}

	return api, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	api, err := s.Get(ctx, tx, id)
	if err != nil {
		return err
	}
	if api.ID == BuiltInAPIID {
		return apperror.BuiltInAPIReadOnly("The built-in Pocket ID API can't be deleted")
	}

	if err = deletePermissions(ctx, tx, collectIDs(api.Permissions)); err != nil {
		return err
	}

	if err = tx.WithContext(ctx).Delete(&API{}, "id = ?", id).Error; err != nil {
		return err
	}

	// End the grants and drop the consents of the API, so an API that later claims its resource inherits neither
	if err = oidc.RetireAudience(ctx, tx, api.Audience, ""); err != nil {
		return err
	}

	return tx.Commit().Error
}

// UpdatePermissions replaces the full permission set of an API, matching existing permissions by key
func (s *Service) UpdatePermissions(ctx context.Context, id string, input apiPermissionsUpdateDto) (API, error) {
	return s.ChangePermissions(ctx, id, func([]apiPermissionInputDto) ([]apiPermissionInputDto, error) {
		return input.Permissions, nil
	})
}

// ChangePermissions computes the permission set of an API from its current permissions on the locked row, so concurrent changes can't drop each other's permissions
// Unchanged keys keep their grants, removed keys and their client grants are deleted, and new keys are inserted
func (s *Service) ChangePermissions(ctx context.Context, id string, change func(current []apiPermissionInputDto) ([]apiPermissionInputDto, error)) (api API, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	api, err = s.Get(ctx, tx, id)
	if err != nil {
		return API{}, err
	}
	if api.ID == BuiltInAPIID {
		return API{}, apperror.BuiltInAPIReadOnly("The permissions of the built-in Pocket ID API follow Pocket ID's scopes and can't be changed")
	}

	// Compute the new permission set from the locked permissions
	current := make([]apiPermissionInputDto, len(api.Permissions))
	for i, permission := range api.Permissions {
		current[i] = apiPermissionInputDto{Key: permission.Key, Name: permission.Name, Description: permission.Description, Icon: permission.Icon}
	}
	permissions, err := change(current)
	if err != nil {
		return API{}, err
	}
	input := apiPermissionsUpdateDto{Permissions: permissions}

	// Collect all permission keys from the input for validation against custom scopes and reserved keys
	keys := make([]string, len(input.Permissions))
	for i, permission := range input.Permissions {
		keys[i] = permission.Key
	}
	var customScopeKeys []string
	err = tx.WithContext(ctx).Model(&claimmappingpolicy.CustomScope{}).Where("key IN ?", keys).Pluck("key", &customScopeKeys).Error
	if err != nil {
		return API{}, err
	}

	// Reject keys with invalid characters, that collide with Pocket ID's reserved scopes and claims or a custom scope, or that repeat within the request before persisting anything
	// A duplicate key would otherwise be silently coalesced last-wins into the map below, dropping a row behind a 200
	seen := make(map[string]struct{}, len(input.Permissions))
	for index, permission := range input.Permissions {
		field := fmt.Sprintf("permissions[%d].key", index)
		if !isValidPermissionKey(permission.Key) {
			return API{}, apperror.InvalidField(field, "invalid_format", "contains characters that are not valid in an OAuth scope")
		}
		if isPermissionKeyReserved(permission.Key) {
			return API{}, apperror.InvalidField(field, "reserved", "is reserved by Pocket ID")
		}
		if slices.Contains(customScopeKeys, permission.Key) {
			return API{}, apperror.InvalidField(field, "reserved", "is already used by a custom scope")
		}
		_, ok := seen[permission.Key]
		if ok {
			return API{}, apperror.InvalidField(field, "duplicate", "is listed more than once")
		}
		seen[permission.Key] = struct{}{}
	}

	existing := make(map[string]Permission, len(api.Permissions))
	for _, p := range api.Permissions {
		existing[p.Key] = p
	}

	wanted := make(map[string]apiPermissionInputDto, len(input.Permissions))
	var removedIDs []string
	for _, in := range input.Permissions {
		wanted[in.Key] = in
	}

	// Delete permissions whose key is no longer wanted
	for key, p := range existing {
		if _, ok := wanted[key]; !ok {
			removedIDs = append(removedIDs, p.ID)
		}
	}
	if err = deletePermissions(ctx, tx, removedIDs); err != nil {
		return API{}, err
	}

	// Insert new keys and update the display fields of existing ones
	for key, in := range wanted {
		if cur, ok := existing[key]; ok {
			err = tx.WithContext(ctx).
				Model(&Permission{}).
				Where("id = ?", cur.ID).
				Updates(map[string]any{"name": in.Name, "description": in.Description, "icon": in.Icon}).
				Error
			if err != nil {
				return API{}, err
			}
			continue
		}

		newPermission := Permission{
			APIID:       api.ID,
			Key:         in.Key,
			Name:        in.Name,
			Description: in.Description,
			Icon:        in.Icon,
		}
		if err = tx.WithContext(ctx).Create(&newPermission).Error; err != nil {
			return API{}, err
		}
	}

	err = tx.WithContext(ctx).
		Model(&API{}).
		Where("id = ?", api.ID).
		Update("updated_at", new(datatype.DateTime(time.Now()))).
		Error
	if err != nil {
		return API{}, err
	}

	api, err = s.Get(ctx, tx, id)
	if err != nil {
		return API{}, err
	}

	if err = tx.Commit().Error; err != nil {
		return API{}, err
	}

	return api, nil
}

// SetCIMDAccess toggles whether an API is open to CIMD clients and stores which permissions they may request
func (s *Service) SetCIMDAccess(ctx context.Context, id string, input apiCimdAccessUpdateDto) (API, error) {
	return s.ChangeCIMDAccess(ctx, id, func(API) (apiCimdAccessUpdateDto, error) {
		return input, nil
	})
}

// ChangeCIMDAccess computes whether an API is open to CIMD clients and which permissions they may request from the locked API
// The selection is kept while access is off, so re-enabling restores the previous choice
func (s *Service) ChangeCIMDAccess(ctx context.Context, id string, change func(current API) (apiCimdAccessUpdateDto, error)) (api API, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	api, err = s.Get(ctx, tx, id)
	if err != nil {
		return API{}, err
	}
	input, err := change(api)
	if err != nil {
		return API{}, err
	}

	// Reject a permission of another API before anything is written, so a success always means the whole selection was stored
	err = checkPermissionIDs("permissionIds", api.Permissions, input.PermissionIDs)
	if err != nil {
		return API{}, err
	}

	// Clear the flag on all permissions first, then set it on the selected ones
	err = tx.WithContext(ctx).
		Model(&Permission{}).
		Where("api_id = ?", api.ID).
		Update("allowed_for_cimd_clients", false).
		Error
	if err != nil {
		return API{}, err
	}

	if len(input.PermissionIDs) > 0 {
		err = tx.WithContext(ctx).
			Model(&Permission{}).
			Where("api_id = ? AND id IN ?", api.ID, input.PermissionIDs).
			Update("allowed_for_cimd_clients", true).
			Error
		if err != nil {
			return API{}, err
		}
	}

	err = tx.WithContext(ctx).
		Model(&API{}).
		Where("id = ?", api.ID).
		Updates(map[string]any{"allow_cimd_clients": input.Enabled, "updated_at": new(datatype.DateTime(time.Now()))}).
		Error
	if err != nil {
		return API{}, err
	}

	api, err = s.Get(ctx, tx, id)
	if err != nil {
		return API{}, err
	}

	if err = tx.Commit().Error; err != nil {
		return API{}, err
	}

	return api, nil
}

// ClientAPIAccess is what a client is allowed to do with the custom APIs, split by the subject the resulting tokens act for
type ClientAPIAccess struct {
	UserDelegatedAPIIDs        []string
	ClientAPIIDs               []string
	UserDelegatedPermissionIDs []string
	ClientPermissionIDs        []string
}

// ClientAPIGrant is one API a client may reach, together with the grants that apply to it
type ClientAPIGrant struct {
	API API
	APIClientGrant
	CIMDGrantedAccess        bool
	CIMDGrantedPermissionIDs []string
}

// ListClientAPIs returns every API the client may request tokens for, ordered by name, including APIs reached only through a CIMD opt-in
func (s *Service) ListClientAPIs(ctx context.Context, clientID string) ([]ClientAPIGrant, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	if err := ensureClientExists(ctx, tx, clientID); err != nil {
		return nil, err
	}

	grants := make(map[string]*ClientAPIGrant)
	grantFor := func(apiID string) *ClientAPIGrant {
		entry, ok := grants[apiID]
		if !ok {
			entry = &ClientAPIGrant{}
			grants[apiID] = entry
		}
		return entry
	}

	// Get the APIs the client may reach
	var apiRows []ClientAllowedAPI
	err := tx.WithContext(ctx).
		Where("client_id = ?", clientID).
		Find(&apiRows).
		Error
	if err != nil {
		return nil, err
	}

	// Collect the access flags for each API
	for _, row := range apiRows {
		switch row.SubjectType {
		case oidc.SubjectTypeClient:
			grantFor(row.APIID).ClientAccess = true
		case oidc.SubjectTypeUser:
			grantFor(row.APIID).UserDelegatedAccess = true
		}
	}

	var permissionRows []struct {
		APIID           string
		APIPermissionID string
		SubjectType     oidc.SubjectType
	}

	// Get the permissions the client may request
	err = tx.WithContext(ctx).
		Table("clients_allowed_api_permissions AS g").
		Select("api_permissions.api_id AS api_id, g.api_permission_id AS api_permission_id, g.subject_type AS subject_type").
		Joins("JOIN api_permissions ON api_permissions.id = g.api_permission_id").
		Where("g.client_id = ?", clientID).
		Scan(&permissionRows).
		Error
	if err != nil {
		return nil, err
	}

	// Collect the permission IDs for each API and subject type
	for _, row := range permissionRows {
		entry := grantFor(row.APIID)
		switch row.SubjectType {
		case oidc.SubjectTypeClient:
			entry.ClientPermissionIDs = append(entry.ClientPermissionIDs, row.APIPermissionID)
		case oidc.SubjectTypeUser:
			entry.UserDelegatedPermissionIDs = append(entry.UserDelegatedPermissionIDs, row.APIPermissionID)
		}
	}

	// Now the same again for the CIMD
	cimdGranted, err := s.cimdGrantedAccess(ctx, tx, clientID, "")
	if err != nil {
		return nil, err
	}
	for _, api := range cimdGranted.APIs {
		grantFor(api.ID).CIMDGrantedAccess = true
	}
	for _, permission := range cimdGranted.Permissions {
		entry, ok := grants[permission.APIID]
		if !ok {
			continue
		}
		entry.CIMDGrantedPermissionIDs = append(entry.CIMDGrantedPermissionIDs, permission.ID)
	}

	if len(grants) == 0 {
		return []ClientAPIGrant{}, nil
	}

	// Load the API rows for the grants we collected, so the caller can see the API's name and audience
	var apis []API
	err = tx.WithContext(ctx).
		Preload("Permissions", permissionsByKey).
		Where("id IN ?", slices.Collect(maps.Keys(grants))).
		Order("name").
		Find(&apis).
		Error
	if err != nil {
		return nil, err
	}

	result := make([]ClientAPIGrant, 0, len(apis))
	for _, api := range apis {
		entry := *grants[api.ID]
		entry.API = api
		entry.UserDelegatedPermissionIDs = orEmptyIDs(entry.UserDelegatedPermissionIDs)
		entry.ClientPermissionIDs = orEmptyIDs(entry.ClientPermissionIDs)
		entry.CIMDGrantedPermissionIDs = orEmptyIDs(entry.CIMDGrantedPermissionIDs)
		result = append(result, entry)
	}

	return result, nil
}

// insertClientGrants writes the API and permission grants of one client for both subject types
func insertClientGrants(ctx context.Context, tx *gorm.DB, clientID string, access ClientAPIAccess) error {
	apiRows := make([]ClientAllowedAPI, 0, len(access.UserDelegatedAPIIDs)+len(access.ClientAPIIDs))
	for _, apiID := range access.UserDelegatedAPIIDs {
		apiRows = append(apiRows, ClientAllowedAPI{ClientID: clientID, APIID: apiID, SubjectType: oidc.SubjectTypeUser})
	}
	for _, apiID := range access.ClientAPIIDs {
		apiRows = append(apiRows, ClientAllowedAPI{ClientID: clientID, APIID: apiID, SubjectType: oidc.SubjectTypeClient})
	}
	if len(apiRows) > 0 {
		if err := tx.WithContext(ctx).Create(&apiRows).Error; err != nil {
			return err
		}
	}

	permissionRows := make([]ClientAllowedAPIPermission, 0, len(access.UserDelegatedPermissionIDs)+len(access.ClientPermissionIDs))
	for _, permissionID := range access.UserDelegatedPermissionIDs {
		permissionRows = append(permissionRows, ClientAllowedAPIPermission{ClientID: clientID, APIPermissionID: permissionID, SubjectType: oidc.SubjectTypeUser})
	}
	for _, permissionID := range access.ClientPermissionIDs {
		permissionRows = append(permissionRows, ClientAllowedAPIPermission{ClientID: clientID, APIPermissionID: permissionID, SubjectType: oidc.SubjectTypeClient})
	}
	if len(permissionRows) > 0 {
		if err := tx.WithContext(ctx).Create(&permissionRows).Error; err != nil {
			return err
		}
	}

	return nil
}

// APIClientGrant is what one client may do with a single API
// Access and permissions are separate: access without any permission yields a token that carries no scope
type APIClientGrant struct {
	UserDelegatedAccess        bool
	ClientAccess               bool
	UserDelegatedPermissionIDs []string
	ClientPermissionIDs        []string
}

// APIClientAccess is a single client's grants on one API, as shown on the API's detail page
// The CIMD fields are read-only here: that access is managed on the API, not per client
type APIClientAccess struct {
	Client model.Client
	APIClientGrant
	CIMDGrantedAccess        bool
	CIMDGrantedPermissionIDs []string
}

// ListAPIClients returns, one page at a time, every client that may reach the API, ordered by name, including clients covered by the CIMD opt-in (which are marked)
// The clients are paginated so an opted-in API does not load and return every metadata document client in the instance at once
func (s *Service) ListAPIClients(ctx context.Context, apiID, search string, listRequestOptions utils.ListRequestOptions) (result []APIClientAccess, response utils.PaginationResponse, err error) {
	api, err := s.Get(ctx, nil, apiID)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	access := make(map[string]*APIClientGrant)
	grantFor := func(clientID string) *APIClientGrant {
		entry, ok := access[clientID]
		if !ok {
			entry = &APIClientGrant{}
			access[clientID] = entry
		}
		return entry
	}

	// Access rows drive the list: a client with access but no permission still belongs in it
	var apiRows []ClientAllowedAPI
	err = s.db.WithContext(ctx).
		Where("api_id = ?", api.ID).
		Find(&apiRows).
		Error
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}
	for _, row := range apiRows {
		switch row.SubjectType {
		case oidc.SubjectTypeClient:
			grantFor(row.ClientID).ClientAccess = true
		case oidc.SubjectTypeUser:
			grantFor(row.ClientID).UserDelegatedAccess = true
		}
	}

	var permissionRows []struct {
		ClientID        string
		APIPermissionID string
		SubjectType     oidc.SubjectType
	}
	err = s.db.WithContext(ctx).
		Table("clients_allowed_api_permissions AS g").
		Select("g.client_id AS client_id, g.api_permission_id AS api_permission_id, g.subject_type AS subject_type").
		Joins("JOIN api_permissions ON api_permissions.id = g.api_permission_id").
		Where("api_permissions.api_id = ?", api.ID).
		Scan(&permissionRows).
		Error
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}
	for _, row := range permissionRows {
		entry := grantFor(row.ClientID)
		switch row.SubjectType {
		case oidc.SubjectTypeClient:
			entry.ClientPermissionIDs = append(entry.ClientPermissionIDs, row.APIPermissionID)
		case oidc.SubjectTypeUser:
			entry.UserDelegatedPermissionIDs = append(entry.UserDelegatedPermissionIDs, row.APIPermissionID)
		}
	}

	// Permissions a CIMD client receives come from the API's opt-in selection, the same for every such client
	var cimdPermissionIDs []string
	if api.AllowCIMDClients {
		err = s.db.WithContext(ctx).
			Model(&Permission{}).
			Where("api_id = ? AND allowed_for_cimd_clients = ?", api.ID, true).
			Pluck("id", &cimdPermissionIDs).
			Error
		if err != nil {
			return nil, utils.PaginationResponse{}, err
		}
	}

	// Load the matching clients one page at a time: those with an explicit grant, plus every CIMD client when the API opted in
	explicitIDs := slices.Collect(maps.Keys(access))
	query := s.db.WithContext(ctx).Model(&model.Client{})
	switch {
	case api.AllowCIMDClients && len(explicitIDs) > 0:
		query = query.Where("id IN ? OR client_type = ?", explicitIDs, model.ClientTypeCIMD)
	case api.AllowCIMDClients:
		query = query.Where("client_type = ?", model.ClientTypeCIMD)
	case len(explicitIDs) > 0:
		query = query.Where("id IN ?", explicitIDs)
	default:
		// No client can reach the API, so match nothing while still returning a well-formed page
		query = query.Where("1 = 0")
	}
	if search != "" {
		query = query.Where("name LIKE ?", "%"+search+"%")
	}

	// Keep the list stably ordered by name when the caller does not ask for a specific sort
	if listRequestOptions.Sort.Column == "" {
		listRequestOptions.Sort.Column = "name"
		listRequestOptions.Sort.Direction = "asc"
	}

	var clients []model.Client
	response, err = utils.PaginateFilterAndSort(listRequestOptions, query, &clients)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	result = make([]APIClientAccess, 0, len(clients))
	for _, client := range clients {
		grant := APIClientGrant{}
		if existing, ok := access[client.ID]; ok {
			grant = *existing
		}
		grant.UserDelegatedPermissionIDs = orEmptyIDs(grant.UserDelegatedPermissionIDs)
		grant.ClientPermissionIDs = orEmptyIDs(grant.ClientPermissionIDs)

		entry := APIClientAccess{Client: client, APIClientGrant: grant, CIMDGrantedPermissionIDs: []string{}}
		if api.AllowCIMDClients && client.ClientType == model.ClientTypeCIMD {
			entry.CIMDGrantedAccess = true
			entry.CIMDGrantedPermissionIDs = cimdPermissionIDs
		}
		result = append(result, entry)
	}

	return result, response, nil
}

// ListAssignableClients returns the clients that hold no grant on the API yet, so only what can still be added is offered
func (s *Service) ListAssignableClients(ctx context.Context, apiID, search string, listRequestOptions utils.ListRequestOptions) (clients []model.Client, response utils.PaginationResponse, err error) {
	api, err := s.Get(ctx, nil, apiID)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	granted := s.db.
		Model(&ClientAllowedAPI{}).
		Select("client_id").
		Where("api_id = ?", api.ID)

	query := s.db.
		WithContext(ctx).
		Model(&model.Client{}).
		Where("id NOT IN (?)", granted)

	// CIMD clients already reach an opted-in API and are listed for it, so don't offer them again
	if api.AllowCIMDClients {
		query = query.Where("client_type <> ?", model.ClientTypeCIMD)
	}

	if search != "" {
		query = query.Where("name LIKE ?", "%"+search+"%")
	}

	response, err = utils.PaginateFilterAndSort(listRequestOptions, query, &clients)
	return clients, response, err
}

// ListAssignableAPIs returns the APIs the client cannot already reach, which are the ones missing from its access list
func (s *Service) ListAssignableAPIs(ctx context.Context, clientID, search string, listRequestOptions utils.ListRequestOptions) (apis []API, response utils.PaginationResponse, err error) {
	if err = ensureClientExists(ctx, s.db, clientID); err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	granted := s.db.
		Model(&ClientAllowedAPI{}).
		Select("api_id").
		Where("client_id = ?", clientID)

	query := s.db.
		WithContext(ctx).
		Preload("Permissions", permissionsByKey).
		Model(&API{}).
		Where("id NOT IN (?)", granted)

	// APIs reached through the CIMD opt-in are already listed for the client, so don't offer them again
	cimdGranted, err := s.cimdGrantedAccess(ctx, s.db, clientID, "")
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}
	if cimdGranted.grantsAccess() {
		query = query.Where("id NOT IN ?", cimdGranted.apiIDs())
	}

	if search != "" {
		like := "%" + search + "%"
		query = query.Where("name LIKE ? OR audience LIKE ?", like, like)
	}

	if listRequestOptions.Sort.Column == "resource" {
		listRequestOptions.Sort.Column = "audience"
	}

	response, err = utils.PaginateFilterAndSort(listRequestOptions, query, &apis)
	return apis, response, err
}

// SetAPIClientAccess replaces a single client's grants on one API, leaving whatever it was granted on other APIs untouched
func (s *Service) SetAPIClientAccess(ctx context.Context, apiID, clientID string, grant APIClientGrant) (APIClientGrant, error) {
	return s.ChangeAPIClientAccess(ctx, apiID, clientID, func(API, APIClientGrant) (APIClientGrant, error) {
		return grant, nil
	})
}

// ChangeAPIClientAccess computes a single client's grants on one API from its current grants on the locked API, leaving whatever it was granted on other APIs untouched
// A grant the client can't hold is rejected as a whole instead of being applied in part, and a permission implies access for its subject type
func (s *Service) ChangeAPIClientAccess(ctx context.Context, apiID, clientID string, change func(api API, current APIClientGrant) (APIClientGrant, error)) (applied APIClientGrant, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	api, err := s.Get(ctx, tx, apiID)
	if err != nil {
		return APIClientGrant{}, err
	}
	// Lock the client as well, so it can't become public while a grant for the client itself is written
	client, err := loadClient(ctx, tx.Clauses(clause.Locking{Strength: "SHARE"}), clientID)
	if err != nil {
		return APIClientGrant{}, err
	}

	// Compute the grant from the client's current grant on the locked API
	permissionIDs := collectIDs(api.Permissions)
	current, err := loadAPIClientGrant(ctx, tx, api.ID, permissionIDs, clientID)
	if err != nil {
		return APIClientGrant{}, err
	}
	grant, err := change(api, current)
	if err != nil {
		return APIClientGrant{}, err
	}

	// Reject a permission of another API before anything is written, so a success always means the whole grant was stored
	err = checkPermissionIDs("userDelegatedPermissionIds", api.Permissions, grant.UserDelegatedPermissionIDs)
	if err != nil {
		return APIClientGrant{}, err
	}
	err = checkPermissionIDs("clientPermissionIds", api.Permissions, grant.ClientPermissionIDs)
	if err != nil {
		return APIClientGrant{}, err
	}

	// A public client can't use the client credentials grant, so a grant for the client itself could never produce a token
	if client.IsPublic && (grant.ClientAccess || len(grant.ClientPermissionIDs) > 0) {
		return APIClientGrant{}, apperror.InvalidField("clientAccess", "public_client", "can't be granted to a public client, which can't act as itself")
	}

	// A client acting as itself has no account, so on Pocket ID's own API it can only be granted admin scopes
	if api.ID == BuiltInAPIID {
		for _, permission := range api.Permissions {
			if slices.Contains(grant.ClientPermissionIDs, permission.ID) && !authz.Scope(permission.Key).GrantableTo(authz.KindOAuthClient) {
				return APIClientGrant{}, apperror.InvalidField("clientPermissionIds", "not_grantable", fmt.Sprintf("contains %q, which a client can't hold when it acts as itself", permission.Key))
			}
		}
	}

	applied.UserDelegatedPermissionIDs = intersectIDs(permissionIDs, grant.UserDelegatedPermissionIDs)
	applied.ClientPermissionIDs = intersectIDs(permissionIDs, grant.ClientPermissionIDs)
	applied.UserDelegatedAccess = grant.UserDelegatedAccess || len(applied.UserDelegatedPermissionIDs) > 0
	applied.ClientAccess = grant.ClientAccess || len(applied.ClientPermissionIDs) > 0

	if err = deleteAPIClientGrants(ctx, tx, api.ID, permissionIDs, clientID); err != nil {
		return APIClientGrant{}, err
	}

	access := ClientAPIAccess{
		UserDelegatedPermissionIDs: applied.UserDelegatedPermissionIDs,
		ClientPermissionIDs:        applied.ClientPermissionIDs,
	}
	if applied.UserDelegatedAccess {
		access.UserDelegatedAPIIDs = []string{api.ID}
	}
	if applied.ClientAccess {
		access.ClientAPIIDs = []string{api.ID}
	}
	if err = insertClientGrants(ctx, tx, clientID, access); err != nil {
		return APIClientGrant{}, err
	}

	if err = tx.Commit().Error; err != nil {
		return APIClientGrant{}, err
	}

	return applied, nil
}

// RemoveAPIClientAccess revokes every grant a client holds on one API
func (s *Service) RemoveAPIClientAccess(ctx context.Context, apiID, clientID string) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	api, err := s.Get(ctx, tx, apiID)
	if err != nil {
		return err
	}
	// Reject an unknown client id so it can't delete nothing and still report success
	if err = ensureClientExists(ctx, tx, clientID); err != nil {
		return err
	}

	if err = deleteAPIClientGrants(ctx, tx, api.ID, collectIDs(api.Permissions), clientID); err != nil {
		return err
	}

	return tx.Commit().Error
}

// loadAPIClientGrant reads a single client's grant on one API, given the IDs of the API's permissions
func loadAPIClientGrant(ctx context.Context, tx *gorm.DB, apiID string, permissionIDs []string, clientID string) (grant APIClientGrant, err error) {
	var subjectTypes []oidc.SubjectType
	err = tx.WithContext(ctx).
		Model(&ClientAllowedAPI{}).
		Where("client_id = ? AND api_id = ?", clientID, apiID).
		Pluck("subject_type", &subjectTypes).
		Error
	if err != nil {
		return APIClientGrant{}, err
	}
	grant.UserDelegatedAccess = slices.Contains(subjectTypes, oidc.SubjectTypeUser)
	grant.ClientAccess = slices.Contains(subjectTypes, oidc.SubjectTypeClient)
	if len(permissionIDs) == 0 {
		return grant, nil
	}

	var rows []ClientAllowedAPIPermission
	err = tx.WithContext(ctx).
		Where("client_id = ? AND api_permission_id IN ?", clientID, permissionIDs).
		Find(&rows).
		Error
	if err != nil {
		return APIClientGrant{}, err
	}
	for _, row := range rows {
		switch row.SubjectType {
		case oidc.SubjectTypeClient:
			grant.ClientPermissionIDs = append(grant.ClientPermissionIDs, row.APIPermissionID)
		case oidc.SubjectTypeUser:
			grant.UserDelegatedPermissionIDs = append(grant.UserDelegatedPermissionIDs, row.APIPermissionID)
		}
	}
	return grant, nil
}

// deleteAPIClientGrants removes a client's access and permission grants for one API, leaving its grants on other APIs untouched
func deleteAPIClientGrants(ctx context.Context, tx *gorm.DB, apiID string, permissionIDs []string, clientID string) error {
	err := tx.WithContext(ctx).
		Where("client_id = ? AND api_id = ?", clientID, apiID).
		Delete(&ClientAllowedAPI{}).
		Error
	if err != nil || len(permissionIDs) == 0 {
		return err
	}

	return tx.WithContext(ctx).
		Where("client_id = ? AND api_permission_id IN ?", clientID, permissionIDs).
		Delete(&ClientAllowedAPIPermission{}).
		Error
}

// orEmptyIDs keeps an ID list non-nil so it serializes as [] rather than null, which the admin UI indexes into directly
func orEmptyIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// checkPermissionIDs rejects an ID that is not a permission of the API, naming the request field it came from
func checkPermissionIDs(field string, permissions []Permission, ids []string) error {
	for _, id := range ids {
		if !slices.ContainsFunc(permissions, func(p Permission) bool { return p.ID == id }) {
			return apperror.InvalidField(field, "unknown", fmt.Sprintf("contains %q, which is not a permission of the API", id))
		}
	}
	return nil
}

// intersectIDs returns the requested IDs that are part of available, preserving the order of available
func intersectIDs(available, requested []string) []string {
	if len(requested) == 0 {
		return nil
	}

	result := make([]string, 0, len(requested))
	for _, id := range available {
		if slices.Contains(requested, id) {
			result = append(result, id)
		}
	}
	return result
}

func ensureClientExists(ctx context.Context, db *gorm.DB, clientID string) error {
	_, err := loadClient(ctx, db, clientID)
	return err
}

// loadClient reads the few client fields the grant paths need to decide what a client may be granted
func loadClient(ctx context.Context, db *gorm.DB, clientID string) (model.Client, error) {
	var client model.Client
	err := db.WithContext(ctx).
		Select("id", "is_public", "client_type").
		Where("id = ?", clientID).
		First(&client).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Client{}, apperror.NotFound("Client")
	}

	return client, err
}

// ClientAPIScopesAndAudiences returns the permission keys a client may request and the distinct audiences of every custom API it may reach, across both subject types
// The OIDC module uses this to widen fosite's scope and audience validation; per-flow subject-type enforcement happens when the resource is resolved
// An accessible API contributes its audience even without any permission, so a scopeless resource request isn't rejected before it is resolved
func (s *Service) ClientAPIScopesAndAudiences(ctx context.Context, tx *gorm.DB, clientID string, isCIMDClient bool) (scopes []string, audiences []string, err error) {
	if tx == nil {
		tx = s.db
	}

	var audienceRows []string
	err = tx.WithContext(ctx).
		Table("clients_allowed_apis AS g").
		Joins("JOIN apis ON apis.id = g.api_id").
		Where("g.client_id = ?", clientID).
		Pluck("apis.audience", &audienceRows).
		Error
	if err != nil {
		return nil, nil, err
	}

	var scopeRows []string
	err = tx.WithContext(ctx).
		Table("clients_allowed_api_permissions AS g").
		Joins("JOIN api_permissions ON api_permissions.id = g.api_permission_id").
		Where("g.client_id = ?", clientID).
		Pluck("api_permissions.key", &scopeRows).
		Error
	if err != nil {
		return nil, nil, err
	}

	// CIMD clients additionally reach every API that opted in to them
	if isCIMDClient {
		cimdGranted, err := s.cimdGrantedAccess(ctx, tx, clientID, "")
		if err != nil {
			return nil, nil, err
		}
		audienceRows = append(audienceRows, cimdGranted.audiences()...)
		scopeRows = append(scopeRows, cimdGranted.scopes()...)
	}

	return distinct(scopeRows), distinct(audienceRows), nil
}

// AllowedScopesForAudience returns the permission keys the client is allowed for the API identified by the given audience and subject type, whether such an API exists, and whether the client may reach it at all
func (s *Service) AllowedScopesForAudience(ctx context.Context, tx *gorm.DB, clientID, audience string, subjectType oidc.SubjectType) (scopes []string, apiExists bool, hasAccess bool, err error) {
	if tx == nil {
		tx = s.db
	}

	var api API
	err = tx.WithContext(ctx).
		Select("id", "allow_cimd_clients").
		Where("audience = ?", audience).
		First(&api).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}

	var grantCount int64
	err = tx.WithContext(ctx).
		Model(&ClientAllowedAPI{}).
		Where("client_id = ? AND api_id = ? AND subject_type = ?", clientID, api.ID, subjectType).
		Count(&grantCount).
		Error
	if err != nil {
		return nil, true, false, err
	}
	hasAccess = grantCount > 0

	err = tx.WithContext(ctx).
		Table("api_permissions").
		Select("api_permissions.key").
		Joins("JOIN clients_allowed_api_permissions g ON g.api_permission_id = api_permissions.id AND g.client_id = ? AND g.subject_type = ?", clientID, subjectType).
		Where("api_permissions.api_id = ?", api.ID).
		Pluck("api_permissions.key", &scopes).
		Error
	if err != nil {
		return nil, true, hasAccess, err
	}

	// The opt-in only covers user-delegated access: CIMD clients are public and can't use the client credentials grant
	if api.AllowCIMDClients && subjectType == oidc.SubjectTypeUser {
		cimdGranted, err := s.cimdGrantedAccess(ctx, tx, clientID, api.ID)
		if err != nil {
			return nil, true, hasAccess, err
		}
		if cimdGranted.grantsAccess() {
			hasAccess = true
		}
		for _, scope := range cimdGranted.scopes() {
			if !slices.Contains(scopes, scope) {
				scopes = append(scopes, scope)
			}
		}
	}

	return scopes, true, hasAccess, nil
}

func distinct(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// cimdGrantedAccessRows is what the API-wide CIMD opt-in gives one client
// APIs stand on their own: one can opt in without selecting any permission, granting access with no scope
type cimdGrantedAccessRows struct {
	APIs []struct {
		ID       string
		Audience string
	}
	Permissions []struct {
		ID    string
		Key   string
		APIID string
	}
}

func (r cimdGrantedAccessRows) grantsAccess() bool { return len(r.APIs) > 0 }

func (r cimdGrantedAccessRows) apiIDs() []string {
	ids := make([]string, len(r.APIs))
	for i, api := range r.APIs {
		ids[i] = api.ID
	}
	return ids
}

func (r cimdGrantedAccessRows) audiences() []string {
	audiences := make([]string, len(r.APIs))
	for i, api := range r.APIs {
		audiences[i] = api.Audience
	}
	return audiences
}

func (r cimdGrantedAccessRows) scopes() []string {
	keys := make([]string, len(r.Permissions))
	for i, permission := range r.Permissions {
		keys[i] = permission.Key
	}
	return keys
}

// cimdGrantedAccess returns the APIs a client may reach and the permissions it may request through the CIMD opt-in, optionally narrowed to a single API
// The CIMD check is a join, so a client registered the regular way simply matches no rows
func (s *Service) cimdGrantedAccess(ctx context.Context, tx *gorm.DB, clientID, apiID string) (rows cimdGrantedAccessRows, err error) {
	if tx == nil {
		tx = s.db
	}

	apiQuery := tx.WithContext(ctx).
		Table("apis").
		Select("apis.id AS id, apis.audience AS audience").
		Joins("JOIN clients ON clients.id = ? AND clients.client_type = ?", clientID, model.ClientTypeCIMD).
		Where("apis.allow_cimd_clients = ?", true)
	if apiID != "" {
		apiQuery = apiQuery.Where("apis.id = ?", apiID)
	}
	if err = apiQuery.Scan(&rows.APIs).Error; err != nil {
		return cimdGrantedAccessRows{}, err
	}
	if len(rows.APIs) == 0 {
		return rows, nil
	}

	err = tx.WithContext(ctx).
		Table("api_permissions").
		Select("api_permissions.id AS id, api_permissions.key AS key, api_permissions.api_id AS api_id").
		Where("api_permissions.api_id IN ? AND api_permissions.allowed_for_cimd_clients = ?", rows.apiIDs(), true).
		Scan(&rows.Permissions).
		Error
	if err != nil {
		return cimdGrantedAccessRows{}, err
	}

	return rows, nil
}

// DescribePermissions returns the permission rows of the API identified by the given audience whose key is in keys
// The consent screen uses these to show friendly names instead of raw scope keys
func (s *Service) DescribePermissions(ctx context.Context, audience string, keys []string) ([]Permission, error) {
	if len(keys) == 0 {
		return nil, nil
	}

	// Match scope information against the same canonical audience used during resource resolution
	audience = strings.TrimRight(audience, "/")

	var permissions []Permission
	err := s.db.WithContext(ctx).
		Model(&Permission{}).
		Joins("JOIN apis ON apis.id = api_permissions.api_id").
		Where("apis.audience = ? AND api_permissions.key IN ?", audience, keys).
		Find(&permissions).
		Error
	if err != nil {
		return nil, err
	}

	return permissions, nil
}

// HeldScopes drops the built-in API's scopes that the user's role doesn't grant, and returns the scopes of any other API unchanged
func (s *Service) HeldScopes(ctx context.Context, tx *gorm.DB, userID, audience string, scopes []string) ([]string, error) {
	if strings.TrimRight(audience, "/") != authz.ResourceURI(s.issuer) {
		return scopes, nil
	}
	if tx == nil {
		tx = s.db
	}

	var user model.User
	err := tx.WithContext(ctx).Select("is_admin").Where("id = ?", userID).First(&user).Error
	if err != nil {
		return nil, err
	}

	held := authz.UserScopes(user.IsAdmin, authz.KindOAuthUser)
	return slices.DeleteFunc(slices.Clone(scopes), func(scope string) bool {
		return authz.Scope(scope).Known() && !held.Has(authz.Scope(scope))
	}), nil
}

// deletePermissions removes permissions by ID; deleting them cascades to any client permission grants that reference them (clients_allowed_api_permissions.api_permission_id ON DELETE CASCADE)
// A client's access to an API is dropped together with the last permission it held there, so removing a permission never leaves a client with lingering scopeless access it never asked for; access granted without any permission is untouched because such a client holds none of the deleted permissions
func deletePermissions(ctx context.Context, tx *gorm.DB, permissionIDs []string) error {
	if len(permissionIDs) == 0 {
		return nil
	}

	// Record which clients held these permissions, and on which API and subject type, before the grants are gone
	var affected []struct {
		ClientID    string
		APIID       string `gorm:"column:api_id"`
		SubjectType oidc.SubjectType
	}
	err := tx.WithContext(ctx).
		Table("clients_allowed_api_permissions AS g").
		Select("DISTINCT g.client_id AS client_id, api_permissions.api_id AS api_id, g.subject_type AS subject_type").
		Joins("JOIN api_permissions ON api_permissions.id = g.api_permission_id").
		Where("g.api_permission_id IN ?", permissionIDs).
		Scan(&affected).
		Error
	if err != nil {
		return err
	}

	if err = tx.WithContext(ctx).
		Where("id IN ?", permissionIDs).
		Delete(&Permission{}).
		Error; err != nil {
		return err
	}

	// Drop the access a deleted permission implied, unless the client still holds another permission of the same API for that subject type
	for _, row := range affected {
		var remaining int64
		err = tx.WithContext(ctx).
			Table("clients_allowed_api_permissions AS g").
			Joins("JOIN api_permissions ON api_permissions.id = g.api_permission_id").
			Where("g.client_id = ? AND api_permissions.api_id = ? AND g.subject_type = ?", row.ClientID, row.APIID, row.SubjectType).
			Count(&remaining).
			Error
		if err != nil {
			return err
		}
		if remaining > 0 {
			continue
		}

		err = tx.WithContext(ctx).
			Where("client_id = ? AND api_id = ? AND subject_type = ?", row.ClientID, row.APIID, row.SubjectType).
			Delete(&ClientAllowedAPI{}).
			Error
		if err != nil {
			return err
		}
	}

	return nil
}

func collectIDs(permissions []Permission) []string {
	ids := make([]string, len(permissions))
	for i, p := range permissions {
		ids[i] = p.ID
	}
	return ids
}
