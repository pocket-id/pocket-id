package oidc

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"
	"uuid"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/outbound"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	imageutil "github.com/pocket-id/pocket-id/backend/internal/utils/image"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
)

// clientService manages the OIDC clients admins set up and the clients users have authorized
type clientService struct {
	db                *gorm.DB
	previewBuilder    *ClientPreviewBuilder
	cimdResolver      *cimdClientResolver
	scimSyncScheduler ScimSyncScheduler
	backchannelLogout BackchannelLogout
	auditLog          AuditLogger

	httpClient  *http.Client
	fileStorage storage.FileStorage
}

func newClientService(db *gorm.DB, previewBuilder *ClientPreviewBuilder, cimdResolver *cimdClientResolver, scimSyncScheduler ScimSyncScheduler, backchannelLogout BackchannelLogout, auditLog AuditLogger, httpClient *http.Client, fileStorage storage.FileStorage) *clientService {
	return &clientService{
		db:                db,
		previewBuilder:    previewBuilder,
		cimdResolver:      cimdResolver,
		scimSyncScheduler: scimSyncScheduler,
		backchannelLogout: backchannelLogout,
		auditLog:          auditLog,
		httpClient:        httpClient,
		fileStorage:       fileStorage,
	}
}

func (s *clientService) GetClient(ctx context.Context, clientID string) (model.OidcClient, error) {
	return s.getClientInternal(ctx, clientID, s.db, false)
}

// RefreshClientMetadata forces a re-fetch of the OAuth Client ID Metadata Document
// for a CIMD client, bypassing the cache TTL, and returns the refreshed client.
func (s *clientService) RefreshClientMetadata(ctx context.Context, clientID string) (model.OidcClient, error) {
	client, err := s.cimdResolver.RefreshMetadataClient(ctx, clientID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.OidcClient{}, apperror.NotFound("OIDC client")
		}
		return model.OidcClient{}, apperror.ValidationMessage(err.Error())
	}
	return client, nil
}

func (s *clientService) getClientInternal(ctx context.Context, clientID string, tx *gorm.DB, forUpdate bool) (model.OidcClient, error) {
	var client model.OidcClient
	q := tx.
		WithContext(ctx).
		Preload("CreatedBy").
		Preload("AllowedUserGroups")
	if forUpdate {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	q = q.First(&client, "id = ?", clientID)
	if errors.Is(q.Error, gorm.ErrRecordNotFound) {
		return model.OidcClient{}, apperror.NotFound("OIDC client")
	}
	if q.Error != nil {
		return model.OidcClient{}, q.Error
	}
	return client, nil
}

func (s *clientService) ListClients(ctx context.Context, name string, listRequestOptions utils.ListRequestOptions) ([]model.OidcClient, utils.PaginationResponse, error) {
	var clients []model.OidcClient

	query := s.db.
		WithContext(ctx).
		Preload("CreatedBy").
		Preload("AllowedUserGroups").
		Model(&model.OidcClient{})

	if name != "" {
		query = query.Where("name LIKE ?", "%"+name+"%")
	}

	// Sort the allowed user groups relation by its row count because it is not an OIDC client column
	if listRequestOptions.Sort.Column == "allowedUserGroups" {
		query = query.Select("oidc_clients.*, COUNT(oidc_clients_allowed_user_groups.oidc_client_id)").
			Joins("LEFT JOIN oidc_clients_allowed_user_groups ON oidc_clients.id = oidc_clients_allowed_user_groups.oidc_client_id").
			Group("oidc_clients.id").
			Order("COUNT(oidc_clients_allowed_user_groups.oidc_client_id) " + utils.NormalizeSortDirection(listRequestOptions.Sort.Direction))

		response, err := utils.Paginate(listRequestOptions.Pagination.Page, listRequestOptions.Pagination.Limit, query, &clients)
		return clients, response, err
	}

	response, err := utils.PaginateFilterAndSort(listRequestOptions, query, &clients)
	return clients, response, err
}

func (s *clientService) CreateClient(ctx context.Context, input dto.OidcClientCreateDto, origin auditlogs.Origin, autoCreateSecret bool) (model.OidcClient, string, error) {
	client := model.OidcClient{
		Base: model.Base{
			ID: input.ID,
		},
	}
	// A client acting as itself has no user to name as the creator
	userID := origin.Principal.UserID
	if userID != "" {
		client.CreatedByID = &userID
	}
	err := updateOIDCClientModelFromDto(&client, &input.OidcClientUpdateDto)
	if err != nil {
		return model.OidcClient{}, "", err
	}

	err = checkClaimMappingPolicyExists(ctx, s.db, input.ClaimMappingPolicyId)
	if err != nil {
		return model.OidcClient{}, "", err
	}

	// Generate the initial credential before saving so a failed generation cannot leave a client without its expected secret
	var createdSecret string
	if autoCreateSecret && !client.IsPublic {
		secret, value, err := newOIDCClientSecret(dto.OidcClientSecretCreateDto{})
		if err != nil {
			return model.OidcClient{}, "", err
		}
		client.Credentials.Secrets = append(client.Credentials.Secrets, secret)
		createdSecret = value
	}

	err = s.db.
		WithContext(ctx).
		Create(&client).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return model.OidcClient{}, "", apperror.ClientIDAlreadyExists()
		}
		return model.OidcClient{}, "", err
	}
	s.auditLog.Record(ctx, auditlogs.EventClientCreated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, nil)
	if createdSecret != "" {
		s.auditLog.Record(ctx, auditlogs.EventClientSecretCreated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, nil)
	}

	// All storage operations must be executed outside of a transaction
	if input.LogoURL != nil {
		err = s.downloadAndSaveLogoFromURL(ctx, client.ID, *input.LogoURL, true)
		if err != nil {
			return model.OidcClient{}, "", fmt.Errorf("failed to download logo: %w", err)
		}
	}

	if input.DarkLogoURL != nil {
		err = s.downloadAndSaveLogoFromURL(ctx, client.ID, *input.DarkLogoURL, false)
		if err != nil {
			return model.OidcClient{}, "", fmt.Errorf("failed to download dark logo: %w", err)
		}
	}

	return client, createdSecret, nil
}

