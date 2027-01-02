package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/pocket-id/fosite/v2"
	fositeoauth2 "github.com/pocket-id/fosite/v2/handler/oauth2"
	"github.com/pocket-id/fosite/v2/handler/openid"
	"github.com/pocket-id/fosite/v2/handler/pkce"
	"github.com/pocket-id/fosite/v2/handler/rfc8628"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	sessionKindAuthorizeCode = "authorize_code"
	sessionKindAccessToken   = "access_token"
	sessionKindRefreshToken  = "refresh_token"
	sessionKindPKCE          = "pkce"
	sessionKindOpenID        = "openid"
	sessionKindPAR           = "par"
	sessionKindDeviceCode    = "device_code"
	sessionKindUserCode      = "user_code"
	refreshTokenGracePeriod  = time.Minute
)

var (
	_ fosite.Storage                              = (*Store)(nil)
	_ fosite.ClientManager                        = (*Store)(nil)
	_ fosite.PARStorageProvider                   = (*Store)(nil)
	_ fositeoauth2.AuthorizeCodeStorageProvider   = (*Store)(nil)
	_ fositeoauth2.AccessTokenStorageProvider     = (*Store)(nil)
	_ fositeoauth2.RefreshTokenStorageProvider    = (*Store)(nil)
	_ fositeoauth2.TokenRevocationStorageProvider = (*Store)(nil)
	_ rfc8628.DeviceAuthStorageProvider           = (*Store)(nil)
	_ openid.OpenIDConnectRequestStorageProvider  = (*Store)(nil)
	_ pkce.PKCERequestStorageProvider             = (*Store)(nil)
	_ fosite.Transactional                        = (*Store)(nil)
)

// NewStore creates the fosite storage. Exported for packages that need to seed or
// revoke sessions (e.g. the e2e test service).
func NewStore(db *gorm.DB, apiAccess APIAccessProvider) *Store {
	return &Store{db: db, apiAccess: apiAccess}
}

type Store struct {
	db             *gorm.DB
	apiAccess      APIAccessProvider
	issuer         string
	clientResolver fosite.ClientResolver
}

// WithIssuer sets the issuer that is added as an extra audience to access tokens carrying an identity scope, so they can be presented to Pocket ID's own endpoints such as /userinfo
// It returns the store to allow chaining at construction
func (s *Store) WithIssuer(issuer string) *Store {
	s.issuer = issuer
	return s
}

type storedRequester struct {
	Authorize bool `json:"authorize,omitempty"`

	ID                string               `json:"id"`
	RequestedAt       time.Time            `json:"requested_at"`
	ClientID          string               `json:"client_id"`
	RequestedScope    fosite.Arguments     `json:"requested_scope,omitempty"`
	GrantedScope      fosite.Arguments     `json:"granted_scope,omitempty"`
	Form              url.Values           `json:"form,omitempty"`
	Session           *Session             `json:"session,omitempty"`
	RequestedAudience fosite.Arguments     `json:"requested_audience,omitempty"`
	GrantedAudience   fosite.Arguments     `json:"granted_audience,omitempty"`
	Device            bool                 `json:"device,omitempty"`
	UserCodeState     fosite.UserCodeState `json:"user_code_state,omitempty"`

	ResponseTypes        fosite.Arguments        `json:"response_types,omitempty"`
	RedirectURI          string                  `json:"redirect_uri,omitempty"`
	State                string                  `json:"state,omitempty"`
	HandledResponseTypes fosite.Arguments        `json:"handled_response_types,omitempty"`
	ResponseMode         fosite.ResponseModeType `json:"response_mode,omitempty"`
	DefaultResponseMode  fosite.ResponseModeType `json:"default_response_mode,omitempty"`
}

// Satisfies fosite.ClientManager

// GetClient is the lookup behind every client Fosite authenticates or restores from a stored session, so it is where a disabled client is refused
// The error is not fosite.ErrNotFound, which keeps the CIMD resolver from fetching the metadata document of a disabled client again
// Fosite takes any error that isn't one of its own for a failed lookup and asks the client to try again later
func (s *Store) GetClient(ctx context.Context, id string) (fosite.Client, error) {
	loaded, _ := ctx.Value(loadedClientsCtxKey{}).(map[string]Client)
	if client, ok := loaded[id]; ok {
		return client, nil
	}

	clientModel, err := s.firstClientByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fosite.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if clientModel.Disabled {
		return nil, fosite.ErrInvalidClient.WithWrap(apperror.ClientDisabled())
	}

	client, err := s.clientFromModel(ctx, s.dbFor(ctx), clientModel)
	if err != nil {
		return nil, err
	}

	// A request may refresh a metadata document client halfway through, so it always loads that one again
	if loaded != nil && !client.IsMetadataDocument() {
		loaded[id] = client
	}
	return client, nil
}

type loadedClientsCtxKey struct{}

// withLoadedClients makes GetClient load each client only once for a request, because Fosite looks the same one up several times
func withLoadedClients(ctx context.Context) context.Context {
	return context.WithValue(ctx, loadedClientsCtxKey{}, map[string]Client{})
}

// resolvePersistedClient restores a client from storage and falls back to the configured generic resolver for uncached clients
func (s *Store) resolvePersistedClient(ctx context.Context, id string) (fosite.Client, error) {
	if s.clientResolver != nil {
		return s.clientResolver.ResolveClient(ctx, id, s.GetClient)
	}
	return s.GetClient(ctx, id)
}

// clientFromModel populates the provider-specific runtime fields on a stored client
func (s *Store) clientFromModel(ctx context.Context, tx *gorm.DB, clientModel model.Client) (Client, error) {
	client := Client{Client: clientModel}

	// Populate the custom-API scopes and audiences the client may request only when the API feature is wired
	if s.apiAccess != nil {
		apiScopes, apiAudiences, err := s.apiAccess.ClientAPIScopes(ctx, tx, clientModel.ID, clientModel.IsMetadataDocument())
		if err != nil {
			return Client{}, err
		}

		client.apiScopes = apiScopes
		client.apiAudiences = apiAudiences
	}

	customScopes, err := claimmappingpolicy.ClientCustomScopeKeys(ctx, tx, clientModel)
	if err != nil {
		return Client{}, err
	}
	client.customScopes = customScopes

	return client, nil
}

