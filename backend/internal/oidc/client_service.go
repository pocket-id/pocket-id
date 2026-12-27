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
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	imageutil "github.com/pocket-id/pocket-id/backend/internal/utils/image"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
)

// clientService manages the clients admins set up and the clients users have authorized
type clientService struct {
	db                *gorm.DB
	previewBuilder    *ClientPreviewBuilder
	cimdResolver      *cimdClientResolver
	scimSyncScheduler ScimSyncScheduler
	backchannelLogout BackchannelLogout
	auditLog          AuditLogger
	apiAccess         APIAccessProvider

	httpClient  *http.Client
	fileStorage storage.FileStorage
}

func newClientService(db *gorm.DB, previewBuilder *ClientPreviewBuilder, cimdResolver *cimdClientResolver, scimSyncScheduler ScimSyncScheduler, backchannelLogout BackchannelLogout, auditLog AuditLogger, apiAccess APIAccessProvider, httpClient *http.Client, fileStorage storage.FileStorage) *clientService {
	return &clientService{
		db:                db,
		previewBuilder:    previewBuilder,
		cimdResolver:      cimdResolver,
		scimSyncScheduler: scimSyncScheduler,
		backchannelLogout: backchannelLogout,
		auditLog:          auditLog,
		apiAccess:         apiAccess,
		httpClient:        httpClient,
		fileStorage:       fileStorage,
	}
}

func (s *clientService) GetClient(ctx context.Context, clientID string) (model.Client, error) {
	return s.getClientInternal(ctx, clientID, s.db, false)
}

// RefreshClientMetadata forces a re-fetch of the OAuth Client ID Metadata Document
// for a CIMD client, bypassing the cache TTL, and returns the refreshed client.
func (s *clientService) RefreshClientMetadata(ctx context.Context, clientID string, principal authz.Principal) (model.Client, error) {
	err := s.apiAccess.RequireAdminAccessForClients(ctx, nil, principal, clientID)
	if err != nil {
		return model.Client{}, err
	}

	client, err := s.cimdResolver.RefreshMetadataClient(ctx, clientID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.Client{}, apperror.NotFound("Client")
		}
		return model.Client{}, apperror.ValidationMessage(err.Error())
	}
	return client, nil
}