func (s *clientService) UpdateClient(ctx context.Context, clientID string, update dto.Update[dto.OidcClientUpdateDto], origin auditlogs.Origin) (model.OidcClient, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err := s.getClientInternal(ctx, clientID, tx, true)
	if err != nil {
		return model.OidcClient{}, err
	}
	before := client

	// Compute the update from the locked client, so a PATCH merges onto the state it saves over
	input, err := update(client)
	if err != nil {
		return model.OidcClient{}, err
	}

	err = updateOIDCClientModelFromDto(&client, &input)
	if err != nil {
		return model.OidcClient{}, err
	}

	err = checkClaimMappingPolicyExists(ctx, tx, input.ClaimMappingPolicyId)
	if err != nil {
		return model.OidcClient{}, err
	}

	if !input.IsGroupRestricted {
		// Clear allowed user groups if the restriction is removed
		err = tx.Model(&client).Association("AllowedUserGroups").Clear()
		if err != nil {
			return model.OidcClient{}, err
		}
	}

	// Metadata refresh owns all other CIMD columns, so an admin update must never write back a stale metadata snapshot
	if client.IsMetadataDocument() {
		err = tx.WithContext(ctx).
			Model(&client).
			Select(
				"Notes",
				"RequiresReauthentication",
				"RequiresPushedAuthorizationRequests",
				"SkipConsent",
				"DeviceCodeDisabled",
				"LaunchURL",
				"IsGroupRestricted",
				"AccessTokenDurationMinutes",
				"RefreshTokenDurationMinutes",
				"ClaimMappingPolicyId",
				"Disabled",
			).
			Updates(&client).Error
	} else {
		err = tx.WithContext(ctx).Omit(clause.Associations).Save(&client).Error
	}
	if err != nil {
		return model.OidcClient{}, err
	}
	if changes := clientChanges(before, client); changes != "" {
		s.auditLog.Record(ctx, auditlogs.EventClientUpdated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name, "changes": changes}, tx)
	}

	// Disabling the client keeps its users signed in there, so resolve the logout notifications to deliver once the change is committed
	notifyLogout := func() {}
	if s.backchannelLogout != nil && !before.Disabled && client.Disabled {
		var prepareErr error
		notifyLogout, prepareErr = s.backchannelLogout.PrepareClientNotifications(ctx, tx, client.ID)
		if prepareErr != nil {
			// Notifications are best effort and must never block disabling the client
			slog.ErrorContext(ctx, "Failed to prepare back-channel logout notifications for client", slog.String("clientId", client.ID), slog.Any("error", prepareErr))
		}
	}

	err = tx.Commit().Error
	if err != nil {
		return model.OidcClient{}, err
	}

	notifyLogout()

	// Turning on the group restriction revokes access for every authorized user until groups are assigned, so tell their clients to end the sessions
	if s.backchannelLogout != nil && !before.IsGroupRestricted && client.IsGroupRestricted {
		s.backchannelLogout.NotifyLostGroupAccess(ctx, nil, client.ID)
	}

	// All storage operations must be executed outside of a transaction
	if input.LogoURL != nil {
		err = s.downloadAndSaveLogoFromURL(ctx, client.ID, *input.LogoURL, true)
		if err != nil {
			return model.OidcClient{}, fmt.Errorf("failed to download logo: %w", err)
		}
	}

	if input.DarkLogoURL != nil {
		err = s.downloadAndSaveLogoFromURL(ctx, client.ID, *input.DarkLogoURL, false)
		if err != nil {
			return model.OidcClient{}, fmt.Errorf("failed to download dark logo: %w", err)
		}
	}

	return client, nil
}