// LoadCIMDClient loads only clients that Pocket ID previously associated with a metadata document
func (s *Store) LoadCIMDClient(ctx context.Context, id string) (fosite.CIMDCachedClient, bool, error) {
	clientModel, err := s.firstClientByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fosite.CIMDCachedClient{}, false, nil
	}
	if err != nil {
		return fosite.CIMDCachedClient{}, false, err
	}
	if !clientModel.IsMetadataDocument() {
		return fosite.CIMDCachedClient{}, false, nil
	}

	client, err := s.clientFromModel(ctx, s.dbFor(ctx), clientModel)
	if err != nil {
		return fosite.CIMDCachedClient{}, false, err
	}
	var expiresAt time.Time
	if clientModel.MetadataExpiresAt != nil {
		expiresAt = time.Time(*clientModel.MetadataExpiresAt)
	}
	// Force incompatible cached entries through discovery so current policy applies before they can be used
	if !clientModel.IsPublic || !clientModel.PkceEnabled || len(clientModel.Credentials.FederatedIdentities) > 0 {
		expiresAt = time.Time{}
	}
	return fosite.CIMDCachedClient{Client: client, ExpiresAt: expiresAt}, true, nil
}

// StoreCIMDClient persists metadata-derived fields while preserving local consent and policy state
func (s *Store) StoreCIMDClient(ctx context.Context, resolved fosite.Client, _ *fosite.ClientMetadataDocument, expiresAt time.Time) (fosite.Client, error) {
	client, ok := resolved.(Client)
	if !ok {
		return nil, errors.New("metadata resolver returned an incompatible client")
	}
	expiry := datatype.DateTime(expiresAt)
	client.MetadataExpiresAt = &expiry

	var changes []string
	var revokeConsent bool
	var stored fosite.Client
	err := withTx(ctx, s.db, func(ctx context.Context) error {
		existing, err := s.firstClientByID(ctx, client.ID)
		found := err == nil
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if found && !existing.IsMetadataDocument() {
			return errors.New("client is already registered without a metadata document")
		}
		if found {
			changes = metadataClientChanges(existing, client.Client)
			// Every detected change except the display name invalidates what the user agreed to
			revokeConsent = slices.ContainsFunc(changes, func(field string) bool { return field != "client_name" })
		}

		// Persist the refreshed metadata and consent invalidation together so a failed deletion cannot suppress the next revocation attempt
		if err := s.upsertMetadataClient(ctx, s.dbFor(ctx), &client.Client, found); err != nil {
			return err
		}

		// A security-relevant document change invalidates consent because it changes what the user previously approved
		// No back-channel logout tokens are sent here, which is safe only because CIMD clients cannot register a backchannel_logout_url today
		// If that URL is ever mapped from the metadata document, resolve the notifications before this delete removes the rows
		if revokeConsent {
			if _, err := s.revokeClientGrants(ctx, client.ID); err != nil {
				return err
			}
		}

		// Reload inside the transaction so DB-managed columns and preloads are populated consistently
		// This bypasses GetClient so an admin can still refresh the metadata of a disabled client
		storedModel, err := s.firstClientByID(ctx, client.ID)
		if err != nil {
			return err
		}
		stored, err = s.clientFromModel(ctx, s.dbFor(ctx), storedModel)
		return err
	})
	if err != nil {
		return nil, err
	}

	if len(changes) > 0 {
		slog.InfoContext(ctx, "Client metadata changed",
			slog.String("client_id", client.ID),
			slog.Any("changed_fields", changes),
		)
	}
	if revokeConsent {
		slog.WarnContext(ctx, "Revoked existing user consent after a security-relevant client metadata change",
			slog.String("client_id", client.ID),
		)
	}

	return stored, nil
}

// revokeClientGrants deletes every consent users gave to a client together with the tokens issued under it, and returns how many of both it deleted
// It also makes the client ask for consent again, because an admin who let it skip the consent screen decided that for the client as it was
// The caller runs it in a transaction so a client never keeps tokens whose consent is gone
func (s *Store) revokeClientGrants(ctx context.Context, clientID string) (int64, error) {
	consents := s.dbFor(ctx).
		Where("client_id = ?", clientID).
		Delete(&model.UserAuthorizedClient{})
	if consents.Error != nil {
		return 0, fmt.Errorf("failed to revoke the consent of the client: %w", consents.Error)
	}

	// Users revoke tokens through their consent, so the tokens issued under it must go with it
	tokens := s.dbFor(ctx).
		Where("client_id = ?", clientID).
		Delete(&OAuth2Session{})
	if tokens.Error != nil {
		return 0, fmt.Errorf("failed to revoke the tokens of the client: %w", tokens.Error)
	}

	err := s.dbFor(ctx).
		Model(&model.Client{}).
		Where("id = ? AND skip_consent = ?", clientID, true).
		Update("skip_consent", false).
		Error
	if err != nil {
		return 0, fmt.Errorf("failed to make the client ask for consent again: %w", err)
	}
	return consents.RowsAffected + tokens.RowsAffected, nil
}

// metadataClientChanges returns the names of security-relevant metadata fields that differ between the stored client and a freshly fetched one
func metadataClientChanges(old, next model.Client) []string {
	var changed []string
	if !slices.Equal([]string(old.CallbackURLs), next.CallbackURLs) {
		changed = append(changed, "redirect_uris")
	}
	if !slices.Equal([]string(old.LogoutCallbackURLs), next.LogoutCallbackURLs) {
		changed = append(changed, "post_logout_redirect_uris")
	}
	if old.IsPublic != next.IsPublic {
		changed = append(changed, "token_endpoint_auth_method")
	}
	if old.Name != next.Name {
		changed = append(changed, "client_name")
	}
	if !slices.Equal(effectiveMetadataGrantTypes(old.MetadataGrantTypes), effectiveMetadataGrantTypes(next.MetadataGrantTypes)) {
		changed = append(changed, "grant_types")
	}
	return changed
}

func effectiveMetadataGrantTypes(grantTypes datatype.StringList) []string {
	if len(grantTypes) == 0 {
		return []string{string(fosite.GrantTypeAuthorizationCode)}
	}
	return grantTypes
}

// upsertMetadataClient inserts a new managed client or updates the metadata-derived columns of an existing one, leaving consent, grants, and group links untouched
func (s *Store) upsertMetadataClient(ctx context.Context, tx *gorm.DB, client *model.Client, update bool) error {
	if !update {
		return tx.WithContext(ctx).
			Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).
			Create(client).Error
	}
	return tx.WithContext(ctx).
		Model(&model.Client{ID: client.ID}).
		Select("Name", "CallbackURLs", "LogoutCallbackURLs", "Credentials",
			"IsPublic", "PkceEnabled", "ClientType", "MetadataExpiresAt",
			"MetadataGrantTypes").
		Updates(client).Error
}

func (s *Store) ClientAssertionJWTValid(ctx context.Context, jti string) error {
	var count int64
	err := s.dbFor(ctx).
		Model(&clientAssertionJTI{}).
		Where("jti = ? AND expires_at > ?", jti, datatype.DateTime(time.Now())).
		Count(&count).
		Error
	if err != nil {
		return err
	}
	if count > 0 {
		return fosite.ErrJTIKnown
	}
	return nil
}

