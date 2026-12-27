package usergroups

import (
	"context"
	"net/http"

	"gorm.io/gorm"

	"github.com/go-fuego/fuego/option"
	"github.com/go-fuego/fuego/param"
	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/backchannellogout"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/openapi"
)

type AuditLogger interface {
	Record(ctx context.Context, event auditlogs.Event, origin auditlogs.Origin, userID string, data auditlogs.Data, tx *gorm.DB)
}

// ScimSyncScheduler schedules SCIM after a group change has committed
type ScimSyncScheduler interface {
	ScheduleSync(ctx context.Context)
}

// PocketIDClients tells whether a change to clients or their groups reaches a client that may use Pocket ID's own API
type PocketIDClients interface {
	RequireAdminAccessForClients(ctx context.Context, tx *gorm.DB, principal authz.Principal, clientIDs ...string) error
	RequireAdminAccessForNewMembers(ctx context.Context, tx *gorm.DB, principal authz.Principal, groupIDs, userIDs []string) error
}

type Dependencies struct {
	DB                *gorm.DB
	AppConfig         appconfig.AppConfigResolver
	ScimSync          ScimSyncScheduler
	BackchannelLogout *backchannellogout.Service
	AuditLog          AuditLogger
	PocketIDClients   PocketIDClients
}

type Module struct {
	service *Service
	handler *handler
}

func New(deps Dependencies) *Module {
	service := newService(deps.DB, deps.ScimSync, deps.BackchannelLogout, deps.AuditLog, deps.PocketIDClients)
	return &Module{
		service: service,
		handler: newHandler(deps.AppConfig, service),
	}
}

func (m *Module) RegisterRoutes(r *authz.Router) {
	group := r.Group("/admin/user-groups")
	includeUsers := option.QueryBool("includeUsers", "Set to false to leave out the users of the group, which makes the response much smaller for a large group", param.Default(true))
	group.GET("", authz.GroupsRead, httpserver.JSON(http.StatusOK, m.handler.list),
		option.Summary("List user groups"),
		option.Description("Get a paginated list of user groups with optional search and sorting"),
		option.Tags("User Groups"),
		option.Query("search", "Search term to filter user groups by name"),
		openapi.List[model.UserGroup]("userCount"),
	)
	group.GET("/:id", authz.GroupsRead, httpserver.JSON(http.StatusOK, m.handler.get),
		option.Summary("Get user group by ID"),
		option.Description("Retrieve detailed information about a specific user group including its users"),
		option.Tags("User Groups"),
		option.Path("id", "User Group ID"),
		includeUsers,
	)
	group.POST("", authz.GroupsWrite, httpserver.BodyJSON(http.StatusCreated, m.handler.create),
		option.Summary("Create user group"),
		option.Description("Create a new user group"),
		option.Tags("User Groups"),
	)
	updateDocs := option.Group(
		option.Summary("Update user group"),
		option.Description("Update an existing user group by ID, where PATCH changes only the fields in the body"),
		option.Tags("User Groups"),
		option.Path("id", "User Group ID"),
		includeUsers,
	)
	group.PUT("/:id", authz.GroupsWrite, httpserver.UpdateJSON(m.handler.update), updateDocs)
	group.PATCH("/:id", authz.GroupsWrite, httpserver.UpdateJSON(m.handler.update), updateDocs)
	group.DELETE("/:id", authz.GroupsWrite, httpserver.NoContent(m.handler.delete),
		option.Summary("Delete user group"),
		option.Description("Delete a specific user group by ID"),
		option.Tags("User Groups"),
		option.Path("id", "User Group ID"),
	)
	group.PUT("/:id/users", authz.GroupsWrite, httpserver.BodyJSON(http.StatusOK, m.handler.updateUsers),
		option.Summary("Update users in a group"),
		option.Description("Update the list of users belonging to a specific user group"),
		option.Tags("User Groups"),
		option.Path("id", "User Group ID"),
		includeUsers,
	)
	group.POST("/:id/users", authz.GroupsWrite, httpserver.BodyNoContent(m.handler.addUsers),
		option.Summary("Add users to a group"),
		option.Description("Add users to a specific user group and keep its other users"),
		option.Tags("User Groups"),
		option.Path("id", "User Group ID"),
	)
	group.DELETE("/:id/users/:userId", authz.GroupsWrite, httpserver.NoContent(m.handler.removeUser),
		option.Summary("Remove a user from a group"),
		option.Description("Remove a user from a specific user group and keep its other users"),
		option.Tags("User Groups"),
		option.Path("id", "User Group ID"),
		option.Path("userId", "User ID"),
	)
	// This changes who can use a client, just like the client's own allowed groups do
	group.PUT("/:id/allowed-clients", authz.AllOf(authz.GroupsWrite, authz.ClientsWrite), httpserver.BodyJSON(http.StatusOK, m.handler.updateAllowedClients),
		option.Summary("Update allowed clients"),
		option.Description("Update the clients allowed for a specific user group"),
		option.Tags("Clients"),
		option.Path("id", "User Group ID"),
		includeUsers,
	)
}

// FillMemberCounts sets the member count of groups that another resource lists, such as a client's allowed groups
func (m *Module) FillMemberCounts(ctx context.Context, groups []dto.UserGroupMinimalDto) error {
	return m.service.FillMemberCounts(ctx, groups)
}

// CreateInternal creates a user group within an existing transaction
// It's exported for the LDAP sync, which reconciles users and groups in a single transaction of its own
func (m *Module) CreateInternal(ctx context.Context, input dto.UserGroupCreateDto, tx *gorm.DB) (model.UserGroup, error) {
	return m.service.createInternal(ctx, input, auditlogs.LDAPSync, tx)
}

// UpdateInternal updates a user group within an existing transaction
// It's exported for the LDAP sync, which reconciles users and groups in a single transaction of its own
func (m *Module) UpdateInternal(ctx context.Context, cfg *appconfig.AppConfigModel, id string, input dto.UserGroupCreateDto, isLdapSync bool, tx *gorm.DB) (model.UserGroup, error) {
	return m.service.updateInternal(ctx, id, input, isLdapSync, auditlogs.LDAPSync, tx, cfg)
}

// UpdateUsersInternal replaces the members of a user group within an existing transaction
// It's exported for the LDAP sync, which reconciles users and groups in a single transaction of its own
func (m *Module) UpdateUsersInternal(ctx context.Context, group model.UserGroup, userIDs []string, tx *gorm.DB) error {
	_, _, err := m.service.changeUsersInternal(ctx, group, replaceMembers(userIDs), auditlogs.LDAPSync, tx)
	return err
}

// DeleteInternal deletes a user group within an existing transaction
// It's exported for the LDAP sync, which deletes groups that are no longer in the directory
func (m *Module) DeleteInternal(ctx context.Context, group model.UserGroup, tx *gorm.DB) error {
	return m.service.deleteInternal(ctx, group, auditlogs.LDAPSync, tx)
}