// clientChanges names the settings an update changed, so the audit log shows what was touched
func clientChanges(before, after model.OidcClient) string {
	changed := map[string]bool{
		"name":                                before.Name != after.Name,
		"notes":                               before.Notes != after.Notes,
		"callbackURLs":                        !slices.Equal(before.CallbackURLs, after.CallbackURLs),
		"logoutCallbackURLs":                  !slices.Equal(before.LogoutCallbackURLs, after.LogoutCallbackURLs),
		"backchannelLogoutURL":                before.BackchannelLogoutURL != after.BackchannelLogoutURL,
		"launchURL":                           !reflect.DeepEqual(before.LaunchURL, after.LaunchURL),
		"isPublic":                            before.IsPublic != after.IsPublic,
		"pkceEnabled":                         before.PkceEnabled != after.PkceEnabled,
		"requiresReauthentication":            before.RequiresReauthentication != after.RequiresReauthentication,
		"requiresPushedAuthorizationRequests": before.RequiresPushedAuthorizationRequests != after.RequiresPushedAuthorizationRequests,
		"skipConsent":                         before.SkipConsent != after.SkipConsent,
		"deviceCodeEnabled":                   before.DeviceCodeDisabled != after.DeviceCodeDisabled,
		"disabled":                            before.Disabled != after.Disabled,
		"isGroupRestricted":                   before.IsGroupRestricted != after.IsGroupRestricted,
		"accessTokenDurationMinutes":          before.AccessTokenDurationMinutes != after.AccessTokenDurationMinutes,
		"refreshTokenDurationMinutes":         before.RefreshTokenDurationMinutes != after.RefreshTokenDurationMinutes,
		"claimMappingPolicyId":                !reflect.DeepEqual(before.ClaimMappingPolicyId, after.ClaimMappingPolicyId),
		"federatedIdentities":                 federatedIdentitiesChanged(before, after),
	}

	var names []string
	for _, name := range slices.Sorted(maps.Keys(changed)) {
		if changed[name] {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

// federatedIdentitiesChanged compares the identities the way they are stored, where an empty list and a missing one are the same
func federatedIdentitiesChanged(before, after model.OidcClient) bool {
	beforeJSON, beforeErr := json.Marshal(model.OidcClientCredentials{FederatedIdentities: before.Credentials.FederatedIdentities})
	afterJSON, afterErr := json.Marshal(model.OidcClientCredentials{FederatedIdentities: after.Credentials.FederatedIdentities})
	return beforeErr != nil || afterErr != nil || !bytes.Equal(beforeJSON, afterJSON)
}

// checkClaimMappingPolicyExists reports an unknown policy as not found, instead of letting the insert fail on the foreign key
func checkClaimMappingPolicyExists(ctx context.Context, db *gorm.DB, policyID string) error {
	if policyID == "" {
		return nil
	}

	var count int64
	err := db.WithContext(ctx).Model(&claimmappingpolicy.OidcClaimMappingPolicy{}).Where("id = ?", policyID).Count(&count).Error
	if err != nil {
		return err
	}
	if count == 0 {
		return apperror.NotFound("Claim mapping policy")
	}
	return nil
}

func updateOIDCClientModelFromDto(client *model.OidcClient, input *dto.OidcClientUpdateDto) error {
	// Update fields that remain locally managed for every client type
	client.Notes = input.Notes
	client.RequiresReauthentication = input.RequiresReauthentication
	client.RequiresPushedAuthorizationRequests = input.RequiresPushedAuthorizationRequests
	client.SkipConsent = input.SkipConsent
	if input.DeviceCodeEnabled != nil {
		client.DeviceCodeDisabled = !*input.DeviceCodeEnabled
	}
	client.LaunchURL = input.LaunchURL
	client.IsGroupRestricted = input.IsGroupRestricted
	client.Disabled = input.Disabled

	// An empty policy id leaves the column NULL, so the client falls back to the default claim mapping policy
	if input.ClaimMappingPolicyId == "" {
		client.ClaimMappingPolicyId = nil
	} else {
		client.ClaimMappingPolicyId = new(input.ClaimMappingPolicyId)
	}

	// Token lifetimes are optional, so a zero value falls back to the default
	client.AccessTokenDurationMinutes = cmp.Or(input.AccessTokenDurationMinutes, model.DefaultAccessTokenDurationMinutes)
	client.RefreshTokenDurationMinutes = cmp.Or(input.RefreshTokenDurationMinutes, model.DefaultRefreshTokenDurationMinutes)

	// Preserve fields that are sourced from the client metadata document
	if client.IsMetadataDocument() {
		return nil
	}

	// Update registration fields for manually configured clients
	client.Name = input.Name
	client.CallbackURLs = input.CallbackURLs
	client.LogoutCallbackURLs = input.LogoutCallbackURLs
	client.BackchannelLogoutURL = input.BackchannelLogoutURL
	client.IsPublic = input.IsPublic
	// PKCE is required for public clients
	client.PkceEnabled = input.IsPublic || input.PkceEnabled
	// Reset any PKCE support prompt if previously flagged
	if !input.PkceEnabled {
		client.PkceSupported = false
	}

	// Replace the federated credentials with the submitted configuration
	federatedIdentities := make([]model.OidcClientFederatedIdentity, len(input.Credentials.FederatedIdentities))
	for i, fi := range input.Credentials.FederatedIdentities {
		// Validate the public keys before storing them
		publicKeys, err := jwkutils.NormalizePublicKeys(fi.PublicKeys)
		if err != nil {
			return apperror.ValidationMessage(fmt.Sprintf("Federated client credential %d has an invalid public key: %v", i+1, err))
		}
		// An empty key list would be stored as no list, which makes the issuer's own keys count and is not what removing the last key asks for
		if fi.PublicKeys != nil && len(publicKeys) == 0 && fi.JWKS == "" {
			return apperror.ValidationMessage(fmt.Sprintf("Federated client credential %d needs at least one public key", i+1))
		}
		if len(publicKeys) > 0 && fi.JWKS != "" {
			return apperror.ValidationMessage(fmt.Sprintf("Federated client credential %d must use either a JWKS URL or public keys, but not both", i+1))
		}

		federatedIdentities[i] = model.OidcClientFederatedIdentity{
			Issuer:           fi.Issuer,
			Audience:         fi.Audience,
			Subject:          fi.Subject,
			JWKS:             fi.JWKS,
			PublicKeys:       publicKeys,
			ReplayProtection: fi.ReplayProtection,
		}
	}
	client.Credentials.FederatedIdentities = federatedIdentities

	return nil
}

func (s *clientService) DeleteClient(ctx context.Context, clientID string, origin auditlogs.Origin) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// The authorizations cascade away with the client, so the users to notify must be resolved inside the transaction
	notifyLogout := func() {}
	if s.backchannelLogout != nil {
		var prepareErr error
		notifyLogout, prepareErr = s.backchannelLogout.PrepareClientNotifications(ctx, tx, clientID)
		if prepareErr != nil {
			// Notifications are best effort and must never block the deletion itself
			slog.ErrorContext(ctx, "Failed to prepare back-channel logout notifications for client", slog.String("clientId", clientID), slog.Any("error", prepareErr))
		}
	}

	var client model.OidcClient
	result := tx.
		WithContext(ctx).
		Where("id = ?", clientID).
		Clauses(clause.Returning{}).
		Delete(&client)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("OIDC client")
	}
	s.auditLog.Record(ctx, auditlogs.EventClientDeleted, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, tx)

	err := tx.Commit().Error
	if err != nil {
		return err
	}

	// The deleted client keeps serving its signed-in users, so tell it to end their sessions
	notifyLogout()

	// Delete images if present
	// Note that storage operations must be done outside of a transaction
	if client.ImageType != nil && *client.ImageType != "" {
		old := ClientImagePath(client.ID, "", *client.ImageType)
		_ = s.fileStorage.Delete(ctx, old)
	}
	if client.DarkImageType != nil && *client.DarkImageType != "" {
		old := ClientImagePath(client.ID, "-dark", *client.DarkImageType)
		_ = s.fileStorage.Delete(ctx, old)
	}

	return nil
}

// ListClientSecrets returns all secrets configured for a client, including the expired ones
func (s *clientService) ListClientSecrets(ctx context.Context, clientID string) ([]model.OidcClientSecret, error) {
	client, err := s.getClientInternal(ctx, clientID, s.db, false)
	if err != nil {
		return nil, err
	}

	return client.Credentials.Secrets, nil
}

// CreateClientSecret adds a new secret to a client and returns both the stored record and the secret's value, which is not recoverable afterwards
func (s *clientService) CreateClientSecret(ctx context.Context, clientID string, input dto.OidcClientSecretCreateDto, origin auditlogs.Origin) (model.OidcClientSecret, string, error) {
	// An expiration date in the past would create a secret that can never be used
	if input.ExpiresAt != nil && !input.ExpiresAt.ToTime().After(time.Now()) {
		return model.OidcClientSecret{}, "", apperror.ValidationMessage("The expiration date of a client secret must be in the future")
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err := s.getClientInternal(ctx, clientID, tx, true)
	if err != nil {
		return model.OidcClientSecret{}, "", fmt.Errorf("error retrieving OIDC client: %w", err)
	}

	if client.IsPublic {
		return model.OidcClientSecret{}, "", apperror.ValidationMessage("Cannot create a secret for a public client")
	}

	if len(client.Credentials.Secrets) >= model.MaxOidcClientSecrets {
		return model.OidcClientSecret{}, "", apperror.ValidationMessage(fmt.Sprintf("A client cannot have more than %d secrets", model.MaxOidcClientSecrets))
	}

	secret, clientSecret, err := newOIDCClientSecret(input)
	if err != nil {
		return model.OidcClientSecret{}, "", err
	}
	client.Credentials.Secrets = append(client.Credentials.Secrets, secret)

	err = tx.
		WithContext(ctx).
		Model(&client).
		Select("Credentials").
		Updates(&client).
		Error
	if err != nil {
		return model.OidcClientSecret{}, "", fmt.Errorf("failed to update OIDC client: %w", err)
	}
	s.auditLog.Record(ctx, auditlogs.EventClientSecretCreated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, tx)

	err = tx.Commit().Error
	if err != nil {
		return model.OidcClientSecret{}, "", fmt.Errorf("failed to commit transaction: %w", err)
	}

	return secret, clientSecret, nil
}

// newOIDCClientSecret keeps the generated value transient while persisting only its hash and prefix
func newOIDCClientSecret(input dto.OidcClientSecretCreateDto) (model.OidcClientSecret, string, error) {
	clientSecret := input.Secret
	if clientSecret == "" {
		var err error
		clientSecret, err = utils.GenerateRandomAlphanumericString(32)
		if err != nil {
			return model.OidcClientSecret{}, "", fmt.Errorf("failed to generate client secret: %w", err)
		}
	}

	secret := model.OidcClientSecret{
		ID:        uuid.NewV4().String(),
		Algorithm: model.OidcClientSecretHashSHA256,
		Hash:      utils.CreateSha256Hash(clientSecret),
		Prefix:    clientSecretPrefix(clientSecret),
		CreatedAt: datatype.DateTime(time.Now()),
		ExpiresAt: input.ExpiresAt,
	}
	return secret, clientSecret, nil
}

// DeleteClientSecret removes a single secret from a client, making it immediately unusable
func (s *clientService) DeleteClientSecret(ctx context.Context, clientID string, secretID string, origin auditlogs.Origin) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err := s.getClientInternal(ctx, clientID, tx, true)
	if err != nil {
		return fmt.Errorf("error retrieving OIDC client: %w", err)
	}

	countBefore := len(client.Credentials.Secrets)
	client.Credentials.Secrets = slices.DeleteFunc(client.Credentials.Secrets, func(secret model.OidcClientSecret) bool {
		return secret.ID == secretID
	})
	if len(client.Credentials.Secrets) == countBefore {
		return apperror.NotFound("Client secret")
	}

	err = tx.
		WithContext(ctx).
		Model(&client).
		Select("Credentials").
		Updates(&client).
		Error
	if err != nil {
		return fmt.Errorf("failed to update OIDC client: %w", err)
	}
	s.auditLog.Record(ctx, auditlogs.EventClientSecretDeleted, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, tx)

	err = tx.Commit().Error
	if err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// clientSecretPrefix returns the leading characters of a secret that are stored in clear text to help admins tell secrets apart
func clientSecretPrefix(clientSecret string) string {
	if len(clientSecret) <= model.OidcClientSecretPrefixLength {
		return ""
	}

	return clientSecret[:model.OidcClientSecretPrefixLength]
}

func (s *clientService) GetClientLogo(ctx context.Context, clientID string, light bool) (io.ReadCloser, int64, string, error) {
	client, err := s.getClientInternal(ctx, clientID, s.db, false)
	if err != nil {
		return nil, 0, "", err
	}

	// Each variant falls back to the other one, so a client with a single logo shows it in both themes
	var suffix string
	var ext string
	switch {
	case client.HasDarkLogo() && (!light || !client.HasLogo()):
		suffix = "-dark"
		ext = *client.DarkImageType
	case client.HasLogo():
		ext = *client.ImageType
	default:
		return nil, 0, "", apperror.ImageNotFound()
	}

	mimeType := utils.GetImageMimeType(ext)
	if mimeType == "" {
		return nil, 0, "", fmt.Errorf("unsupported image type '%s'", ext)
	}
	key := ClientImagePath(client.ID, suffix, ext)
	reader, size, err := s.fileStorage.Open(ctx, key)
	if err != nil {
		if storage.IsNotExist(err) {
			return nil, 0, "", apperror.ImageNotFound()
		}
		return nil, 0, "", err
	}

	return reader, size, mimeType, nil
}

func (s *clientService) UpdateClientLogo(ctx context.Context, clientID string, file *multipart.FileHeader, light bool) error {
	fileType := strings.ToLower(utils.GetFileExtension(file.Filename))
	if mimeType := utils.GetImageMimeType(fileType); mimeType == "" {
		return apperror.UnsupportedFileType("")
	}

	var darkSuffix string
	if !light {
		darkSuffix = "-dark"
	}

	imagePath := ClientImagePath(clientID, darkSuffix, fileType)
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()
	strippedReader, err := imageutil.StripMetadata(reader, fileType)
	if errors.Is(err, imageutil.ErrInvalidImage) {
		return apperror.InvalidImage(err)
	}
	if err != nil {
		return err
	}

	err = s.fileStorage.Save(ctx, imagePath, strippedReader)
	if err != nil {
		return err
	}

	err = s.updateClientLogoType(ctx, clientID, fileType, light)
	if err != nil {
		return err
	}

	return nil
}

func (s *clientService) DeleteClientLogo(ctx context.Context, clientID string) error {
	return s.deleteClientLogoInternal(ctx, clientID, "", func(client *model.OidcClient) (string, error) {
		if client.ImageType == nil {
			return "", apperror.ImageNotFound()
		}

		oldImageType := *client.ImageType
		client.ImageType = nil
		return oldImageType, nil
	})
}

func (s *clientService) DeleteClientDarkLogo(ctx context.Context, clientID string) error {
	return s.deleteClientLogoInternal(ctx, clientID, "-dark", func(client *model.OidcClient) (string, error) {
		if client.DarkImageType == nil {
			return "", apperror.ImageNotFound()
		}

		oldImageType := *client.DarkImageType
		client.DarkImageType = nil
		return oldImageType, nil
	})
}

func (s *clientService) deleteClientLogoInternal(ctx context.Context, clientID string, imagePathSuffix string, setClientImage func(*model.OidcClient) (string, error)) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err := s.getClientInternal(ctx, clientID, tx, true)
	if err != nil {
		return err
	}

	oldImageType, err := setClientImage(&client)
	if err != nil {
		return err
	}

	err = tx.
		WithContext(ctx).
		Omit(clause.Associations).
		Save(&client).
		Error
	if err != nil {
		return err
	}

	err = tx.Commit().Error
	if err != nil {
		return err
	}

	// All storage operations must be performed outside of a database transaction
	imagePath := ClientImagePath(client.ID, imagePathSuffix, oldImageType)
	err = s.fileStorage.Delete(ctx, imagePath)
	if err != nil {
		return err
	}

	return nil
}

func (s *clientService) UpdateAllowedUserGroups(ctx context.Context, id string, input dto.OidcUpdateAllowedUserGroupsDto, origin auditlogs.Origin) (client model.OidcClient, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err = s.getClientInternal(ctx, id, tx, true)
	if err != nil {
		return model.OidcClient{}, err
	}

	// Fetch the user groups based on UserGroupIDs in input
	var groups []model.UserGroup
	if len(input.UserGroupIDs) > 0 {
		err = tx.
			WithContext(ctx).
			Where("id IN (?)", input.UserGroupIDs).
			Find(&groups).
			Error
		if err != nil {
			return model.OidcClient{}, err
		}
	}

	err = s.replaceAllowedUserGroups(ctx, tx, &client, groups, origin)
	if err != nil {
		return model.OidcClient{}, err
	}

	err = tx.Commit().Error
	if err != nil {
		return model.OidcClient{}, err
	}
	s.notifyAllowedUserGroupsChanged(ctx, client)

	return client, nil
}

// ChangeAllowedUserGroups computes the allowed groups of a client from its current ones while the client is locked, so concurrent changes can't overwrite each other
// It refuses unknown group IDs, and restricts a client that isn't group restricted yet as soon as it has allowed groups
func (s *clientService) ChangeAllowedUserGroups(ctx context.Context, id string, change func(groupIDs []string) ([]string, error), origin auditlogs.Origin) (client model.OidcClient, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err = s.getClientInternal(ctx, id, tx, true)
	if err != nil {
		return model.OidcClient{}, err
	}

	// Compute the new groups from the current ones
	currentIDs := make([]string, len(client.AllowedUserGroups))
	for i, group := range client.AllowedUserGroups {
		currentIDs[i] = group.ID
	}
	groupIDs, err := change(currentIDs)
	if err != nil {
		return model.OidcClient{}, err
	}

	groups, err := findUserGroups(ctx, tx, groupIDs)
	if err != nil {
		return model.OidcClient{}, err
	}
	err = s.replaceAllowedUserGroups(ctx, tx, &client, groups, origin)
	if err != nil {
		return model.OidcClient{}, err
	}

	// Turn the restriction on in the same transaction, so members of the new groups never lose access in between
	if len(groups) > 0 && !client.IsGroupRestricted {
		err = tx.WithContext(ctx).Model(&client).Update("IsGroupRestricted", true).Error
		if err != nil {
			return model.OidcClient{}, err
		}
		s.auditLog.Record(ctx, auditlogs.EventClientUpdated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name, "changes": "isGroupRestricted"}, tx)
	}

	err = tx.Commit().Error
	if err != nil {
		return model.OidcClient{}, err
	}
	s.notifyAllowedUserGroupsChanged(ctx, client)

	return client, nil
}