func (s *Store) SetClientAssertionJWT(ctx context.Context, jti string, exp time.Time) error {
	err := s.dbFor(ctx).Create(&clientAssertionJTI{
		JTI:       jti,
		ExpiresAt: datatype.DateTime(exp),
	}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return fosite.ErrJTIKnown
	}
	return err
}

func (s *Store) firstClientByID(ctx context.Context, id string) (model.Client, error) {
	var client model.Client
	err := s.dbFor(ctx).
		Preload("AllowedUserGroups").
		First(&client, "id = ?", id).
		Error
	if err != nil {
		return model.Client{}, err
	}
	return client, nil
}

// Satisfies fositeoauth2.AuthorizeCodeStorage, fositeoauth2.AccessTokenStorage and fositeoauth2.RefreshTokenStorage

func (s *Store) CreateAuthorizeCodeSession(ctx context.Context, signature string, request fosite.Requester) error {
	return s.upsertSession(ctx, sessionKindAuthorizeCode, sessionKey(signature), request, "", fosite.AuthorizeCode)
}

func (s *Store) GetAuthorizeCodeSession(ctx context.Context, _ string, signature string, _ fosite.Session) (fosite.Requester, error) {
	request, active, err := s.getRequesterSession(ctx, sessionKindAuthorizeCode, sessionKey(signature))
	if err != nil {
		return nil, err
	}
	if !active {
		return request, fosite.ErrInvalidatedAuthorizeCode
	}
	return request, nil
}

func (s *Store) InvalidateAuthorizeCodeSession(ctx context.Context, _ string, signature string) error {
	err := s.deactivateSession(ctx, sessionKindAuthorizeCode, sessionKey(signature))

	// The code was active when the token request read it, so a missing active row means a concurrent request redeemed it first
	// Fosite treats that as a second use of the code and revokes the tokens of its grant
	if errors.Is(err, fosite.ErrNotFound) {
		return fosite.ErrInvalidatedAuthorizeCode
	}
	return err
}

func (s *Store) CreateAccessTokenSession(ctx context.Context, signature string, request fosite.Requester) error {
	// userinfo and introspection read the granted audience from the persisted access token session, so an access token granted an identity scope is stored with the issuer added to its audience, letting it be presented to Pocket ID's own identity endpoints
	// A token audienced only to a custom API carries no identity scope here and so never gains the issuer audience
	return s.upsertSession(ctx, sessionKindAccessToken, sessionKey(signature), withIdentityAudience(request, s.issuer), "", fosite.AccessToken)
}

func (s *Store) GetAccessTokenSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	request, _, err := s.getRequesterSession(ctx, sessionKindAccessToken, sessionKey(signature))
	return request, err
}

func (s *Store) CreateRefreshTokenSession(ctx context.Context, signature string, accessSignature string, request fosite.Requester) error {
	return s.upsertSession(ctx, sessionKindRefreshToken, sessionKey(signature), request, sessionKey(accessSignature), fosite.RefreshToken)
}

func (s *Store) GetRefreshTokenSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	session, err := s.getSession(ctx, sessionKindRefreshToken, sessionKey(signature))
	if err != nil {
		return nil, err
	}
	request, err := s.decodeRequester(ctx, session.RequestData)
	if err != nil {
		return nil, err
	}
	// Allow retries briefly after rotation while keeping explicitly revoked tokens inactive
	if !session.Active && (session.RotatedAt == nil || !time.Now().UTC().Before(session.RotatedAt.ToTime().Add(refreshTokenGracePeriod))) {
		return request, fosite.ErrInactiveToken
	}
	return request, nil
}

func (s *Store) DeleteRefreshTokenSession(ctx context.Context, signature string) error {
	return s.deleteSession(ctx, sessionKindRefreshToken, sessionKey(signature))
}

