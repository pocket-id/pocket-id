package webauthn

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-fuego/fuego/option"
	francishost "github.com/italypaleale/francis/host"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
)

type SessionStore interface {
	Create(ctx context.Context, userID, authenticationMethod, ipAddress, userAgent string, duration time.Duration, remember bool) (string, error)
	Revoke(ctx context.Context, userID, sessionID string, origin auditlogs.Origin) error
	StartSudo(ctx context.Context, userID, sessionID string) error
}

type AuditLogger interface {
	CreateSignIn(ctx context.Context, event auditlogs.Event, ipAddress, userAgent, userID, browserToken string, tx *gorm.DB) auditlogs.SignInResult
	SendSignInNotification(ctx context.Context, result auditlogs.SignInResult)
	Create(ctx context.Context, event auditlogs.Event, ipAddress, userAgent, userID string, data auditlogs.Data, tx *gorm.DB) (auditlogs.AuditLog, bool)
	Record(ctx context.Context, event auditlogs.Event, origin auditlogs.Origin, userID string, data auditlogs.Data, tx *gorm.DB)
}

type Dependencies struct {
	DB     *gorm.DB
	Actors francishost.Host
	AppURL string
	// TopOrigins are the origins of the pages that may embed Pocket ID in an iframe to sign in or register a passkey there
	TopOrigins []string

	// FileStorage is where the cluster keeps the FIDO metadata it downloaded or an admin placed while downloads are disabled, so every replica reads the same copy
	FileStorage storage.FileStorage
	// MetadataHTTPClient downloads the attestation metadata and the display metadata
	MetadataHTTPClient *http.Client
	// AttestationMetadataURL is where the FIDO metadata that attestations are verified against is downloaded from, and empty never downloads it
	AttestationMetadataURL string
	// DisplayMetadataURL is where the FIDO convenience metadata with the authenticators' names and icons is downloaded from, and empty never downloads it
	DisplayMetadataURL string

	Sessions  SessionStore
	AuditLog  AuditLogger
	AppConfig appconfig.AppConfigResolver

	// CronJobsDisabled skips registering the cron jobs that delete expired rows from the database and download the FIDO metadata, for example in tests
	CronJobsDisabled bool
}

type Module struct {
	service *Service
	handler *handler
}

func New(deps Dependencies) (*Module, error) {
	service, err := newService(deps)
	if err != nil {
		return nil, err
	}

	if !deps.CronJobsDisabled {
		if deps.Actors == nil {
			return nil, errors.New("actor host is required for the WebAuthn cron jobs")
		}

		// Register the cleanup jobs for expired WebAuthn rows
		jobs, err := newCleanupJobs(deps.DB)
		if err != nil {
			return nil, err
		}

		for _, cj := range jobs {
			err = deps.Actors.RegisterBuiltInActor(cj)
			if err != nil {
				return nil, fmt.Errorf("error registering WebAuthn cleanup cron actor %q: %w", cj.ActorType(), err)
			}
		}

		// Register the job that downloads the FIDO metadata once for the whole cluster, which a registration triggers when the attestation metadata is missing
		metadataCron, err := newMetadataJob(deps, service.attestationMetadata.decoder).cronJob()
		if err != nil {
			return nil, err
		}
		err = deps.Actors.RegisterBuiltInActor(metadataCron)
		if err != nil {
			return nil, fmt.Errorf("error registering FIDO metadata cron actor: %w", err)
		}
		service.attestationMetadata.trigger = metadataCron.Service(deps.Actors.Service()).Trigger
	}

	return &Module{
		service: service,
		handler: newHandler(service, deps.AppConfig, deps.AppURL),
	}, nil
}

// PasskeyEndpointsPath is where credential managers look up the passkey endpoints document of a relying party
// nolint:gosec
const PasskeyEndpointsPath = "/.well-known/passkey-endpoints"

// passkeysPagePath is the frontend page where a user adds and manages passkeys, which is the passkeys tab of the account page
// nolint:gosec
const passkeysPagePath = "/settings/account#passkeys"

// RegisterRoutes mounts the WebAuthn registration, login and reauthentication endpoints and the passkey endpoints document
func (m *Module) RegisterRoutes(root, r *authz.Router, loginRateLimit, reauthRateLimit gin.HandlerFunc) {
	root.GET(PasskeyEndpointsPath, authz.Public, httpserver.JSON(http.StatusOK, m.handler.passkeyEndpoints),
		option.Summary("Get passkey endpoints"),
		option.Description("Returns the W3C passkey endpoints document, which tells credential managers where a user adds and manages passkeys"),
		option.Tags("Well Known"),
	)

	r.GET("/webauthn/register/start", authz.AccountPasskeysEnroll, httpserver.Handle(m.handler.beginRegistration))
	r.POST("/webauthn/register/finish", authz.AccountPasskeysEnroll, httpserver.Handle(m.handler.verifyRegistration))

	r.GET("/webauthn/login/start", authz.Public, httpserver.Handle(m.handler.beginLogin))
	r.With(loginRateLimit).POST("/webauthn/login/finish", authz.Public, httpserver.Handle(m.handler.verifyLogin))

	r.POST("/webauthn/logout", authz.AccountSession, httpserver.Handle(m.handler.logout))

	r.With(reauthRateLimit).POST("/webauthn/reauthenticate", authz.AccountSession, httpserver.Handle(m.handler.reauthenticate))

	r.GET("/webauthn/credentials", authz.AccountPasskeys, httpserver.Handle(m.handler.listCredentials))
	r.PATCH("/webauthn/credentials/:id", authz.AccountPasskeys, httpserver.Handle(m.handler.updateCredential))
	r.DELETE("/webauthn/credentials/:id", authz.AccountPasskeys, httpserver.Handle(m.handler.deleteCredential))

	r.GET("/webauthn/authenticator-icons/:aaguid", authz.Public, httpserver.Handle(m.handler.getAuthenticatorIcon))
}

// Run keeps up with the authenticators' names and icons the cluster downloads, until the context is canceled
// It satisfies servicerunner.Service
func (m *Module) Run(ctx context.Context) error {
	m.service.displayMetadata.run(ctx)
	return nil
}

// ConsumeReauthenticationToken implements the OIDC module's ReauthenticationTokenConsumer interface
func (m *Module) ConsumeReauthenticationToken(ctx context.Context, tx *gorm.DB, token string, userID string) (time.Time, error) {
	return m.service.ConsumeReauthenticationToken(ctx, tx, token, userID)
}

// ListCredentials returns the passkeys registered for the given user
// It is consumed by the users module for the admin "manage passkeys" view
func (m *Module) ListCredentials(ctx context.Context, userID string) ([]WebauthnCredential, error) {
	return m.service.ListCredentials(ctx, userID)
}

// DeleteCredential removes a passkey, optionally on behalf of an admin or a client acting for another user
// It is consumed by the users module for the admin "manage passkeys" view
func (m *Module) DeleteCredential(ctx context.Context, userID, credentialID string, origin auditlogs.Origin) error {
	return m.service.DeleteCredential(ctx, userID, credentialID, origin)
}