// findUserGroups loads the groups with the given IDs and reports the IDs of groups that don't exist
func findUserGroups(ctx context.Context, db *gorm.DB, groupIDs []string) ([]model.UserGroup, error) {
	groupIDs = slices.Compact(slices.Sorted(slices.Values(groupIDs)))
	if len(groupIDs) == 0 {
		return nil, nil
	}

	var groups []model.UserGroup
	err := db.WithContext(ctx).Where("id IN (?)", groupIDs).Find(&groups).Error
	if err != nil {
		return nil, err
	}
	if len(groups) == len(groupIDs) {
		return groups, nil
	}

	unknownIDs := slices.DeleteFunc(groupIDs, func(groupID string) bool {
		return slices.ContainsFunc(groups, func(group model.UserGroup) bool { return group.ID == groupID })
	})
	return nil, apperror.ValidationMessage("Unknown user group IDs: " + strings.Join(unknownIDs, ", "))
}

// replaceAllowedUserGroups replaces the allowed groups of a locked client and records each added and removed group
func (s *clientService) replaceAllowedUserGroups(ctx context.Context, tx *gorm.DB, client *model.OidcClient, groups []model.UserGroup, origin auditlogs.Origin) error {
	previousGroups := client.AllowedUserGroups
	err := tx.
		WithContext(ctx).
		Model(client).
		Omit("AllowedUserGroups.*").
		Association("AllowedUserGroups").
		Replace(groups)
	if err != nil {
		return err
	}

	added, removed := utils.Changes(previousGroups, groups, func(group model.UserGroup) string { return group.ID })
	for _, group := range added {
		s.auditLog.Record(ctx, auditlogs.EventClientGroupAdded, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name, "groupID": group.ID, "groupName": group.FriendlyName}, tx)
	}
	for _, group := range removed {
		s.auditLog.Record(ctx, auditlogs.EventClientGroupRemoved, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name, "groupID": group.ID, "groupName": group.FriendlyName}, tx)
	}
	return nil
}