func (s *Store) RotateRefreshToken(ctx context.Context, requestID string, refreshTokenSignature string) error {
	// Atomically start the grace period once so parallel refreshes cannot extend it or revive revoked tokens
	now := time.Now().UTC()
	key := sessionKey(refreshTokenSignature)
	result := s.dbFor(ctx).
		Model(&OAuth2Session{}).
		Where("kind = ? AND key = ? AND request_id = ?", sessionKindRefreshToken, key, requestID).
		Where("active = ? OR rotated_at > ?", true, datatype.DateTime(now.Add(-refreshTokenGracePeriod))).
		Updates(map[string]any{
			"active":     false,
			"rotated_at": gorm.Expr("COALESCE(rotated_at, ?)", datatype.DateTime(now)),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fosite.ErrInactiveToken
	}

	// Revoke only the access token paired with this refresh token so concurrent refreshes keep their access tokens
	session, err := s.getSession(ctx, sessionKindRefreshToken, key)
	if err != nil {
		return err
	}
	return s.deleteSession(ctx, sessionKindAccessToken, session.AccessTokenKey)
}

// Satisfies fositeoauth2.TokenRevocationStorage

func (s *Store) RevokeRefreshToken(ctx context.Context, requestID string) error {
	return s.revokeRefreshTokens(ctx, []string{requestID})
}

// revokeRefreshTokens revokes the usable refresh tokens of the given grants
// Tokens that are already revoked or past their grace period are left alone, so replaying a spent code does not rewrite every refresh token a grant ever had
func (s *Store) revokeRefreshTokens(ctx context.Context, requestIDs []string) error {
	// A refresh rotates the old token and inserts its successor in one transaction
	// If that transaction is still open, Postgres lets this update wait for it and then revokes the old token, but the successor did not exist when the update started, so the update cannot see it and it stays usable
	// Repeating the update catches the successor, and the loop ends with the first update that finds nothing to revoke, since revoked tokens no longer match its condition
	for {
		result := s.dbFor(ctx).
			Model(&OAuth2Session{}).
			Where("kind = ? AND request_id IN ?", sessionKindRefreshToken, requestIDs).
			Where("active = ? OR rotated_at > ?", true, datatype.DateTime(time.Now().UTC().Add(-refreshTokenGracePeriod))).
			Updates(map[string]any{"active": false, "rotated_at": nil})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
	}
}

func (s *Store) RevokeAccessToken(ctx context.Context, requestID string) error {
	return s.dbFor(ctx).
		Where("kind = ? AND request_id = ?", sessionKindAccessToken, requestID).
		Delete(&OAuth2Session{}).
		Error
}

// RevokeSessionsByIDTokenHint revokes the grant the ID token was issued with
// Grants that requested offline_access are left out, because those outlive the logout the ID token is passed to
func (s *Store) RevokeSessionsByIDTokenHint(ctx context.Context, userID, clientID, idTokenJTI string) error {
	// Grants without an ID token are stored with an empty JTI
	if idTokenJTI == "" {
		return nil
	}

	db := s.dbFor(ctx)
	jtiField, err := requestDataField(db, "id_token_claims.jti")
	if err != nil {
		return err
	}
	subjectField, err := requestDataField(db, "subject")
	if err != nil {
		return err
	}

	// Every refresh gives the grant a new ID token, so one from before the last refresh is only found on the spent rows the grant left behind
	var requestIDs []string
	err = db.
		Model(&OAuth2Session{}).
		Where("client_id = ? AND "+subjectField+" = ?", clientID, userID).
		Where(jtiField+" = ? AND NOT "+grantedOfflineAccess(db), idTokenJTI).
		Distinct().
		Pluck("request_id", &requestIDs).
		Error
	if err != nil {
		return err
	}
	return s.revokeRequestIDs(ctx, requestIDs)
}

// RevokeUserClientSessions revokes every grant of the user at the client
// The caller must have collected the sessions of these grants for the logout notifications before, because the grants don't name them afterwards
func RevokeUserClientSessions(ctx context.Context, db *gorm.DB, userID, clientID string) error {
	err := NewStore(db, nil).revokeGrants(ctx, userID, clientID)
	if err != nil {
		return err
	}

	// The grants no longer name their sessions, or each time the user authorizes and revokes the client again would announce all of them again
	subjectField, err := requestDataField(db, "subject")
	if err != nil {
		return err
	}
	return db.
		WithContext(ctx).
		Model(&OAuth2Session{}).
		Where("client_id = ? AND "+subjectField+" = ?", clientID, userID).
		Update("request_data", gorm.Expr(withoutSessionID(db))).
		Error
}

// withoutSessionID is the SQL expression for the request data of a row without the Pocket ID session it was issued in
func withoutSessionID(db *gorm.DB) string {
	if db.Name() == "sqlite" {
		return "json_remove(CAST(request_data AS TEXT), '$.session.sid')"
	}
	return "request_data #- '{session,sid}'"
}

// RevokeUserGrants revokes every grant of the user at every client, offline_access ones included
func RevokeUserGrants(ctx context.Context, db *gorm.DB, userID string) error {
	return NewStore(db, nil).revokeGrants(ctx, userID, "")
}

// RetireAudience ends every grant whose tokens carry the audience, which an API gives up when its resource URI changes or the API is deleted
// The consents given for the audience move to replacement, or are dropped when it is empty, so an API that later claims the audience inherits neither
func RetireAudience(ctx context.Context, tx *gorm.DB, audience, replacement string) error {
	var grantCondition, consentCondition string
	switch tx.Name() {
	case "sqlite":
		grantCondition = "EXISTS (SELECT 1 FROM json_each(CAST(request_data AS TEXT), '$.granted_audience') WHERE value = ?)"
		consentCondition = "EXISTS (SELECT 1 FROM json_each(CAST(scope AS TEXT)) WHERE instr(value, ?) = 1)"
	case "postgres":
		grantCondition = "request_data -> 'granted_audience' @> jsonb_build_array(?::text)"
		consentCondition = "EXISTS (SELECT 1 FROM jsonb_array_elements_text(scope) AS s WHERE starts_with(s, ?))"
	default:
		return fmt.Errorf("unsupported database dialect: %s", tx.Name())
	}

	// Revoke the usable grants through their codes and tokens, so a refresh can't mint tokens for an audience no API answers to anymore, or for the next API that claims it
	var requestIDs []string
	err := tx.WithContext(ctx).
		Model(&OAuth2Session{}).
		Distinct("request_id").
		Where("kind = ? OR (kind IN ? AND (active = ? OR rotated_at > ?))", sessionKindAccessToken, []string{sessionKindAuthorizeCode, sessionKindDeviceCode, sessionKindRefreshToken}, true, datatype.DateTime(time.Now().UTC().Add(-refreshTokenGracePeriod))).
		Where(grantCondition, audience).
		Pluck("request_id", &requestIDs).
		Error
	if err != nil {
		return fmt.Errorf("failed to find the grants of the audience: %w", err)
	}
	err = NewStore(tx, nil).revokeRequestIDs(ctx, requestIDs)
	if err != nil {
		return fmt.Errorf("failed to revoke the grants of the audience: %w", err)
	}

	// Consent keys are qualified by the audience, so rewrite the ones that name it
	// The rows are locked like a consent locks them, so a concurrent consent or retirement can't overwrite the rewrite or be overwritten by it
	prefix := consentAudienceKey(audience)
	var consents []model.UserAuthorizedClient
	err = tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
		Select("user_id", "client_id", "scope").
		Where(consentCondition, prefix).
		Order("user_id, client_id").
		Find(&consents).
		Error
	if err != nil {
		return fmt.Errorf("failed to find the consents of the audience: %w", err)
	}
	for _, consent := range consents {
		scope := make(datatype.StringList, 0, len(consent.Scope))
		for _, key := range consent.Scope {
			if strings.HasPrefix(key, prefix) {
				if replacement == "" {
					continue
				}
				key = consentAudienceKey(replacement) + strings.TrimPrefix(key, prefix)
			}
			if !slices.Contains(scope, key) {
				scope = append(scope, key)
			}
		}
		// A consent that was only given for the audience is gone with it, so the client no longer counts as authorized
		row := tx.WithContext(ctx).Where("user_id = ? AND client_id = ?", consent.UserID, consent.ClientID)
		if len(scope) == 0 {
			err = row.Delete(&model.UserAuthorizedClient{}).Error
		} else {
			err = row.Model(&model.UserAuthorizedClient{}).Update("scope", scope).Error
		}
		if err != nil {
			return fmt.Errorf("failed to update the consent of the audience: %w", err)
		}
	}
	return nil
}

// revokeGrants revokes the usable grants of the user, at the client if one is given
// Grants are found through their refresh and access tokens and through codes that weren't exchanged yet, which become grants once they are
// Access tokens are searched as well because clients without the refresh_token grant never get a refresh token session
func (s *Store) revokeGrants(ctx context.Context, userID, clientID string) error {
	query := s.dbFor(ctx).
		Model(&OAuth2Session{}).
		Where("kind = ? OR (kind IN ? AND (active = ? OR rotated_at > ?))", sessionKindAccessToken, []string{sessionKindAuthorizeCode, sessionKindDeviceCode, sessionKindRefreshToken}, true, datatype.DateTime(time.Now().UTC().Add(-refreshTokenGracePeriod)))
	if clientID != "" {
		query = query.Where("client_id = ?", clientID)
	}

	subjectField, err := requestDataField(query, "subject")
	if err != nil {
		return err
	}

	// A grant has a row for every token issued from it, so the database leaves out the repeated IDs instead of having every row loaded
	var requestIDs []string
	err = query.Where(subjectField+" = ?", userID).Distinct().Pluck("request_id", &requestIDs).Error
	if err != nil {
		return err
	}
	return s.revokeRequestIDs(ctx, requestIDs)
}

// EndBrowserSession revokes the grants issued from the user's Pocket ID session and returns every client the session authorized, so they can be told it ended
// Grants that requested offline_access are kept, because Back-Channel Logout 1.0 lets them outlive the session they were issued in
// Revoked grants are read too, so the client that started an RP-initiated logout is notified although its grant was revoked just before
// Every grant loses the session ID, so clients aren't told about the session twice and the tokens a kept grant still mints no longer name it
// The grants of an expired session keep it instead, because clients are only told about an expired session once the user loses access
func EndBrowserSession(ctx context.Context, db *gorm.DB, userID, sessionID string, expired bool) (clientIDs []string, err error) {
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		clientIDs, err = endBrowserSession(ctx, tx, userID, sessionID, expired)
		return err
	})
	return clientIDs, err
}

