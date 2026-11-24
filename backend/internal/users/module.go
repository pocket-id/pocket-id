package users

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-fuego/fuego/option"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/backchannellogout"
	"github.com/pocket-id/pocket-id/backend/internal/customclaims"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/openapi"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/webauthn"
)

// CustomClaimUpdater applies the default custom claims to new users
type CustomClaimUpdater interface {
	UpdateCustomClaimsForUserInternal(ctx context.Context, userID string, claims []customclaims.CustomClaimCreateDto, tx *gorm.DB) ([]model.CustomClaim, error)
}

// AppAssetProvider serves the default profile picture an admin may have uploaded
type AppAssetProvider interface {
	GetAsset(ctx context.Context, name string) (io.ReadCloser, int64, string, error)
}

// GroupMemberCounter is implemented by the user groups module
type GroupMemberCounter interface {
	FillMemberCounts(ctx context.Context, groups []dto.UserGroupMinimalDto) error
}

// PasskeyManager lists and deletes the passkeys of any user for admins
type PasskeyManager interface {
	ListCredentials(ctx context.Context, userID string) ([]webauthn.WebauthnCredential, error)
	DeleteCredential(ctx context.Context, userID, credentialID string, origin auditlogs.Origin) error
}

// ScimSyncScheduler schedules SCIM after a user change has committed
type ScimSyncScheduler interface {
	ScheduleSync(ctx context.Context)
}

// EmailVerificationSender emails verification links for a user's current email or for an email they want to change to
type EmailVerificationSender interface {
	AllowSend(ctx context.Context, userID string) error
	Send(ctx context.Context, dbConfig *appconfig.AppConfigModel, userID string) error
	RequestEmailChange(ctx context.Context, dbConfig *appconfig.AppConfigModel, userID, newEmail string) error
}

// OwnAccountLimiter limits how often one key, the user's ID, may change their own username or email
type OwnAccountLimiter interface {
	Allow(ctx context.Context, key string) (allowed bool, retryAfter time.Duration, err error)
}

// SessionTerminator ends every session and grant of a user
type SessionTerminator interface {
	SignOutEverywhere(ctx context.Context, userID string, origin auditlogs.Origin) error
	// SignOutDeletedUser is called after the deletion has been committed
	SignOutDeletedUser(ctx context.Context, userID string) error
}

type AuditLogger interface {
	Record(ctx context.Context, event auditlogs.Event, origin auditlogs.Origin, userID string, data auditlogs.Data, tx *gorm.DB)
	KeepUsername(ctx context.Context, userID, username string, tx *gorm.DB) error
}

// PocketIDClients is implemented by the API module
type PocketIDClients interface {
	RequireAdminAccessForNewMembers(ctx context.Context, tx *gorm.DB, principal authz.Principal, groupIDs, userIDs []string) error
}

type Dependencies struct {
	DB                *gorm.DB
	AppConfig         appconfig.AppConfigResolver
	FileStorage       storage.FileStorage
	CacheStorage      storage.FileStorage
	CustomClaims      CustomClaimUpdater
	AppAssets         AppAssetProvider
	WebAuthn          PasskeyManager
	GroupMembers      GroupMemberCounter
	ScimSync          ScimSyncScheduler
	BackchannelLogout *backchannellogout.Service
	Sessions          SessionTerminator
	EmailVerification EmailVerificationSender
	OwnAccountLimiter OwnAccountLimiter
	AuditLog          AuditLogger
	PocketIDClients   PocketIDClients
}

type Module struct {
	service *Service
	handler *handler
}

func New(deps Dependencies) *Module {
	service := newService(deps)
	return &Module{
		service: service,
		handler: newHandler(deps.AppConfig, service, deps.WebAuthn, deps.GroupMembers),
	}
}