// notifyAllowedUserGroupsChanged brings the client's SCIM provider and signed-in users in line with committed group changes
func (s *clientService) notifyAllowedUserGroupsChanged(ctx context.Context, client model.OidcClient) {
	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	// Notify users who authorized this client but are no longer in any allowed group
	if s.backchannelLogout != nil && client.IsGroupRestricted {
		s.backchannelLogout.NotifyLostGroupAccess(ctx, nil, client.ID)
	}
}

func (s *clientService) ListAuthorizedClients(ctx context.Context, userID string, search string, listRequestOptions utils.ListRequestOptions) ([]model.UserAuthorizedOidcClient, utils.PaginationResponse, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	var user model.User
	err := tx.
		WithContext(ctx).
		Select("id").
		First(&user, "id = ?", userID).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, utils.PaginationResponse{}, apperror.UserNotFound()
	}
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	// Join the clients so the search, the launch URL filter and the name sort can use their columns
	query := tx.
		WithContext(ctx).
		Model(&model.UserAuthorizedOidcClient{}).
		Preload("Client").
		Joins("JOIN oidc_clients ON oidc_clients.id = user_authorized_oidc_clients.client_id").
		Where("user_authorized_oidc_clients.user_id = ?", userID)

	if search != "" {
		query = query.Where("LOWER(oidc_clients.name) LIKE ?", "%"+strings.ToLower(search)+"%")
	}

	// Apply the launch URL filter before pagination so hidden authorizations have their own page count
	if hasLaunchURL, ok := getHasLaunchURLFilter(listRequestOptions); ok {
		if hasLaunchURL {
			query = query.Where("oidc_clients.launch_url IS NOT NULL AND oidc_clients.launch_url <> ''")
		} else {
			query = query.Where("oidc_clients.launch_url IS NULL OR oidc_clients.launch_url = ''")
		}
	}

	// The name lives on the joined client, so the generic sorting of the authorization model cannot handle it
	if listRequestOptions.Sort.Column == "name" {
		query = query.Order("LOWER(oidc_clients.name) " + utils.NormalizeSortDirection(listRequestOptions.Sort.Direction))
	}

	var authorizedClients []model.UserAuthorizedOidcClient
	response, err := utils.PaginateFilterAndSort(listRequestOptions, query, &authorizedClients)

	return authorizedClients, response, err
}