func endBrowserSession(ctx context.Context, tx *gorm.DB, userID, sessionID string, expired bool) ([]string, error) {
	subjectField, err := requestDataField(tx, "subject")
	if err != nil {
		return nil, err
	}
	sessionIDField, err := requestDataField(tx, "sid")
	if err != nil {
		return nil, err
	}

	// A grant leaves a row behind for every refresh, so the rows are grouped and rewritten in the database instead of being loaded
	offline := grantedOfflineAccess(tx)
	sessions := tx.
		Model(&OAuth2Session{}).
		Where("kind IN ?", []string{sessionKindAuthorizeCode, sessionKindOpenID, sessionKindAccessToken, sessionKindRefreshToken}).
		Where(subjectField+" = ? AND "+sessionIDField+" = ?", userID, sessionID)

	var grants []struct {
		ClientID  string
		RequestID string
		Offline   bool
	}
	err = sessions.Session(&gorm.Session{}).Distinct("client_id", "request_id", offline+" AS offline").Find(&grants).Error
	if err != nil {
		return nil, err
	}

	clientIDs := map[string]struct{}{}
	var revokedRequestIDs []string
	for _, grant := range grants {
		clientIDs[grant.ClientID] = struct{}{}
		if !grant.Offline {
			revokedRequestIDs = append(revokedRequestIDs, grant.RequestID)
		}
	}

	// A refresh locks its refresh token before the access token, so Postgres would end this or the refresh as a deadlock if the access tokens came first
	if !expired {
		for _, condition := range []string{"kind = ?", "kind <> ?"} {
			err = sessions.Session(&gorm.Session{}).Where(condition, sessionKindRefreshToken).Update("request_data", gorm.Expr(withoutSessionID(tx))).Error
			if err != nil {
				return nil, err
			}
		}
	}

	err = NewStore(tx, nil).revokeRequestIDs(ctx, revokedRequestIDs)
	if err != nil {
		return nil, err
	}
	return mapKeys(clientIDs), nil
}

// GrantSession is a Pocket ID session in which a user authorized a client
type GrantSession struct {
	UserID    string
	ClientID  string
	SessionID string
}

// GrantSessions returns the Pocket ID sessions in which the given users authorized the given clients, read from the refresh tokens of their grants
func GrantSessions(ctx context.Context, db *gorm.DB, userIDs, clientIDs []string) ([]GrantSession, error) {
	if len(userIDs) == 0 || len(clientIDs) == 0 {
		return nil, nil
	}

	subjectField, err := requestDataField(db, "subject")
	if err != nil {
		return nil, err
	}
	sessionIDField, err := requestDataField(db, "sid")
	if err != nil {
		return nil, err
	}

	// Callers pass one entry per authorization, which can be more than one statement may bind parameters
	userIDs = slices.Compact(slices.Sorted(slices.Values(userIDs)))
	clientIDs = slices.Compact(slices.Sorted(slices.Values(clientIDs)))

	var grantSessions []GrantSession
	for chunk := range slices.Chunk(userIDs, 1000) {
		var found []GrantSession
		err = db.
			WithContext(ctx).
			Model(&OAuth2Session{}).
			Select("DISTINCT client_id, "+subjectField+" AS user_id, "+sessionIDField+" AS session_id").
			Where("kind = ? AND client_id IN ?", sessionKindRefreshToken, clientIDs).
			Where(subjectField+" IN ?", chunk).
			Where(sessionIDField + " <> ''").
			Scan(&found).
			Error
		if err != nil {
			return nil, err
		}
		grantSessions = append(grantSessions, found...)
	}
	return grantSessions, nil
}

// requestDataField returns the SQL expression that reads a field of the stored session from the JSON request data
func requestDataField(db *gorm.DB, field string) (string, error) {
	switch db.Name() {
	case "sqlite":
		return "json_extract(CAST(request_data AS TEXT), '$.session." + field + "')", nil
	case "postgres":
		return "request_data #>> '{session," + strings.ReplaceAll(field, ".", ",") + "}'", nil
	default:
		return "", fmt.Errorf("unsupported database dialect: %s", db.Name())
	}
}

// grantedOfflineAccess returns the SQL condition for stored requests that were granted offline_access
func grantedOfflineAccess(db *gorm.DB) string {
	if db.Name() == "sqlite" {
		return "EXISTS (SELECT 1 FROM json_each(CAST(request_data AS TEXT), '$.granted_scope') WHERE value = 'offline_access')"
	}
	return "COALESCE(request_data -> 'granted_scope' @> '\"offline_access\"', FALSE)"
}