func (s *clientService) getClientInternal(ctx context.Context, clientID string, tx *gorm.DB, forUpdate bool) (model.Client, error) {
	var client model.Client
	q := tx.
		WithContext(ctx).
		Preload("CreatedBy").
		Preload("AllowedUserGroups")
	if forUpdate {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	q = q.First(&client, "id = ?", clientID)
	if errors.Is(q.Error, gorm.ErrRecordNotFound) {
		return model.Client{}, apperror.NotFound("Client")
	}
	if q.Error != nil {
		return model.Client{}, q.Error
	}
	return client, nil
}

func (s *clientService) ListClients(ctx context.Context, name string, listRequestOptions utils.ListRequestOptions) ([]model.Client, utils.PaginationResponse, error) {
	var clients []model.Client

	query := s.db.
		WithContext(ctx).
		Preload("CreatedBy").
		Preload("AllowedUserGroups").
		Model(&model.Client{})

	if name != "" {
		query = query.Where("name LIKE ?", "%"+name+"%")
	}

	// Sort the allowed user groups relation by its row count because it is not a client column
	if listRequestOptions.Sort.Column == "allowedUserGroups" {
		query = query.Select("clients.*, COUNT(clients_allowed_user_groups.client_id)").
			Joins("LEFT JOIN clients_allowed_user_groups ON clients.id = clients_allowed_user_groups.client_id").
			Group("clients.id").
			Order("COUNT(clients_allowed_user_groups.client_id) " + utils.NormalizeSortDirection(listRequestOptions.Sort.Direction))

		response, err := utils.Paginate(listRequestOptions.Pagination.Page, listRequestOptions.Pagination.Limit, query, &clients)
		return clients, response, err
	}

	response, err := utils.PaginateFilterAndSort(listRequestOptions, query, &clients)
	return clients, response, err
}

func (s *clientService) CreateClient(ctx context.Context, input dto.ClientCreateDto, origin auditlogs.Origin, autoCreateSecret bool) (model.Client, string, error) {
	client := model.Client{
		Base: model.Base{
			ID: input.ID,
		},
	}
	// A client acting as itself has no user to name as the creator
	userID := origin.Principal.UserID
	if userID != "" {
		client.CreatedByID = &userID
	}
	err := updateClientModelFromDto(&client, &input.ClientUpdateDto)
	if err != nil {
		return model.Client{}, "", err
	}

	err = checkClaimMappingPolicyExists(ctx, s.db, input.ClaimMappingPolicyId)
	if err != nil {
		return model.Client{}, "", err
	}

	// A client ID is also the audience of the client's login tokens, so one that names an API would let them pass as that API's tokens without an API grant
	if input.ID != "" && s.apiAccess != nil {
		_, apiExists, _, err := s.apiAccess.AllowedScopesForAudience(ctx, nil, input.ID, canonicalResource(input.ID), SubjectTypeUser)
		if err != nil {
			return model.Client{}, "", err
		}
		if apiExists {
			return model.Client{}, "", apperror.InvalidField("id", "apiResource", "must not be the resource of an API")
		}
	}

	// Generate the initial credential before saving so a failed generation cannot leave a client without its expected secret
	var createdSecret string
	if autoCreateSecret && !client.IsPublic {
		secret, value, err := newClientSecret(dto.ClientSecretCreateDto{})
		if err != nil {
			return model.Client{}, "", err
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
			return model.Client{}, "", apperror.ClientIDAlreadyExists()
		}
		return model.Client{}, "", err
	}
	s.auditLog.Record(ctx, auditlogs.EventClientCreated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, nil)
	if createdSecret != "" {
		s.auditLog.Record(ctx, auditlogs.EventClientSecretCreated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, nil)
	}

	// All storage operations must be executed outside of a transaction
	if input.LogoURL != nil {
		err = s.downloadAndSaveLogoFromURL(ctx, client.ID, *input.LogoURL, true)
		if err != nil {
			return model.Client{}, "", fmt.Errorf("failed to download logo: %w", err)
		}
	}

	if input.DarkLogoURL != nil {
		err = s.downloadAndSaveLogoFromURL(ctx, client.ID, *input.DarkLogoURL, false)
		if err != nil {
			return model.Client{}, "", fmt.Errorf("failed to download dark logo: %w", err)
		}
	}

	return client, createdSecret, nil
}

func (s *clientService) UpdateClient(ctx context.Context, clientID string, update dto.Update[dto.ClientUpdateDto], origin auditlogs.Origin) (model.Client, error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err := s.getClientInternal(ctx, clientID, tx, true)
	if err != nil {
		return model.Client{}, err
	}
	before := client

	// A request can stall between the authorization and here, so whether the client may use Pocket ID's own API is only decided once it is locked
	err = s.apiAccess.RequireAdminAccessForClients(ctx, tx, origin.Principal, client.ID)
	if err != nil {
		return model.Client{}, err
	}

	// Compute the update from the locked client, so a PATCH merges onto the state it saves over
	input, err := update(client)
	if err != nil {
		return model.Client{}, err
	}

	err = updateClientModelFromDto(&client, &input)
	if err != nil {
		return model.Client{}, err
	}

	err = checkClaimMappingPolicyExists(ctx, tx, input.ClaimMappingPolicyId)
	if err != nil {
		return model.Client{}, err
	}

	if !input.IsGroupRestricted {
		// Clear allowed user groups if the restriction is removed
		err = tx.Model(&client).Association("AllowedUserGroups").Clear()
		if err != nil {
			return model.Client{}, err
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
				"TokenSigningAlg",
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
		return model.Client{}, err
	}

	// A public client can't use the client credentials grant, so the API access it held as itself could never be used again
	if !before.IsPublic && client.IsPublic {
		err = s.apiAccess.RemoveClientSubjectAccess(ctx, tx, client.ID)
		if err != nil {
			return model.Client{}, err
		}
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
		return model.Client{}, err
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
			return model.Client{}, fmt.Errorf("failed to download logo: %w", err)
		}
	}

	if input.DarkLogoURL != nil {
		err = s.downloadAndSaveLogoFromURL(ctx, client.ID, *input.DarkLogoURL, false)
		if err != nil {
			return model.Client{}, fmt.Errorf("failed to download dark logo: %w", err)
		}
	}

	return client, nil
}

// clientChanges names the settings an update changed, so the audit log shows what was touched
func clientChanges(before, after model.Client) string {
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
		"tokenSigningAlg":                     before.TokenSigningAlg != after.TokenSigningAlg,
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
func federatedIdentitiesChanged(before, after model.Client) bool {
	beforeJSON, beforeErr := json.Marshal(model.ClientCredentials{FederatedIdentities: before.Credentials.FederatedIdentities})
	afterJSON, afterErr := json.Marshal(model.ClientCredentials{FederatedIdentities: after.Credentials.FederatedIdentities})
	return beforeErr != nil || afterErr != nil || !bytes.Equal(beforeJSON, afterJSON)
}

// checkClaimMappingPolicyExists reports an unknown policy as not found, instead of letting the insert fail on the foreign key
func checkClaimMappingPolicyExists(ctx context.Context, db *gorm.DB, policyID string) error {
	if policyID == "" {
		return nil
	}

	var count int64
	err := db.WithContext(ctx).Model(&claimmappingpolicy.ClaimMappingPolicy{}).Where("id = ?", policyID).Count(&count).Error
	if err != nil {
		return err
	}
	if count == 0 {
		return apperror.NotFound("Claim mapping policy")
	}
	return nil
}

func updateClientModelFromDto(client *model.Client, input *dto.ClientUpdateDto) error {
	// Update fields that remain locally managed for every client type
	client.Notes = input.Notes
	client.RequiresReauthentication = input.RequiresReauthentication
	client.RequiresPushedAuthorizationRequests = input.RequiresPushedAuthorizationRequests
	client.SkipConsent = input.SkipConsent
	if input.DeviceCodeEnabled != nil {
		client.DeviceCodeDisabled = !*input.DeviceCodeEnabled
	}
	client.TokenSigningAlg = input.TokenSigningAlg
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
	federatedIdentities := make([]model.ClientFederatedIdentity, len(input.Credentials.FederatedIdentities))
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

		federatedIdentities[i] = model.ClientFederatedIdentity{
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

	// Granting a client access to an API locks it as well, so no grant can slip in between the check and the deletion
	client, err := s.getClientInternal(ctx, clientID, tx, true)
	if err != nil {
		return err
	}
	err = s.apiAccess.RequireAdminAccessForClients(ctx, tx, origin.Principal, client.ID)
	if err != nil {
		return err
	}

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

	err = tx.WithContext(ctx).Delete(&client).Error
	if err != nil {
		return err
	}
	s.auditLog.Record(ctx, auditlogs.EventClientDeleted, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, tx)

	err = tx.Commit().Error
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
func (s *clientService) ListClientSecrets(ctx context.Context, clientID string) ([]model.ClientSecret, error) {
	client, err := s.getClientInternal(ctx, clientID, s.db, false)
	if err != nil {
		return nil, err
	}

	return client.Credentials.Secrets, nil
}

// CreateClientSecret adds a new secret to a client and returns both the stored record and the secret's value, which is not recoverable afterwards
func (s *clientService) CreateClientSecret(ctx context.Context, clientID string, input dto.ClientSecretCreateDto, origin auditlogs.Origin) (model.ClientSecret, string, error) {
	// An expiration date in the past would create a secret that can never be used
	if input.ExpiresAt != nil && !input.ExpiresAt.ToTime().After(time.Now()) {
		return model.ClientSecret{}, "", apperror.ValidationMessage("The expiration date of a client secret must be in the future")
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err := s.getClientInternal(ctx, clientID, tx, true)
	if err != nil {
		return model.ClientSecret{}, "", fmt.Errorf("error retrieving client: %w", err)
	}
	err = s.apiAccess.RequireAdminAccessForClients(ctx, tx, origin.Principal, client.ID)
	if err != nil {
		return model.ClientSecret{}, "", err
	}

	if client.IsPublic {
		return model.ClientSecret{}, "", apperror.ValidationMessage("Cannot create a secret for a public client")
	}

	if len(client.Credentials.Secrets) >= model.MaxClientSecrets {
		return model.ClientSecret{}, "", apperror.ValidationMessage(fmt.Sprintf("A client cannot have more than %d secrets", model.MaxClientSecrets))
	}

	secret, clientSecret, err := newClientSecret(input)
	if err != nil {
		return model.ClientSecret{}, "", err
	}
	client.Credentials.Secrets = append(client.Credentials.Secrets, secret)

	err = tx.
		WithContext(ctx).
		Model(&client).
		Select("Credentials").
		Updates(&client).
		Error
	if err != nil {
		return model.ClientSecret{}, "", fmt.Errorf("failed to update client: %w", err)
	}
	s.auditLog.Record(ctx, auditlogs.EventClientSecretCreated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, tx)

	err = tx.Commit().Error
	if err != nil {
		return model.ClientSecret{}, "", fmt.Errorf("failed to commit transaction: %w", err)
	}

	return secret, clientSecret, nil
}

// newClientSecret keeps the generated value transient while persisting only its hash and prefix
func newClientSecret(input dto.ClientSecretCreateDto) (model.ClientSecret, string, error) {
	clientSecret := input.Secret
	if clientSecret == "" {
		var err error
		clientSecret, err = utils.GenerateRandomAlphanumericString(32)
		if err != nil {
			return model.ClientSecret{}, "", fmt.Errorf("failed to generate client secret: %w", err)
		}
		clientSecret = clientSecretTokenPrefix + clientSecret
	}

	secret := model.ClientSecret{
		ID:        uuid.NewV4().String(),
		Algorithm: model.ClientSecretHashSHA256,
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
		return fmt.Errorf("error retrieving client: %w", err)
	}
	err = s.apiAccess.RequireAdminAccessForClients(ctx, tx, origin.Principal, client.ID)
	if err != nil {
		return err
	}

	countBefore := len(client.Credentials.Secrets)
	client.Credentials.Secrets = slices.DeleteFunc(client.Credentials.Secrets, func(secret model.ClientSecret) bool {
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
		return fmt.Errorf("failed to update client: %w", err)
	}
	s.auditLog.Record(ctx, auditlogs.EventClientSecretDeleted, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, tx)

	err = tx.Commit().Error
	if err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// clientSecretTokenPrefix starts every client secret Pocket ID generates
const clientSecretTokenPrefix = common.TokenPrefix + "_cs_"

// clientSecretPrefix returns the leading characters of a secret that are stored in clear text to help admins tell secrets apart
func clientSecretPrefix(clientSecret string) string {
	// The token prefix is the same for every generated secret, so the kept characters follow it
	length := model.ClientSecretPrefixLength
	if strings.HasPrefix(clientSecret, clientSecretTokenPrefix) {
		length += len(clientSecretTokenPrefix)
	}

	if len(clientSecret) <= length {
		return ""
	}

	return clientSecret[:length]
}

func (s *clientService) GetClientLogo(ctx context.Context, clientID string, light bool) (io.ReadCloser, int64, string, error) {
	// Load only the image types, because every app a page shows requests its logo
	var client model.Client
	err := s.db.WithContext(ctx).Select("id", "image_type", "dark_image_type").First(&client, "id = ?", clientID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, 0, "", apperror.NotFound("Client")
	}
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

	// Nothing would ever delete the file of a client that doesn't exist
	_, err := s.getClientInternal(ctx, clientID, s.db, false)
	if err != nil {
		return err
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
	strippedReader, err := imageutil.StripMetadata(reader)
	if errors.Is(err, imageutil.ErrInvalidImage) {
		return apperror.InvalidImage(err)
	}
	if errors.Is(err, imageutil.ErrUnsupportedType) {
		return apperror.UnsupportedFileType("")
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
	return s.deleteClientLogoInternal(ctx, clientID, "", func(client *model.Client) (string, error) {
		if client.ImageType == nil {
			return "", apperror.ImageNotFound()
		}

		oldImageType := *client.ImageType
		client.ImageType = nil
		return oldImageType, nil
	})
}

func (s *clientService) DeleteClientDarkLogo(ctx context.Context, clientID string) error {
	return s.deleteClientLogoInternal(ctx, clientID, "-dark", func(client *model.Client) (string, error) {
		if client.DarkImageType == nil {
			return "", apperror.ImageNotFound()
		}

		oldImageType := *client.DarkImageType
		client.DarkImageType = nil
		return oldImageType, nil
	})
}

func (s *clientService) deleteClientLogoInternal(ctx context.Context, clientID string, imagePathSuffix string, setClientImage func(*model.Client) (string, error)) error {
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

func (s *clientService) UpdateAllowedUserGroups(ctx context.Context, id string, input dto.ClientUpdateAllowedUserGroupsDto, origin auditlogs.Origin) (client model.Client, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err = s.getClientInternal(ctx, id, tx, true)
	if err != nil {
		return model.Client{}, err
	}
	err = s.apiAccess.RequireAdminAccessForClients(ctx, tx, origin.Principal, client.ID)
	if err != nil {
		return model.Client{}, err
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
			return model.Client{}, err
		}
	}

	err = s.replaceAllowedUserGroups(ctx, tx, &client, groups, origin)
	if err != nil {
		return model.Client{}, err
	}

	err = tx.Commit().Error
	if err != nil {
		return model.Client{}, err
	}
	s.notifyAllowedUserGroupsChanged(ctx, client)

	return client, nil
}

// ChangeAllowedUserGroups computes the allowed groups of a client from its current ones while the client is locked, so concurrent changes can't overwrite each other
// It refuses unknown group IDs, and restricts a client that isn't group restricted yet as soon as it has allowed groups
func (s *clientService) ChangeAllowedUserGroups(ctx context.Context, id string, change func(groupIDs []string) ([]string, error), origin auditlogs.Origin) (client model.Client, err error) {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	client, err = s.getClientInternal(ctx, id, tx, true)
	if err != nil {
		return model.Client{}, err
	}
	err = s.apiAccess.RequireAdminAccessForClients(ctx, tx, origin.Principal, client.ID)
	if err != nil {
		return model.Client{}, err
	}

	// Compute the new groups from the current ones
	currentIDs := make([]string, len(client.AllowedUserGroups))
	for i, group := range client.AllowedUserGroups {
		currentIDs[i] = group.ID
	}
	groupIDs, err := change(currentIDs)
	if err != nil {
		return model.Client{}, err
	}

	groups, err := findUserGroups(ctx, tx, groupIDs)
	if err != nil {
		return model.Client{}, err
	}
	err = s.replaceAllowedUserGroups(ctx, tx, &client, groups, origin)
	if err != nil {
		return model.Client{}, err
	}

	// Turn the restriction on in the same transaction, so members of the new groups never lose access in between
	if len(groups) > 0 && !client.IsGroupRestricted {
		err = tx.WithContext(ctx).Model(&client).Update("IsGroupRestricted", true).Error
		if err != nil {
			return model.Client{}, err
		}
		s.auditLog.Record(ctx, auditlogs.EventClientUpdated, origin, "", auditlogs.Data{"clientID": client.ID, "clientName": client.Name, "changes": "isGroupRestricted"}, tx)
	}

	err = tx.Commit().Error
	if err != nil {
		return model.Client{}, err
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
func (s *clientService) replaceAllowedUserGroups(ctx context.Context, tx *gorm.DB, client *model.Client, groups []model.UserGroup, origin auditlogs.Origin) error {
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
func (s *clientService) notifyAllowedUserGroupsChanged(ctx context.Context, client model.Client) {
	if s.scimSyncScheduler != nil {
		s.scimSyncScheduler.ScheduleSync(ctx)
	}

	// Notify users who authorized this client but are no longer in any allowed group
	if s.backchannelLogout != nil && client.IsGroupRestricted {
		s.backchannelLogout.NotifyLostGroupAccess(ctx, nil, client.ID)
	}
}

func (s *clientService) ListAuthorizedClients(ctx context.Context, userID string, search string, listRequestOptions utils.ListRequestOptions) ([]model.UserAuthorizedClient, utils.PaginationResponse, error) {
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
		Model(&model.UserAuthorizedClient{}).
		Preload("Client").
		Joins("JOIN clients ON clients.id = user_authorized_clients.client_id").
		Where("user_authorized_clients.user_id = ?", userID)

	if search != "" {
		query = query.Where("LOWER(clients.name) LIKE ?", "%"+strings.ToLower(search)+"%")
	}

	// Apply the launch URL filter before pagination so hidden authorizations have their own page count
	if hasLaunchURL, ok := getHasLaunchURLFilter(listRequestOptions); ok {
		if hasLaunchURL {
			query = query.Where("clients.launch_url IS NOT NULL AND clients.launch_url <> ''")
		} else {
			query = query.Where("clients.launch_url IS NULL OR clients.launch_url = ''")
		}
	}

	// The name lives on the joined client, so the generic sorting of the authorization model cannot handle it
	if listRequestOptions.Sort.Column == "name" {
		query = query.Order("LOWER(clients.name) " + utils.NormalizeSortDirection(listRequestOptions.Sort.Direction))
	}

	var authorizedClients []model.UserAuthorizedClient
	response, err := utils.PaginateFilterAndSort(listRequestOptions, query, &authorizedClients)

	return authorizedClients, response, err
}

func (s *clientService) RevokeAuthorizedClient(ctx context.Context, userID string, clientID string, origin auditlogs.Origin) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	var authorizedClient model.UserAuthorizedClient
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

func (s *clientService) ListAccessibleClients(ctx context.Context, userID string, search string, listRequestOptions utils.ListRequestOptions) ([]dto.AccessibleClientDto, utils.PaginationResponse, error) {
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
		Model(&model.Client{}).
		Preload("UserAuthorizedClients", "user_id = ?", userID).
		Where(`clients.is_group_restricted = ? OR EXISTS (
			SELECT 1 FROM clients_allowed_user_groups
			WHERE clients_allowed_user_groups.client_id = clients.id
			AND clients_allowed_user_groups.user_group_id IN (?))`, false, userGroupIDs).
		Where("clients.disabled = ?", false)

	if search != "" {
		query = query.Where("LOWER(clients.name) LIKE ?", "%"+strings.ToLower(search)+"%")
	}

	// Apply the launch URL filter before pagination so the app launcher never contains empty pages
	if hasLaunchURL, ok := getHasLaunchURLFilter(listRequestOptions); ok {
		if hasLaunchURL {
			query = query.Where("clients.launch_url IS NOT NULL AND clients.launch_url <> ''")
		} else {
			query = query.Where("clients.launch_url IS NULL OR clients.launch_url = ''")
		}
	}

	var clients []model.Client

	// Handle custom sorting for lastUsedAt column
	var response utils.PaginationResponse
	if listRequestOptions.Sort.Column == "lastUsedAt" {
		// Never used clients share a NULL timestamp, so they are ordered by name to keep pages stable
		query = query.
			Joins("LEFT JOIN user_authorized_clients ON clients.id = user_authorized_clients.client_id AND user_authorized_clients.user_id = ?", userID).
			Order("user_authorized_clients.last_used_at " + utils.NormalizeSortDirection(listRequestOptions.Sort.Direction) + " NULLS LAST").
			Order("LOWER(clients.name) ASC")
	}

	response, err = utils.PaginateFilterAndSort(listRequestOptions, query, &clients)
	if err != nil {
		return nil, utils.PaginationResponse{}, err
	}

	dtos := make([]dto.AccessibleClientDto, len(clients))
	for i, client := range clients {
		var lastUsedAt *datatype.DateTime
		if len(client.UserAuthorizedClients) > 0 {
			lastUsedAt = &client.UserAuthorizedClients[0].LastUsedAt
		}
		dtos[i] = dto.AccessibleClientDto{
			ClientMetaDataDto: dto.ClientMetaDataDto{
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

func (s *clientService) GetClientPreview(ctx context.Context, clientID string, userID string, scopes []string, authenticationMethod string) (*dto.ClientPreviewDto, error) {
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
	return &dto.ClientPreviewDto{
		IdToken:     preview.IDToken,
		AccessToken: preview.AccessToken,
		UserInfo:    preview.UserInfo,
	}, nil
}

func (s *clientService) downloadAndSaveLogoFromURL(parentCtx context.Context, clientID string, raw string, light bool) error {
	// The deadline also covers saving the logo, so a stalled storage backend can't hold up the client update
	ctx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
	defer cancel()

	const maxLogoSize int64 = 2 * 1024 * 1024 // 2MB
	data, ext, err := imageutil.Download(ctx, s.httpClient, raw, maxLogoSize)
	switch {
	case errors.Is(err, imageutil.ErrInvalidURL):
		field := "logoUrl"
		if !light {
			field = "darkLogoUrl"
		}
		return apperror.InvalidImageURL(field, err)
	case errors.Is(err, imageutil.ErrUnsupportedType):
		return apperror.LogoTypeNotSupported()
	case errors.Is(err, imageutil.ErrSizeExceeded):
		return apperror.LogoTooLarge("2 MB")
	case err != nil:
		return apperror.LogoDownloadFailed(err)
	}

	strippedReader, err := imageutil.StripMetadata(bytes.NewReader(data))
	if err != nil {
		return apperror.LogoDownloadFailed(err)
	}

	var darkSuffix string
	if !light {
		darkSuffix = "-dark"
	}
	err = s.fileStorage.Save(ctx, ClientImagePath(clientID, darkSuffix, ext), strippedReader)
	if err != nil {
		return apperror.LogoDownloadFailed(err)
	}

	return s.updateClientLogoType(ctx, clientID, ext, light)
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
	var client model.Client
	err := tx.
		WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&client, "id = ?", clientID).
		Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperror.NotFound("Client")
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
	return path.Join("client-images", utils.CreateSha256Hash(clientID)+suffix+"."+extension)
}