func (s *clientService) RevokeAuthorizedClient(ctx context.Context, userID string, clientID string, origin auditlogs.Origin) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	var authorizedClient model.UserAuthorizedOidcClient
	err := tx.
		WithContext(ctx).
		Preload("Client").
		Where("user_id = ? AND client_id = ?", userID, clientID).
		First(&authorizedClient).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.NotFound("Client authorization")
	}
	if err != nil {
		return err
	}

	// The authorization is gone after the delete, so the client to notify must be resolved inside the transaction
	notifyLogout := func() {}
	if s.backchannelLogout != nil {
		notifyLogout, err = s.backchannelLogout.PrepareAuthorizationNotification(ctx, tx, userID, clientID)
		if err != nil {
			// Notifications are best effort and must never block the revocation itself
			slog.ErrorContext(ctx, "Failed to prepare back-channel logout notification for authorization", slog.String("userId", userID), slog.String("clientId", clientID), slog.Any("error", err))
		}
	}

	err = tx.WithContext(ctx).Delete(&authorizedClient).Error
	if err != nil {
		return err
	}

	if err = RevokeUserClientSessions(ctx, tx, userID, clientID); err != nil {
		return err
	}

	s.auditLog.Record(ctx, auditlogs.EventClientAuthorizationRevoked, origin, userID, auditlogs.Data{"clientID": authorizedClient.Client.ID, "clientName": authorizedClient.Client.Name}, tx)

	err = tx.Commit().Error
	if err != nil {
		return err
	}

	// Tell the client to end the user's session there as well
	notifyLogout()

	return nil
}