func (s *Store) revokeRequestIDs(ctx context.Context, requestIDs []string) error {
	// A user or a busy API can have more grants than one statement may bind parameters
	for chunk := range slices.Chunk(requestIDs, 1000) {
		if err := s.revokeRequestIDChunk(ctx, chunk); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) revokeRequestIDChunk(ctx context.Context, requestIDs []string) error {
	// A code that is not exchanged yet must not mint tokens for a revoked grant
	// This runs before the refresh tokens are revoked, because it waits for an exchange that is still committing, so the refresh token that exchange inserted is already visible to the revocation below
	if err := s.dbFor(ctx).
		Model(&OAuth2Session{}).
		Where("kind IN ? AND request_id IN ?", []string{sessionKindAuthorizeCode, sessionKindDeviceCode}, requestIDs).
		Update("active", false).
		Error; err != nil {
		return err
	}

	if err := s.revokeRefreshTokens(ctx, requestIDs); err != nil {
		return err
	}

	return s.dbFor(ctx).
		Where("kind = ? AND request_id IN ?", sessionKindAccessToken, requestIDs).
		Delete(&OAuth2Session{}).
		Error
}

func mapKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

// Satisfies pkce.PKCERequestStorage

func (s *Store) CreatePKCERequestSession(ctx context.Context, signature string, requester fosite.Requester) error {
	// PKCE sessions share the authorize code lifespan so abandoned ones expire and get cleaned up
	return s.upsertSession(ctx, sessionKindPKCE, sessionKey(signature), requester, "", fosite.AuthorizeCode)
}

func (s *Store) GetPKCERequestSession(ctx context.Context, _ string, signature string, _ fosite.Session) (fosite.Requester, error) {
	request, _, err := s.getRequesterSession(ctx, sessionKindPKCE, sessionKey(signature))
	return request, err
}

// DeletePKCERequestSession leaves the session to the cleanup job, which saves the token request a commit
// Fosite only calls it once the code is invalid, and nothing reads the session after that
func (s *Store) DeletePKCERequestSession(context.Context, string, string) error {
	return nil
}

// Satisfies openid.OpenIDConnectRequestStorage

func (s *Store) CreateOpenIDConnectSession(ctx context.Context, authorizeCode string, requester fosite.Requester) error {
	return s.createOpenIDConnectSession(ctx, sessionKey(authorizeCode), requester)
}

func (s *Store) createOpenIDConnectSession(ctx context.Context, key string, requester fosite.Requester) error {
	// Sessions of the device authorization grant share the device code's key and expire together with the device code
	// An expiry ensures the cleanup job removes sessions whose code is never redeemed
	expiresAtKey := fosite.AuthorizeCode
	if session := requester.GetSession(); session != nil && session.GetExpiresAt(fosite.AuthorizeCode).IsZero() {
		expiresAtKey = fosite.DeviceCode
	}
	return s.upsertSession(ctx, sessionKindOpenID, key, requester, "", expiresAtKey)
}

func (s *Store) GetOpenIDConnectSession(ctx context.Context, authorizeCode string, requester fosite.Requester) (fosite.Requester, error) {
	request, _, err := s.getRequesterSession(ctx, sessionKindOpenID, sessionKey(authorizeCode))
	if errors.Is(err, fosite.ErrNotFound) {
		return nil, openid.ErrNoSessionFound
	}
	if err != nil {
		return nil, err
	}

	// The stored session has neither the mapped claims nor the header, which the token endpoint built from the current user data and the client's current algorithm
	if current, ok := requester.GetSession().(*Session); ok {
		stored := request.GetSession().(*Session)
		stored.IDTokenClaims().Extra = current.IDTokenClaims().Extra
		stored.Headers = current.IDTokenHeaders()
	}
	return request, nil
}

// DeleteOpenIDConnectSession leaves the session to the cleanup job for the same reason as DeletePKCERequestSession
func (s *Store) DeleteOpenIDConnectSession(context.Context, string) error {
	return nil
}

// Satisfies fosite.PARStorage

func (s *Store) CreatePARSession(ctx context.Context, requestURI string, request fosite.AuthorizeRequester) error {
	return s.upsertAuthorizeSession(ctx, sessionKindPAR, sessionKey(requestURI), request, fosite.PushedAuthorizeRequestContext)
}

func (s *Store) GetPARSession(ctx context.Context, requestURI string) (fosite.AuthorizeRequester, error) {
	key := sessionKey(requestURI)
	session, err := s.getSession(ctx, sessionKindPAR, key)
	if err != nil {
		return nil, err
	}
	if !session.Active || session.ExpiresAt == nil || session.ExpiresAt.ToTime().Before(time.Now()) {
		return nil, fosite.ErrNotFound
	}

	result := s.dbFor(ctx).
		Model(&OAuth2Session{}).
		Where("kind = ? AND key = ? AND active = ?", sessionKindPAR, key, true).
		Update("active", false)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, fosite.ErrNotFound
	}

	return s.decodeAuthorizeRequester(ctx, session.RequestData)
}

func (s *Store) DeletePARSession(ctx context.Context, requestURI string) error {
	return s.deleteSession(ctx, sessionKindPAR, sessionKey(requestURI))
}

// Satisfies rfc8628.DeviceAuthStorage

func (s *Store) CreateDeviceAuthSession(ctx context.Context, deviceCodeSignature, userCodeSignature string, request fosite.DeviceRequester) error {
	requestData, err := s.encodeDeviceRequester(request)
	if err != nil {
		return err
	}

	if _, err := s.getSession(ctx, sessionKindUserCode, sessionKey(userCodeSignature)); err == nil {
		return fosite.ErrExistingUserCodeSignature
	} else if !errors.Is(err, fosite.ErrNotFound) {
		return err
	}

	expDeviceCode := expiresAt(request.GetSession(), fosite.DeviceCode)
	expUserCode := expiresAt(request.GetSession(), fosite.UserCode)
	if err := s.storeSession(ctx, sessionKindDeviceCode, sessionKey(deviceCodeSignature), request.GetID(), request.GetClient().GetID(), "", true, requestData, expDeviceCode); err != nil {
		return err
	}
	return s.storeSession(ctx, sessionKindUserCode, sessionKey(userCodeSignature), request.GetID(), request.GetClient().GetID(), "", true, requestData, expUserCode)
}

func (s *Store) GetDeviceCodeSession(ctx context.Context, signature string, _ fosite.Session) (fosite.DeviceRequester, error) {
	request, active, err := s.getDeviceRequesterSession(ctx, sessionKindDeviceCode, sessionKey(signature))
	if err != nil {
		return nil, err
	}
	if !active {
		return request, fosite.ErrInvalidatedDeviceCode
	}
	return request, nil
}

func (s *Store) InvalidateDeviceCodeSession(ctx context.Context, signature string) error {
	session, err := s.getSession(ctx, sessionKindDeviceCode, sessionKey(signature))
	if err != nil {
		return err
	}

	// Only flip rows that are still active so two concurrent token requests for the same
	// device code cannot both pass the single-use check and each mint a token set.
	result := s.dbFor(ctx).
		Model(&OAuth2Session{}).
		Where("kind IN ? AND request_id = ? AND active = ?", []string{sessionKindDeviceCode, sessionKindUserCode}, session.RequestID, true).
		Update("active", false)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		// The device code was active when the token request read it, so a concurrent request redeemed it first
		// Fosite treats that as a second use of the device code and revokes the tokens of its grant
		return fosite.ErrInvalidatedDeviceCode
	}
	return nil
}

func (s *Store) GetDeviceCodeSessionByUserCodeSignature(ctx context.Context, signature string) (fosite.DeviceRequester, error) {
	request, active, err := s.getDeviceRequesterSession(ctx, sessionKindUserCode, sessionKey(signature))
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, fosite.ErrNotFound
	}
	return request, nil
}

