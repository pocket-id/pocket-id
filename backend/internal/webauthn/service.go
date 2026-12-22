package webauthn

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"slices"
	"time"

	"github.com/go-webauthn/webauthn/metadata"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// authenticationMethodPhishingResistant identifies phishing-resistant authentication, such as passkeys
// It must match the value emitted by the JWT service in the access token's "amr" claim
const authenticationMethodPhishingResistant = "phr"

// enrollmentWindow is how long after a sign-in that allows it an admin may enrol a passkey without proving an existing one
const enrollmentWindow = 10 * time.Minute

// ceremonyTimeout is how long a passkey prompt may stay open, the default WebAuthn recommends when user verification is required
// Slower users need it for steps such as unlocking a password manager or scanning a QR code with their phone
const ceremonyTimeout = 5 * time.Minute

const defaultRPDisplayName = "Pocket ID"

// maxRSAKeyBits bounds passkey RSA keys, because go-webauthn sets no upper limit and verifying with a huge modulus takes minutes
const maxRSAKeyBits = 8192

// maxPasskeysPerUser bounds what a user can store, and every sign-in and registration loads all of the user's passkeys
const maxPasskeysPerUser = 20

// go-webauthn exposes the missing user-verification reason only through DevInfo
const missingUserVerificationErrorInfo = "User verification required but flag not set by authenticator"

type Service struct {
	db       *gorm.DB
	webAuthn *gowebauthn.WebAuthn
	sessions SessionStore
	auditLog AuditLogger

	displayMetadata     *displayMetadata
	attestationMetadata *attestationMetadata
}

func newService(deps Dependencies) (*Service, error) {
	appURL, err := url.Parse(deps.AppURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse app URL: %w", err)
	}

	wa, err := gowebauthn.New(&gowebauthn.Config{
		// Set a default value, it will be set again later
		RPDisplayName: defaultRPDisplayName,
		RPID:          appURL.Hostname(),
		RPOrigins:     []string{deps.AppURL},
		// A ceremony in a cross-origin iframe is only accepted below an embedding page the admin allowed
		RPTopOrigins:       deps.TopOrigins,
		RPAllowCrossOrigin: len(deps.TopOrigins) > 0,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: gowebauthn.TimeoutsConfig{
			Login:        gowebauthn.TimeoutConfig{Enforce: true, Timeout: ceremonyTimeout},
			Registration: gowebauthn.TimeoutConfig{Enforce: true, Timeout: ceremonyTimeout},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to init webauthn object: %w", err)
	}

	// Replicas read the FIDO blobs the cluster downloaded to the file storage, or the ones an admin placed there while downloads are disabled
	display := &displayMetadata{db: deps.DB, storage: deps.FileStorage}
	if deps.DisplayMetadataURL == "" {
		display.handPlacedPath = handPlacedDisplayMetadataPath
	}
	decoder, err := metadata.NewDecoder(metadata.WithIgnoreEntryParsingErrors())
	if err != nil {
		return nil, fmt.Errorf("failed to init FIDO metadata decoder: %w", err)
	}
	attestation := &attestationMetadata{db: deps.DB, storage: deps.FileStorage, decoder: decoder}
	if deps.AttestationMetadataURL == "" {
		attestation.handPlacedPath = attestationMetadataPath
	}

	return &Service{
		db:                  deps.DB,
		webAuthn:            wa,
		sessions:            deps.Sessions,
		auditLog:            deps.AuditLog,
		displayMetadata:     display,
		attestationMetadata: attestation,
	}, nil
}

func (s *Service) BeginRegistration(ctx context.Context, dbConfig *appconfig.AppConfigModel, principal authz.Principal) (*PublicKeyCredentialCreationOptions, error) {
	s.updateWebAuthnConfig(dbConfig)

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	user, err := loadPasskeyUser(ctx, tx, principal.UserID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperror.UserNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load user: %w", err)
	}

	// Check this before the browser prompts for the new passkey, so the ceremony isn't wasted on a registration that would be refused
	err = checkEnrollment(principal, user)
	if err != nil {
		return nil, err
	}

	// Ask for an attestation only when it will be verified, because browsers prompt before sending one
	// The FIDO metadata loads while the user completes the ceremony, and if the cluster has none yet, that also starts its download
	var conveyance protocol.ConveyancePreference
	if _, required := requiredAttestation(dbConfig); required {
		conveyance = protocol.PreferDirectAttestation
		background.Go(func() {
			_, _ = s.attestationMetadata.provider(context.WithoutCancel(ctx))
		})
	}

	options, session, err := s.webAuthn.BeginRegistration(
		user,
		gowebauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			AuthenticatorAttachment: authenticatorAttachment(dbConfig),
			UserVerification:        userVerificationRequirement(dbConfig),
		}),
		gowebauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		gowebauthn.WithCredentialParameters(gowebauthn.CredentialParametersPQCRecommendedL3()),
		gowebauthn.WithExclusions(gowebauthn.Credentials(user.WebAuthnCredentials()).CredentialDescriptors()),
		gowebauthn.WithExtensions(
			gowebauthn.WithExtensionCredProps(), // Required for Firefox Android to properly save the key in Google password manager
			gowebauthn.WithExtensionPRFSupport(),
		),
		gowebauthn.WithConveyancePreference(conveyance),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to begin WebAuthn registration: %w", err)
	}

	sessionToStore := &WebauthnSession{
		ExpiresAt:        datatype.DateTime(session.Expires),
		Challenge:        session.Challenge,
		CredentialParams: session.CredParams,
		UserVerification: string(session.UserVerification),
		Extensions:       session.Extensions,
	}

	err = tx.
		WithContext(ctx).
		Create(&sessionToStore).
		Error
	if err != nil {
		return nil, fmt.Errorf("failed to save WebAuthn session: %w", err)
	}

	err = tx.Commit().Error
	if err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &PublicKeyCredentialCreationOptions{
		Response:  options.Response,
		SessionID: sessionToStore.ID,
	}, nil
}