func (s *clientService) ListAccessibleOidcClients(ctx context.Context, userID string, search string, listRequestOptions utils.ListRequestOptions) ([]dto.AccessibleOidcClientDto, utils.PaginationResponse, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	var user model.User
	err := tx.
		WithContext(ctx).
		Preload("UserGroups").
		First(&user, "id = ?", userID).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, utils.PaginationResponse{}, apperror.UserNotFound()
	}
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	userGroupIDs := make([]string, len(user.UserGroups))
	for i, group := range user.UserGroups {
		userGroupIDs[i] = group.ID
	}

	// Build the query for accessible clients
	query := tx.
		WithContext(ctx).
		Model(&model.OidcClient{}).
		Preload("UserAuthorizedOidcClients", "user_id = ?", userID).
		Where(`oidc_clients.is_group_restricted = ? OR EXISTS (
			SELECT 1 FROM oidc_clients_allowed_user_groups
			WHERE oidc_clients_allowed_user_groups.oidc_client_id = oidc_clients.id
			AND oidc_clients_allowed_user_groups.user_group_id IN (?))`, false, userGroupIDs).
		Where("oidc_clients.disabled = ?", false)

	if search != "" {
		query = query.Where("LOWER(oidc_clients.name) LIKE ?", "%"+strings.ToLower(search)+"%")
	}

	// Apply the launch URL filter before pagination so the app launcher never contains empty pages
	if hasLaunchURL, ok := getHasLaunchURLFilter(listRequestOptions); ok {
		if hasLaunchURL {
			query = query.Where("oidc_clients.launch_url IS NOT NULL AND oidc_clients.launch_url <> ''")
		} else {
			query = query.Where("oidc_clients.launch_url IS NULL OR oidc_clients.launch_url = ''")
		}
	}

	var clients []model.OidcClient

	// Handle custom sorting for lastUsedAt column
	var response utils.PaginationResponse
	if listRequestOptions.Sort.Column == "lastUsedAt" {
		// Never used clients share a NULL timestamp, so they are ordered by name to keep pages stable
		query = query.
			Joins("LEFT JOIN user_authorized_oidc_clients ON oidc_clients.id = user_authorized_oidc_clients.client_id AND user_authorized_oidc_clients.user_id = ?", userID).
			Order("user_authorized_oidc_clients.last_used_at " + utils.NormalizeSortDirection(listRequestOptions.Sort.Direction) + " NULLS LAST").
			Order("LOWER(oidc_clients.name) ASC")
	}

	response, err = utils.PaginateFilterAndSort(listRequestOptions, query, &clients)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	dtos := make([]dto.AccessibleOidcClientDto, len(clients))
	for i, client := range clients {
		var lastUsedAt *datatype.DateTime
		if len(client.UserAuthorizedOidcClients) > 0 {
			lastUsedAt = &client.UserAuthorizedOidcClients[0].LastUsedAt
		}
		dtos[i] = dto.AccessibleOidcClientDto{
			OidcClientMetaDataDto: dto.OidcClientMetaDataDto{
				ID:          client.ID,
				Name:        client.Name,
				LaunchURL:   client.LaunchURL,
				HasLogo:     client.HasLogo(),
				HasDarkLogo: client.HasDarkLogo(),
				ClientType:  string(client.ClientType),
			},
			LastUsedAt: lastUsedAt,
		}
	}

	return dtos, response, err
}

func getHasLaunchURLFilter(listRequestOptions utils.ListRequestOptions) (bool, bool) {
	values := listRequestOptions.Filters["hasLaunchURL"]
	if len(values) == 0 {
		return false, false
	}

	hasLaunchURL, ok := values[0].(bool)
	return hasLaunchURL, ok
}