func (m *Module) RegisterRoutes(r *authz.Router, profilePictureRateLimit, profilePictureSizeLimit gin.HandlerFunc) {
	admin := r.Group("/admin")
	// Deleting admins or their passkeys could lock every admin out, so these routes also need admin access when the user in the path is an admin
	protected := admin.With(m.ProtectAdmins("id"))
	admin.GET("/users", authz.UsersRead, httpserver.JSON(http.StatusOK, m.handler.listUsersHandler),
		option.Summary("List users"),
		option.Description("Get a paginated list of users with optional search, membership filtering and sorting"),
		option.Tags("Users"),
		option.Query("search", "Search term to filter users"),
		option.Query("inGroup", "ID of a user group to list only its members"),
		option.Query("notInGroup", "ID of a user group to list only users who aren't members"),
		option.QueryArray("filters[userGroups]", "Match membership in any selected user group", reflect.String),
		openapi.List[model.User](),
	)
	r.GET("/users/me", authz.AccountRead, httpserver.JSON(http.StatusOK, m.handler.getCurrentUserHandler),
		option.Summary("Get current user"),
		option.Description("Retrieve information about the currently authenticated user"),
		option.Tags("Users"),
	)
	admin.GET("/users/:id", authz.UsersRead, httpserver.JSON(http.StatusOK, m.handler.getUserHandler),
		option.Summary("Get user by ID"),
		option.Description("Retrieve detailed information about a specific user"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
	)
	admin.POST("/users", authz.UsersWrite, httpserver.BodyJSON(http.StatusCreated, m.handler.createUserHandler),
		option.Summary("Create user"),
		option.Description("Create a new user"),
		option.Tags("Users"),
	)
	updateUserDocs := option.Group(
		option.Summary("Update user"),
		option.Description("Update an existing user by ID, where PATCH changes only the fields in the body"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
	)
	admin.PUT("/users/:id", authz.UsersWrite, httpserver.UpdateJSON(m.handler.updateUserHandler), updateUserDocs)
	admin.PATCH("/users/:id", authz.UsersWrite, httpserver.UpdateJSON(m.handler.updateUserHandler), updateUserDocs)
	admin.GET("/users/:id/groups", authz.UsersRead, httpserver.JSON(http.StatusOK, m.handler.getUserGroupsHandler),
		option.Summary("Get user groups"),
		option.Description("Retrieve all groups a specific user belongs to"),
		option.Tags("Users", "User Groups"),
		option.Path("id", "User ID"),
	)
	admin.GET("/users/:id/webauthn-credentials", authz.UsersRead, httpserver.JSON(http.StatusOK, m.handler.listUserWebauthnCredentialsHandler),
		option.Summary("List user passkeys"),
		option.Description("Retrieve all WebAuthn credentials for a specific user"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
	)
	updateCurrentUserDocs := option.Group(
		option.Summary("Update current user"),
		option.Description("Update the currently authenticated user's information, where PATCH changes only the fields in the body"),
		option.Tags("Users"),
	)
	r.PUT("/users/me", authz.AccountWrite, httpserver.UpdateJSON(m.handler.updateCurrentUserHandler), updateCurrentUserDocs)
	r.PATCH("/users/me", authz.AccountWrite, httpserver.UpdateJSON(m.handler.updateCurrentUserHandler), updateCurrentUserDocs)
	r.GET("/users/me/preferences", authz.AccountRead, httpserver.JSON(http.StatusOK, m.handler.getCurrentUserPreferencesHandler),
		option.Summary("Get current user preferences"),
		option.Description("Retrieve which emails the currently authenticated user gets and whether they may request login codes by email"),
		option.Tags("Users"),
	)
	updateCurrentUserPreferencesDocs := option.Group(
		option.Summary("Update current user preferences"),
		option.Description("Update the currently authenticated user's preferences, where PATCH changes only the fields in the body"),
		option.Tags("Users"),
	)
	r.PUT("/users/me/preferences", authz.AccountWrite, httpserver.UpdateJSON(m.handler.updateCurrentUserPreferencesHandler), updateCurrentUserPreferencesDocs)
	r.PATCH("/users/me/preferences", authz.AccountWrite, httpserver.UpdateJSON(m.handler.updateCurrentUserPreferencesHandler), updateCurrentUserPreferencesDocs)
	protected.DELETE("/users/:id", authz.UsersWrite, httpserver.NoContent(m.handler.deleteUserHandler),
		option.Summary("Delete user"),
		option.Description("Delete a specific user by ID"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
	)
	protected.DELETE("/users/:id/webauthn-credentials/:credentialId", authz.UsersWrite, httpserver.NoContent(m.handler.deleteUserWebauthnCredentialHandler),
		option.Summary("Delete user passkey"),
		option.Description("Delete a specific WebAuthn credential for a user"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
		option.Path("credentialId", "Credential ID"),
	)

	admin.PUT("/users/:id/user-groups", authz.UsersWrite, httpserver.BodyJSON(http.StatusOK, m.handler.updateUserGroups),
		option.Summary("Update user groups"),
		option.Description("Update the groups a specific user belongs to"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
	)

	r.GET("/users/:id/profile-picture.png", authz.Public, httpserver.Handle(m.handler.getUserProfilePictureHandler),
		option.Summary("Get user profile picture"),
		option.Description("Retrieve a specific user's profile picture"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
		openapi.File("PNG image", "image/png"),
	)

	// The size limit reads the whole upload into memory, so the rate limit has to come first
	admin.With(profilePictureRateLimit).Upload(profilePictureSizeLimit).PUT("/users/:id/profile-picture", authz.UsersWrite, httpserver.NoContent(m.handler.updateUserProfilePictureHandler),
		option.Summary("Update user profile picture"),
		option.Description("Update a specific user's profile picture"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
		openapi.Upload("Profile picture image file (PNG, JPG, or JPEG)"),
	)
	r.With(profilePictureRateLimit).Upload(profilePictureSizeLimit).PUT("/users/me/profile-picture", authz.AccountWrite, httpserver.NoContent(m.handler.updateCurrentUserProfilePictureHandler),
		option.Summary("Update current user's profile picture"),
		option.Description("Update the currently authenticated user's profile picture"),
		option.Tags("Users"),
		openapi.Upload("Profile picture image file (PNG, JPG, or JPEG)"),
	)

	admin.DELETE("/users/:id/profile-picture", authz.UsersWrite, httpserver.NoContent(m.handler.resetUserProfilePictureHandler),
		option.Summary("Reset user profile picture"),
		option.Description("Reset a specific user's profile picture to the default"),
		option.Tags("Users"),
		option.Path("id", "User ID"),
	)
	r.DELETE("/users/me/profile-picture", authz.AccountWrite, httpserver.NoContent(m.handler.resetCurrentUserProfilePictureHandler),
		option.Summary("Reset current user's profile picture"),
		option.Description("Reset the currently authenticated user's profile picture to the default"),
		option.Tags("Users"),
	)
}

// ProtectAdmins returns a handler for routes that act on the user named by the path parameter, which rejects a principal without admin access when that user is an admin
func (m *Module) ProtectAdmins(param string) gin.HandlerFunc {
	return func(c *gin.Context) {
		err := m.service.requireAdminAccessFor(c.Request.Context(), authz.PrincipalFrom(c), c.Param(param))
		if err != nil {
			c.Abort()
			_ = c.Error(err)
			return
		}
		c.Next()
	}
}

// RequireAdminAccessFor rejects a principal without admin access that acts on the user when that user is an admin
func (m *Module) RequireAdminAccessFor(ctx context.Context, principal authz.Principal, userID string) error {
	return m.service.requireAdminAccessFor(ctx, principal, userID)
}

// GetUser returns a user with their groups and custom claims
func (m *Module) GetUser(ctx context.Context, userID string) (model.User, error) {
	return m.service.GetUser(ctx, userID)
}

// GetAccount returns a user without their groups and custom claims
func (m *Module) GetAccount(ctx context.Context, userID string) (model.User, error) {
	return m.service.GetAccount(ctx, userID)
}

// DeleteUser deletes a user and their profile picture
func (m *Module) DeleteUser(ctx context.Context, dbConfig *appconfig.AppConfigModel, userID string, allowLdapDelete bool, origin auditlogs.Origin) error {
	return m.service.DeleteUser(ctx, dbConfig, userID, allowLdapDelete, origin)
}

// SyncProfilePicture saves the picture of an external directory as the user's profile picture, unless the stored one was already made from it
func (m *Module) SyncProfilePicture(ctx context.Context, userID string, picture []byte) error {
	return m.service.syncProfilePicture(ctx, userID, picture)
}

// CreateUserInternal creates a user within an existing transaction
// It's exported for the signup and the LDAP sync, which create users in transactions of their own
func (m *Module) CreateUserInternal(ctx context.Context, dbConfig *appconfig.AppConfigModel, input dto.UserCreateDto, isLdapSync bool, tx *gorm.DB) (model.User, error) {
	return m.service.createUserInternal(ctx, input, isLdapSync, tx, dbConfig)
}

// UpdateUserInternal updates a user within an existing transaction
// It's exported for the LDAP sync, which reconciles users and groups in a single transaction of its own
func (m *Module) UpdateUserInternal(ctx context.Context, dbConfig *appconfig.AppConfigModel, userID string, input dto.UserCreateDto, updateOwnUser bool, isLdapSync bool, tx *gorm.DB) (model.User, error) {
	return m.service.updateUserInternal(ctx, dbConfig, userID, input, updateOwnUser, isLdapSync, auditlogs.LDAPSync, tx)
}

// DisableUserInternal disables a user within an existing transaction
// It's exported for the LDAP sync, which soft-deletes users that are no longer in the directory
func (m *Module) DisableUserInternal(ctx context.Context, tx *gorm.DB, userID string) error {
	return m.service.disableUserInternal(ctx, tx, userID, auditlogs.LDAPSync)
}

// DeleteUserInternal deletes a user within an existing transaction
// It's exported for the LDAP sync, which deletes users that are no longer in the directory
// Note that the caller is responsible for removing the user's profile picture from the storage layer, which must happen outside of the transaction
func (m *Module) DeleteUserInternal(ctx context.Context, dbConfig *appconfig.AppConfigModel, tx *gorm.DB, userID string, allowLdapDelete bool) error {
	return m.service.deleteUserInternal(ctx, dbConfig, tx, userID, allowLdapDelete, auditlogs.LDAPSync)
}