func (s *Service) VerifyRegistration(ctx context.Context, dbConfig *appconfig.AppConfigModel, sessionID string, principal authz.Principal, credentialCreationData *protocol.ParsedCredentialCreationData, ipAddress, userAgent string) (WebauthnCredential, error) {
	// Load the FIDO metadata before the transaction starts, because the first load reads it from the file storage
	minCertification, attestationRequired := requiredAttestation(dbConfig)
	var metadataProvider metadata.Provider
	if attestationRequired {
		var err error
		metadataProvider, err = s.attestationMetadata.provider(ctx)
		if err != nil {
			return WebauthnCredential{}, apperror.AttestationUnavailable(err)
		}
	}

	// Consume the challenge on its own, so a failed verification can't restore it for another attempt
	var storedSession WebauthnSession
	result := s.db.
		WithContext(ctx).
		Clauses(clause.Returning{}).
		Delete(&storedSession, "id = ? AND expires_at > ?", sessionID, datatype.DateTime(time.Now()))
	if result.Error != nil {
		return WebauthnCredential{}, fmt.Errorf("failed to load WebAuthn session: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return WebauthnCredential{}, apperror.InvalidWebAuthnSession()
	}

	session := gowebauthn.SessionData{
		Challenge:        storedSession.Challenge,
		Expires:          storedSession.ExpiresAt.ToTime(),
		CredParams:       storedSession.CredentialParams,
		UserVerification: protocol.UserVerificationRequirement(storedSession.UserVerification),
		Extensions:       storedSession.Extensions,
		UserID:           []byte(principal.UserID),
	}

	user, err := loadPasskeyUser(ctx, s.db, principal.UserID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return WebauthnCredential{}, apperror.UserNotFound()
	}
	if err != nil {
		return WebauthnCredential{}, fmt.Errorf("failed to load user: %w", err)
	}

	// The check when the registration began isn't enough, because the stored challenge isn't bound to the user who requested it, so one that another account began could be finished here
	err = checkEnrollment(principal, user)
	if err != nil {
		return WebauthnCredential{}, err
	}

	// Self attestation is verified with the new key, so its size has to be checked before the response is verified
	if hasOversizedPublicKey(credentialCreationData.Response.AttestationObject.AuthData.AttData.CredentialPublicKey) {
		return WebauthnCredential{}, apperror.InvalidWebAuthnResponse(fmt.Errorf("RSA public key is larger than %d bits", maxRSAKeyBits))
	}

	credential, err := s.webAuthn.CreateCredential(user, session, credentialCreationData)
	if err != nil {
		return WebauthnCredential{}, classifyPasskeyError(err, apperror.InvalidWebAuthnResponse)
	}
	if err := validateCredentialPolicy(dbConfig, credential); err != nil {
		return WebauthnCredential{}, err
	}
	if attestationRequired {
		err = s.verifyAttestation(ctx, metadataProvider, credential, minCertification)
		if err != nil {
			return WebauthnCredential{}, err
		}
	}

	// Name the passkey after its authenticator model, which is unknown right after the startup or for a model the display metadata doesn't list
	aaguid, err := uuid.FromBytes(credential.Authenticator.AAGUID)
	if err != nil {
		return WebauthnCredential{}, apperror.InvalidWebAuthnResponse(err)
	}
	passkeyName := "New Passkey"
	if name := s.displayMetadata.lookup(aaguid.String()).name; name != "" {
		passkeyName = name + " Passkey"
	}

	credentialToStore := WebauthnCredential{
		Name:            passkeyName,
		CredentialID:    credential.ID,
		AttestationType: credential.AttestationType,
		PublicKey:       credential.PublicKey,
		Transport:       credential.Transport,
		UserID:          user.ID,
		BackupEligible:  credential.Flags.BackupEligible,
		BackupState:     credential.Flags.BackupState,
		AAGUID:          aaguid.String(),
		// The attestation was verified above whenever it is required
		AttestationVerified: attestationRequired,
	}

	// Store the passkey with its audit log entry in a transaction that starts only now, because a SQLite transaction holds the database's write lock from its start
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()
	err = tx.
		WithContext(ctx).
		Create(&credentialToStore).
		Error
	if err != nil {
		return WebauthnCredential{}, fmt.Errorf("failed to store WebAuthn credential: %w", err)
	}

	auditLogData := auditlogs.Data{"credentialID": hex.EncodeToString(credential.ID), "passkeyName": passkeyName}
	s.auditLog.Create(ctx, auditlogs.EventPasskeyAdded, ipAddress, userAgent, user.ID, auditLogData, tx)

	err = tx.Commit().Error
	if err != nil {
		return WebauthnCredential{}, fmt.Errorf("failed to commit transaction: %w", err)
	}

	s.describe(&credentialToStore)
	return credentialToStore, nil
}

// describe fills in what the display metadata knows about the credential's authenticator
// The name is only set if the attestation was verified, because the AAGUID of an unverified passkey is only a claim
func (s *Service) describe(credential *WebauthnCredential) {
	entry := s.displayMetadata.lookup(credential.AAGUID)
	credential.HasIcon = entry.iconLight.length != 0
	if credential.AttestationVerified {
		credential.VerifiedAuthenticatorName = entry.name
	}
}

// checkEnrollment refuses another passkey for a user who has the most allowed, or for an admin who has to prove an existing one first
func checkEnrollment(principal authz.Principal, user *passkeyUser) error {
	if len(user.credentials) >= maxPasskeysPerUser {
		return apperror.ValidationMessage(fmt.Sprintf("You can have at most %d passkeys", maxPasskeysPerUser))
	}
	return requireSudoToEnroll(principal, user)
}

// requireSudoToEnroll makes the browser session of an admin prove an existing passkey before another one is added, since a passkey holds all of the admin's access and outlives the session
// Having no passkey left is no exemption, because a session without sudo may remove them all
func requireSudoToEnroll(principal authz.Principal, user *passkeyUser) error {
	if !user.IsAdmin {
		return nil
	}

	// The setup and a login code from an admin or the CLI are the way back in without a passkey, but only for a short while so a session stolen later can't use it
	if principal.MayEnrollPasskey && time.Since(principal.AuthenticationTime) < enrollmentWindow {
		return nil
	}

	// Without a passkey there is nothing to confirm with, so the admin has to learn how to get back in instead
	err := principal.RequireSudo()
	if err != nil && len(user.credentials) == 0 {
		return apperror.ValidationMessage("To add a passkey, sign in with a new login code that another admin or the command line created for you")
	}
	return err
}

func (s *Service) BeginLogin(ctx context.Context, dbConfig *appconfig.AppConfigModel) (*PublicKeyCredentialRequestOptions, error) {
	options, session, err := s.webAuthn.BeginDiscoverableLogin(
		gowebauthn.WithUserVerification(userVerificationRequirement(dbConfig)),
	)
	if err != nil {
		return nil, err
	}

	sessionToStore := &WebauthnSession{
		ExpiresAt:        datatype.DateTime(session.Expires),
		Challenge:        session.Challenge,
		UserVerification: string(session.UserVerification),
		Extensions:       session.Extensions,
	}

	err = s.db.
		WithContext(ctx).
		Create(&sessionToStore).
		Error
	if err != nil {
		return nil, err
	}

	return &PublicKeyCredentialRequestOptions{
		Response:  options.Response,
		SessionID: sessionToStore.ID,
	}, nil
}

func (s *Service) VerifyLogin(ctx context.Context, dbConfig *appconfig.AppConfigModel, sessionID string, credentialAssertionData *protocol.ParsedCredentialAssertionData, ipAddress, userAgent, browserToken string, remember bool) (model.User, model.LoginTokens, error) {
	// Consume the challenge on its own, so a failed verification can't restore it for another attempt
	var storedSession WebauthnSession
	result := s.db.
		WithContext(ctx).
		Clauses(clause.Returning{}).
		Delete(&storedSession, "id = ? AND expires_at > ?", sessionID, datatype.DateTime(time.Now()))
	if result.Error != nil {
		return model.User{}, model.LoginTokens{}, fmt.Errorf("failed to load WebAuthn session: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return model.User{}, model.LoginTokens{}, apperror.InvalidWebAuthnSession()
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	session := gowebauthn.SessionData{
		Challenge:        storedSession.Challenge,
		Expires:          storedSession.ExpiresAt.ToTime(),
		UserVerification: protocol.UserVerificationRequirement(storedSession.UserVerification),
		Extensions:       storedSession.Extensions,
		CredParams:       storedSession.CredentialParams,
	}
	discardUnrequestedFalseAppIDOutput(session.Extensions, credentialAssertionData)

	var user *passkeyUser
	_, err := s.webAuthn.ValidateDiscoverableLogin(func(_, userHandle []byte) (gowebauthn.User, error) {
		var innerErr error
		user, innerErr = loadPasskeyUser(ctx, tx, string(userHandle))
		// Preserve infrastructure failures through go-webauthn's wrapped callback error
		if innerErr != nil {
			if !errors.Is(innerErr, gorm.ErrRecordNotFound) {
				return nil, apperror.Internal(innerErr)
			}
			return nil, innerErr
		}
		discardOversizedCredentials(user)
		return user, nil
	}, session, credentialAssertionData)

	if err != nil {
		return model.User{}, model.LoginTokens{}, classifyPasskeyError(err, apperror.WebAuthnAuthenticationFailed)
	}
	if user == nil {
		return model.User{}, model.LoginTokens{}, apperror.WebAuthnAuthenticationFailed(errors.New("WebAuthn response did not resolve to a user"))
	}

	if user.Disabled {
		return model.User{}, model.LoginTokens{}, apperror.UserDisabled()
	}

	// Prepare browser recognition and the notification within the login transaction
	signIn := s.auditLog.CreateSignIn(ctx, auditlogs.EventSignIn, ipAddress, userAgent, user.ID, browserToken, tx)
	if !signIn.Created {
		return model.User{}, model.LoginTokens{}, errors.New("failed to create sign-in audit log")
	}

	err = tx.Commit().Error
	if err != nil {
		return model.User{}, model.LoginTokens{}, err
	}

	// Start the session only after the login transaction has committed, since it invokes an actor
	token, err := s.sessions.Create(ctx, user.ID, authenticationMethodPhishingResistant, ipAddress, userAgent, dbConfig.SessionDuration.AsDurationMinutes(), remember, false)
	if err != nil {
		return model.User{}, model.LoginTokens{}, err
	}

	// Deliver the notification only after the login transaction has committed
	s.auditLog.SendSignInNotification(ctx, signIn)
	return user.User, model.LoginTokens{SessionToken: token, KnownBrowserToken: signIn.KnownBrowserToken}, nil
}

func (s *Service) ListCredentials(ctx context.Context, userID string) ([]WebauthnCredential, error) {
	var credentials []WebauthnCredential
	err := s.db.
		WithContext(ctx).
		Find(&credentials, "user_id = ?", userID).
		Error
	if err != nil {
		return nil, err
	}

	for i := range credentials {
		s.describe(&credentials[i])
	}
	return credentials, nil
}

// DeleteCredential removes a passkey of userID on behalf of origin, which is named in the audit log when it isn't the passkey's owner
func (s *Service) DeleteCredential(ctx context.Context, userID string, credentialID string, origin auditlogs.Origin) error {
	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	credential := &WebauthnCredential{}
	result := tx.
		WithContext(ctx).
		Clauses(clause.Returning{}).
		Delete(credential, "id = ? AND user_id = ?", credentialID, userID)
	if result.Error != nil {
		return fmt.Errorf("failed to delete record: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("Passkey")
	}

	s.auditLog.Record(ctx, auditlogs.EventPasskeyRemoved, origin, userID, auditlogs.Data{"credentialID": hex.EncodeToString(credential.CredentialID), "passkeyName": credential.Name}, tx)

	err := tx.Commit().Error
	if err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (s *Service) UpdateCredential(ctx context.Context, userID, credentialID, name string) (WebauthnCredential, error) {
	// Rename the passkey in one statement, so one that is removed in the meantime stays removed
	var credential WebauthnCredential
	result := s.db.
		WithContext(ctx).
		Model(&credential).
		Clauses(clause.Returning{}).
		Where("id = ? AND user_id = ?", credentialID, userID).
		Update("name", name)
	if result.Error != nil {
		return WebauthnCredential{}, result.Error
	}
	if result.RowsAffected == 0 {
		return WebauthnCredential{}, apperror.NotFound("Passkey")
	}

	s.describe(&credential)
	return credential, nil
}

// updateWebAuthnConfig updates the WebAuthn configuration with the app name as it can change during runtime
func (s *Service) updateWebAuthnConfig(dbConfig *appconfig.AppConfigModel) {
	s.webAuthn.Config.RPDisplayName = dbConfig.AppName.String()
}

func userVerificationRequirement(dbConfig *appconfig.AppConfigModel) protocol.UserVerificationRequirement {
	if dbConfig.WebauthnUserVerification == "preferred" {
		return protocol.VerificationPreferred
	}

	return protocol.VerificationRequired
}

func authenticatorAttachment(dbConfig *appconfig.AppConfigModel) protocol.AuthenticatorAttachment {
	switch dbConfig.WebauthnAuthenticatorAttachment {
	case "platform":
		return protocol.Platform
	case "cross-platform":
		return protocol.CrossPlatform
	default:
		return ""
	}
}

func allowsSyncedPasskeys(dbConfig *appconfig.AppConfigModel) bool {
	return dbConfig.WebauthnAllowSyncedPasskeys.IsTrue()
}

func validateCredentialPolicy(dbConfig *appconfig.AppConfigModel, credential *gowebauthn.Credential) error {
	if !allowsSyncedPasskeys(dbConfig) && credential.Flags.BackupEligible {
		return apperror.SyncedPasskeyNotAllowed()
	}

	// Browsers treat the requested attachment as a filter they may ignore, e.g. Windows still offers Windows Hello when only security keys are requested
	// The reported attachment isn't signed by the authenticator, so this enforces the admin's policy rather than proving the authenticator type
	if attachment := authenticatorAttachment(dbConfig); attachment != "" && credential.Authenticator.Attachment != attachment {
		return apperror.AuthenticatorAttachmentNotAllowed()
	}

	return nil
}

// CreateReauthenticationTokenWithSession lets a passkey sign-in that just happened count as reauthentication, so the user isn't asked for their passkey twice in a row
func (s *Service) CreateReauthenticationTokenWithSession(ctx context.Context, principal authz.Principal) (string, error) {
	if principal.AuthenticationMethod != authenticationMethodPhishingResistant || time.Since(principal.AuthenticationTime) > time.Minute {
		return "", apperror.ReauthenticationRequired()
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	reauthToken, err := s.createReauthenticationToken(ctx, tx, principal.UserID)
	if err != nil {
		return "", err
	}

	err = tx.Commit().Error
	if err != nil {
		return "", err
	}

	return reauthToken, nil
}

// CreateReauthenticationTokenWithWebauthn verifies a passkey of the signed-in user, which also puts their session into sudo mode
func (s *Service) CreateReauthenticationTokenWithWebauthn(ctx context.Context, sessionID string, principal authz.Principal, credentialAssertionData *protocol.ParsedCredentialAssertionData) (string, error) {
	// Consume the challenge on its own, so a failed verification can't restore it for another attempt
	var storedSession WebauthnSession
	result := s.db.
		WithContext(ctx).
		Clauses(clause.Returning{}).
		Delete(&storedSession, "id = ? AND expires_at > ?", sessionID, datatype.DateTime(time.Now()))
	if result.Error != nil {
		return "", fmt.Errorf("failed to load WebAuthn session: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return "", apperror.InvalidWebAuthnSession()
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	session := gowebauthn.SessionData{
		Challenge:        storedSession.Challenge,
		Expires:          storedSession.ExpiresAt.ToTime(),
		UserVerification: protocol.UserVerificationRequirement(storedSession.UserVerification),
		Extensions:       storedSession.Extensions,
		CredParams:       storedSession.CredentialParams,
	}
	discardUnrequestedFalseAppIDOutput(session.Extensions, credentialAssertionData)

	// Validate the credential assertion
	var user *passkeyUser
	_, err := s.webAuthn.ValidateDiscoverableLogin(func(_, userHandle []byte) (gowebauthn.User, error) {
		var innerErr error
		user, innerErr = loadPasskeyUser(ctx, tx, string(userHandle))
		// Preserve infrastructure failures through go-webauthn's wrapped callback error
		if innerErr != nil {
			if !errors.Is(innerErr, gorm.ErrRecordNotFound) {
				return nil, apperror.Internal(innerErr)
			}
			return nil, innerErr
		}
		discardOversizedCredentials(user)
		return user, nil
	}, session, credentialAssertionData)

	if err != nil {
		return "", classifyPasskeyError(err, apperror.WebAuthnAuthenticationFailed)
	}
	if user == nil {
		return "", apperror.WebAuthnAuthenticationFailed(errors.New("WebAuthn response did not resolve to a user"))
	}

	// The passkey of another account proves nothing about the user of this session
	if user.ID != principal.UserID {
		return "", apperror.WebAuthnAuthenticationFailed(errors.New("passkey belongs to another user"))
	}

	// Create reauthentication token
	token, err := s.createReauthenticationToken(ctx, tx, user.ID)
	if err != nil {
		return "", err
	}

	err = tx.Commit().Error
	if err != nil {
		return "", err
	}

	// Sudo mode starts only after the transaction has committed, since it invokes an actor
	err = s.sessions.StartSudo(ctx, principal.UserID, principal.SessionID)
	if err != nil {
		return "", err
	}

	return token, nil
}

func hasOversizedPublicKey(publicKey []byte) bool {
	key, err := webauthncose.ParsePublicKey(publicKey)
	if err != nil {
		// go-webauthn rejects a key it can't parse before verifying anything with it
		return false
	}

	rsaKey, ok := key.(webauthncose.RSAPublicKeyData)
	return ok && new(big.Int).SetBytes(rsaKey.Modulus).BitLen() > maxRSAKeyBits
}

// loadPasskeyUser loads a user with their passkeys and returns gorm.ErrRecordNotFound if the user doesn't exist
func loadPasskeyUser(ctx context.Context, tx *gorm.DB, userID string) (*passkeyUser, error) {
	user := &passkeyUser{}
	err := tx.WithContext(ctx).First(&user.User, "id = ?", userID).Error
	if err != nil {
		return nil, err
	}

	err = tx.WithContext(ctx).Find(&user.credentials, "user_id = ?", userID).Error
	if err != nil {
		return nil, fmt.Errorf("failed to load passkeys: %w", err)
	}
	return user, nil
}

// discardOversizedCredentials drops passkeys registered before RSA keys were bounded, so a sign-in can't be pointed at one of them
func discardOversizedCredentials(user *passkeyUser) {
	user.credentials = slices.DeleteFunc(user.credentials, func(credential WebauthnCredential) bool {
		return hasOversizedPublicKey(credential.PublicKey)
	})
}

func classifyPasskeyError(err error, fallback func(error) *apperror.Error) *apperror.Error {
	if appErr, ok := errors.AsType[*apperror.Error](err); ok {
		return appErr
	}

	if protocolError, ok := errors.AsType[*protocol.Error](err); ok &&
		protocolError.Type == protocol.ErrVerification.Type &&
		protocolError.DevInfo == missingUserVerificationErrorInfo {
		return apperror.PasskeyUserVerificationRequired(err)
	}

	return fallback(withDevInfo(err))
}

// withDevInfo appends the reason go-webauthn keeps in DevInfo, because its error message only names the step that failed
func withDevInfo(err error) error {
	if protocolError, ok := errors.AsType[*protocol.Error](err); ok && protocolError.DevInfo != "" {
		return fmt.Errorf("%w: %s", err, protocolError.DevInfo)
	}
	return err
}

func discardUnrequestedFalseAppIDOutput(session protocol.SessionExtensions, credential *protocol.ParsedCredentialAssertionData) {
	if credential == nil || credential.ClientExtensionResults.AppID == nil || *credential.ClientExtensionResults.AppID {
		return
	}

	for _, requested := range session.Requested {
		if requested == protocol.ExtensionAppID {
			return
		}
	}

	// Safari reports appid=false for security keys even when the relying party did not request the legacy extension
	credential.ClientExtensionResults.AppID = nil
}

func (s *Service) ConsumeReauthenticationToken(ctx context.Context, tx *gorm.DB, token string, userID string) (time.Time, error) {
	hashedToken := utils.CreateSha256Hash(token)
	var reauthToken ReauthenticationToken
	result := tx.WithContext(ctx).
		Clauses(clause.Returning{}).
		Delete(&reauthToken, "token = ? AND user_id = ? AND expires_at > ?", hashedToken, userID, datatype.DateTime(time.Now()))

	if result.Error != nil {
		return time.Time{}, result.Error
	}
	if result.RowsAffected == 0 {
		return time.Time{}, apperror.ReauthenticationRequired()
	}
	return reauthToken.CreatedAt.UTC(), nil
}

func (s *Service) createReauthenticationToken(ctx context.Context, tx *gorm.DB, userID string) (string, error) {
	token, err := utils.GenerateRandomAlphanumericString(32)
	if err != nil {
		return "", err
	}

	reauthToken := ReauthenticationToken{
		Token:     utils.CreateSha256Hash(token),
		ExpiresAt: datatype.DateTime(time.Now().Add(3 * time.Minute)),
		UserID:    userID,
	}

	err = tx.WithContext(ctx).Create(&reauthToken).Error
	if err != nil {
		return "", err
	}

	return token, nil
}