// AcceptDeviceCodeSessionByUserCodeSignature returns the stored key of the accepted device code
func (s *Store) AcceptDeviceCodeSessionByUserCodeSignature(ctx context.Context, signature string, request fosite.DeviceRequester) (string, error) {
	var deviceCodeKey string
	err := withTx(ctx, s.db, func(ctx context.Context) error {
		// Verify the currently persisted user-code state because the caller may hold a stale unused request
		userCodeKey := sessionKey(signature)
		userCodeSession, err := s.getSession(ctx, sessionKindUserCode, userCodeKey)
		if err != nil {
			return err
		}
		// Decoding the full requester would resolve the client, which for a metadata document client can be a fetch that must not hold the write lock
		var storedRequest storedRequester
		err = json.Unmarshal([]byte(userCodeSession.RequestData), &storedRequest)
		if err != nil {
			return err
		}
		if !userCodeSession.Active || storedRequest.UserCodeState != fosite.UserCodeUnused {
			return fosite.ErrNotFound
		}

		// Prepare the accepted request before claiming the persisted unused state
		request.SetUserCodeState(fosite.UserCodeAccepted)
		requestData, err := s.encodeDeviceRequester(request)
		if err != nil {
			return err
		}
		deviceCodeSession, err := s.getSessionByRequestID(ctx, sessionKindDeviceCode, userCodeSession.RequestID)
		if err != nil {
			return err
		}

		// Claim the user code by deactivating it only if no competing acceptance already did so
		result := s.dbFor(ctx).
			Model(&OAuth2Session{}).
			Where("kind = ? AND key = ? AND request_id = ? AND active = ?", sessionKindUserCode, userCodeKey, userCodeSession.RequestID, true).
			Updates(map[string]any{
				"active":       false,
				"request_data": requestData,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fosite.ErrNotFound
		}

		// Update the paired device-code session only after the user-code claim succeeds
		result = s.dbFor(ctx).
			Model(&OAuth2Session{}).
			Where("kind = ? AND request_id = ? AND active = ?", sessionKindDeviceCode, userCodeSession.RequestID, true).
			Update("request_data", requestData)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fosite.ErrNotFound
		}

		deviceCodeKey = deviceCodeSession.Key
		return nil
	})
	return deviceCodeKey, err
}

// sessionKey is the key a session is stored under, given the signature or request URI fosite looks it up by
// Hashing keeps every key short enough for the unique index, which the signature of an ML-DSA signed access token exceeds
func sessionKey(signature string) string {
	return utils.CreateSha256Hash(signature)
}

// Satisfies fosite.Transactional
func (s *Store) Transaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return withTx(ctx, s.db, fn)
}

func (s *Store) upsertSession(ctx context.Context, kind string, key string, requester fosite.Requester, accessTokenKey string, expiresAtKey fosite.TokenType) error {
	requestData, err := s.encodeRequester(requester)
	if err != nil {
		return err
	}

	return s.storeSession(ctx, kind, key, requester.GetID(), requester.GetClient().GetID(), accessTokenKey, true, requestData, expiresAt(requester.GetSession(), expiresAtKey))
}

func (s *Store) upsertAuthorizeSession(ctx context.Context, kind string, key string, requester fosite.AuthorizeRequester, expiresAtKey fosite.TokenType) error {
	requestData, err := s.encodeAuthorizeRequester(requester)
	if err != nil {
		return err
	}

	return s.storeSession(ctx, kind, key, requester.GetID(), requester.GetClient().GetID(), "", true, requestData, expiresAt(requester.GetSession(), expiresAtKey))
}

func (s *Store) storeSession(ctx context.Context, kind string, key string, requestID string, clientID string, accessTokenKey string, active bool, requestData string, exp *datatype.DateTime) error {
	session := OAuth2Session{
		Kind:           kind,
		Key:            key,
		RequestID:      requestID,
		ClientID:       clientID,
		AccessTokenKey: accessTokenKey,
		Active:         active,
		RequestData:    requestData,
		ExpiresAt:      exp,
	}

	return s.dbFor(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "kind"}, {Name: "key"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"request_id",
				"client_id",
				"access_token_key",
				"active",
				"request_data",
				"expires_at",
			}),
		}).
		Create(&session).
		Error
}

func (s *Store) getRequesterSession(ctx context.Context, kind string, key string) (fosite.Requester, bool, error) {
	session, err := s.getSession(ctx, kind, key)
	if err != nil {
		return nil, false, err
	}

	requester, err := s.decodeRequester(ctx, session.RequestData)
	if err != nil {
		return nil, false, err
	}

	return requester, session.Active, nil
}

func (s *Store) getDeviceRequesterSession(ctx context.Context, kind string, key string) (fosite.DeviceRequester, bool, error) {
	session, err := s.getSession(ctx, kind, key)
	if err != nil {
		return nil, false, err
	}

	requester, err := s.decodeDeviceRequester(ctx, session.RequestData)
	if err != nil {
		return nil, false, err
	}

	return requester, session.Active, nil
}

func (s *Store) getSession(ctx context.Context, kind string, key string) (session OAuth2Session, err error) {
	err = s.dbFor(ctx).
		Where("kind = ? AND key = ?", kind, key).
		First(&session).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return session, fosite.ErrNotFound
	}
	if err != nil {
		return session, err
	}

	return session, nil
}

func (s *Store) getSessionByRequestID(ctx context.Context, kind string, requestID string) (session OAuth2Session, err error) {
	err = s.dbFor(ctx).
		Where("kind = ? AND request_id = ?", kind, requestID).
		First(&session).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return session, fosite.ErrNotFound
	}
	if err != nil {
		return session, err
	}

	return session, nil
}

func (s *Store) deleteSession(ctx context.Context, kind string, key string) error {
	return s.dbFor(ctx).
		Where("kind = ? AND key = ?", kind, key).
		Delete(&OAuth2Session{}).
		Error
}

func (s *Store) deactivateSession(ctx context.Context, kind string, key string) error {
	result := s.dbFor(ctx).
		Model(&OAuth2Session{}).
		Where("kind = ? AND key = ? AND active = ?", kind, key, true).
		Update("active", false)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fosite.ErrNotFound
	}
	return nil
}