func (s *clientService) GetClientPreview(ctx context.Context, clientID string, userID string, scopes []string, authenticationMethod string) (*dto.OidcClientPreviewDto, error) {
	client, err := s.getClientInternal(ctx, clientID, s.db, false)
	if err != nil {
		return nil, err
	}

	var user model.User
	err = s.db.
		WithContext(ctx).
		Preload("UserGroups").
		First(&user, "id = ?", userID).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperror.UserNotFound()
	}
	if err != nil {
		return nil, err
	}

	if !IsUserGroupAllowedToAuthorize(user, client) {
		return nil, apperror.OidcAccessDenied()
	}

	preview, err := s.previewBuilder.BuildClientPreview(ctx, client, userID, scopes, authenticationMethod)
	if err != nil {
		return nil, err
	}
	return &dto.OidcClientPreviewDto{
		IdToken:     preview.IDToken,
		AccessToken: preview.AccessToken,
		UserInfo:    preview.UserInfo,
	}, nil
}

func httpClientWithCheckRedirect(source *http.Client, checkRedirect func(req *http.Request, via []*http.Request) error) *http.Client {
	if source == nil {
		source = http.DefaultClient
	}

	// Create a new client that clones the transport
	client := &http.Client{
		Transport: source.Transport,
	}

	// Assign the CheckRedirect function
	client.CheckRedirect = checkRedirect

	return client
}

func (s *clientService) downloadAndSaveLogoFromURL(parentCtx context.Context, clientID string, raw string, light bool) error {
	u, err := url.Parse(raw)
	if err != nil {
		return apperror.InvalidLogoURL(err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return apperror.InvalidLogoURL(errors.New("URL must use HTTP or HTTPS and include a host"))
	}

	ctx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
	defer cancel()

	client := httpClientWithCheckRedirect(s.httpClient, func(_ *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return apperror.InvalidLogoURL(errors.New("stopped after 10 redirects"))
		}
		return nil
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return apperror.InvalidLogoURL(err)
	}
	req.Header.Set("User-Agent", "pocket-id/oidc-logo-fetcher")
	req.Header.Set("Accept", "image/*")

	resp, err := client.Do(req)
	if err != nil {
		if appErr, ok := errors.AsType[*apperror.Error](err); ok {
			return appErr
		}
		if blockedErr, ok := errors.AsType[*outbound.BlockedError](err); ok {
			return apperror.InvalidLogoURL(blockedErr)
		}
		return apperror.LogoDownloadFailed(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return apperror.LogoDownloadFailed(fmt.Errorf("logo server returned %s", resp.Status))
	}

	const maxLogoSize int64 = 2 * 1024 * 1024 // 2MB
	if resp.ContentLength > maxLogoSize {
		return apperror.LogoTooLarge("2 MB")
	}

	// Prefer extension in path if supported
	ext := utils.GetFileExtension(u.Path)
	if ext == "" || utils.GetImageMimeType(ext) == "" {
		// Otherwise, try to detect from content type
		ext = utils.GetImageExtensionFromMimeType(resp.Header.Get("Content-Type"))
	}

	if ext == "" {
		return apperror.LogoTypeNotSupported()
	}

	var darkSuffix string
	if !light {
		darkSuffix = "-dark"
	}

	limitReader := utils.NewLimitReader(resp.Body, maxLogoSize+1)
	strippedReader, err := imageutil.StripMetadata(limitReader, ext)
	if errors.Is(err, utils.ErrSizeExceeded) {
		return apperror.LogoTooLarge("2 MB")
	} else if err != nil {
		return apperror.LogoDownloadFailed(err)
	}

	imagePath := ClientImagePath(clientID, darkSuffix, ext)
	err = s.fileStorage.Save(ctx, imagePath, strippedReader)
	if errors.Is(err, utils.ErrSizeExceeded) {
		return apperror.LogoTooLarge("2 MB")
	} else if err != nil {
		return apperror.LogoDownloadFailed(err)
	}

	err = s.updateClientLogoType(ctx, clientID, ext, light)
	if err != nil {
		return err
	}

	return nil
}

func (s *clientService) updateClientLogoType(ctx context.Context, clientID string, ext string, light bool) error {
	var darkSuffix string
	if !light {
		darkSuffix = "-dark"
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	// We need to acquire an update lock for the row to be locked, since we'll update it later
	var client model.OidcClient
	err := tx.
		WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&client, "id = ?", clientID).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperror.NotFound("OIDC client")
		}
		return fmt.Errorf("failed to look up client: %w", err)
	}

	var currentType *string
	if light {
		currentType = client.ImageType
		client.ImageType = &ext
	} else {
		currentType = client.DarkImageType
		client.DarkImageType = &ext
	}

	err = tx.
		WithContext(ctx).
		Omit(clause.Associations).
		Save(&client).
		Error
	if err != nil {
		return fmt.Errorf("failed to save updated client: %w", err)
	}

	err = tx.Commit().Error
	if err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Storage operations must be executed outside of a transaction
	if currentType != nil && *currentType != ext {
		old := ClientImagePath(client.ID, darkSuffix, *currentType)
		_ = s.fileStorage.Delete(ctx, old)
	}

	return nil
}

// ClientImagePath returns the storage path of a client logo
// The client ID is hashed because it may contain characters that are unsafe in file names
func ClientImagePath(clientID string, suffix string, extension string) string {
	return path.Join("oidc-client-images", utils.CreateSha256Hash(clientID)+suffix+"."+extension)
}