func (s *Store) encodeRequester(requester fosite.Requester) (string, error) {
	stored, err := s.storedRequesterFromRequester(requester)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *Store) encodeAuthorizeRequester(requester fosite.AuthorizeRequester) (string, error) {
	stored, err := s.storedRequesterFromRequester(requester)
	if err != nil {
		return "", err
	}

	stored.Authorize = true
	stored.ResponseTypes = cloneArguments(requester.GetResponseTypes())
	if redirectURI := requester.GetRedirectURI(); redirectURI != nil {
		stored.RedirectURI = redirectURI.String()
	}
	stored.State = requester.GetState()
	stored.ResponseMode = requester.GetResponseMode()
	stored.DefaultResponseMode = requester.GetDefaultResponseMode()

	if ar, ok := requester.(*fosite.AuthorizeRequest); ok {
		stored.HandledResponseTypes = cloneArguments(ar.HandledResponseTypes)
	}

	data, err := json.Marshal(stored)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *Store) encodeDeviceRequester(requester fosite.DeviceRequester) (string, error) {
	stored, err := s.storedRequesterFromRequester(requester)
	if err != nil {
		return "", err
	}

	stored.Device = true
	stored.UserCodeState = requester.GetUserCodeState()

	data, err := json.Marshal(stored)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (s *Store) storedRequesterFromRequester(requester fosite.Requester) (storedRequester, error) {
	if requester == nil {
		return storedRequester{}, fosite.ErrServerError.WithHint("requester must not be nil")
	}

	// The mapped claims can make up most of the data and are built anew for each token, so they aren't stored
	session := *requester.GetSession().(*Session)
	claims := *session.IDTokenClaims()
	claims.Extra = nil
	session.Claims = &claims

	return storedRequester{
		ID:                requester.GetID(),
		RequestedAt:       requester.GetRequestedAt(),
		ClientID:          requester.GetClient().GetID(),
		RequestedScope:    cloneArguments(requester.GetRequestedScopes()),
		GrantedScope:      cloneArguments(requester.GetGrantedScopes()),
		Form:              sanitizeStoredForm(requester.GetRequestForm()),
		Session:           &session,
		RequestedAudience: cloneArguments(requester.GetRequestedAudience()),
		GrantedAudience:   cloneArguments(requester.GetGrantedAudience()),
	}, nil
}

func (s *Store) decodeRequester(ctx context.Context, data string) (fosite.Requester, error) {
	var stored storedRequester
	if err := json.Unmarshal([]byte(data), &stored); err != nil {
		return nil, err
	}
	if stored.Authorize {
		return s.requesterFromStoredAuthorize(ctx, stored)
	}
	return s.requesterFromStored(ctx, stored)
}

func (s *Store) decodeAuthorizeRequester(ctx context.Context, data string) (fosite.AuthorizeRequester, error) {
	var stored storedRequester
	if err := json.Unmarshal([]byte(data), &stored); err != nil {
		return nil, err
	}
	stored.Authorize = true
	return s.requesterFromStoredAuthorize(ctx, stored)
}

func (s *Store) decodeDeviceRequester(ctx context.Context, data string) (fosite.DeviceRequester, error) {
	var stored storedRequester
	if err := json.Unmarshal([]byte(data), &stored); err != nil {
		return nil, err
	}
	stored.Device = true
	return s.requesterFromStoredDevice(ctx, stored)
}

func (s *Store) requesterFromStored(ctx context.Context, stored storedRequester) (fosite.Requester, error) {
	client, err := s.resolvePersistedClient(ctx, stored.ClientID)
	if err != nil {
		return nil, err
	}

	request := fosite.NewRequest()
	request.ID = stored.ID
	request.RequestedAt = stored.RequestedAt
	request.Client = client
	request.RequestedScope = cloneArguments(stored.RequestedScope)
	request.GrantedScope = cloneArguments(stored.GrantedScope)
	request.Form = cloneValues(stored.Form)
	request.Session = stored.Session
	request.RequestedAudience = cloneArguments(stored.RequestedAudience)
	request.GrantedAudience = cloneArguments(stored.GrantedAudience)
	return request, nil
}

func (s *Store) requesterFromStoredDevice(ctx context.Context, stored storedRequester) (fosite.DeviceRequester, error) {
	requester, err := s.requesterFromStored(ctx, stored)
	if err != nil {
		return nil, err
	}

	base := requester.(*fosite.Request)
	request := fosite.NewDeviceRequest()
	request.Request = *base
	request.UserCodeState = stored.UserCodeState
	return request, nil
}

func (s *Store) requesterFromStoredAuthorize(ctx context.Context, stored storedRequester) (fosite.AuthorizeRequester, error) {
	requester, err := s.requesterFromStored(ctx, stored)
	if err != nil {
		return nil, err
	}

	base := requester.(*fosite.Request)
	request := fosite.NewAuthorizeRequest()
	request.Request = *base
	request.ResponseTypes = cloneArguments(stored.ResponseTypes)
	request.State = stored.State
	request.HandledResponseTypes = cloneArguments(stored.HandledResponseTypes)
	request.ResponseMode = stored.ResponseMode
	request.DefaultResponseMode = stored.DefaultResponseMode

	if stored.RedirectURI != "" {
		redirectURI, err := url.Parse(stored.RedirectURI)
		if err != nil {
			return nil, err
		}
		request.RedirectURI = redirectURI
	}

	return request, nil
}

func cloneArguments(arguments fosite.Arguments) fosite.Arguments {
	if len(arguments) == 0 {
		return fosite.Arguments{}
	}
	cloned := make(fosite.Arguments, len(arguments))
	copy(cloned, arguments)
	return cloned
}

func sanitizeStoredForm(values url.Values) url.Values {
	cloned := cloneValues(values)
	cloned.Del("client_secret")
	cloned.Del("client_assertion")
	return cloned
}

func cloneValues(values url.Values) url.Values {
	if len(values) == 0 {
		return url.Values{}
	}
	cloned := make(url.Values, len(values))
	for key, value := range values {
		cloned[key] = append([]string(nil), value...)
	}
	return cloned
}

func expiresAt(session fosite.Session, tokenType fosite.TokenType) *datatype.DateTime {
	if session == nil || tokenType == "" {
		return nil
	}
	exp := session.GetExpiresAt(tokenType)
	if exp.IsZero() {
		return nil
	}
	return new(datatype.DateTime(exp))
}

// dbFor leaves out the transaction GORM starts for every write, because each is a single statement and those that belong together run in withTx
func (s *Store) dbFor(ctx context.Context) *gorm.DB {
	return dbFromContext(ctx, s.db).Session(&gorm.Session{SkipDefaultTransaction: true})
}

// Fosite reaches every storage through a provider accessor, and Store implements all of them itself

func (s *Store) FositeClientManager() fosite.ClientManager {
	return s
}

func (s *Store) AuthorizeCodeStorage() fositeoauth2.AuthorizeCodeStorage {
	return s
}

func (s *Store) AccessTokenStorage() fositeoauth2.AccessTokenStorage {
	return s
}

func (s *Store) RefreshTokenStorage() fositeoauth2.RefreshTokenStorage {
	return s
}

func (s *Store) TokenRevocationStorage() fositeoauth2.TokenRevocationStorage {
	return s
}

func (s *Store) OpenIDConnectRequestStorage() openid.OpenIDConnectRequestStorage {
	return s
}

func (s *Store) PKCERequestStorage() pkce.PKCERequestStorage {
	return s
}

func (s *Store) DeviceAuthStorage() rfc8628.DeviceAuthStorage {
	return s
}

func (s *Store) PARStorage() fosite.PARStorage {
	return s
}
