package claimmappingpolicy

import (
	"context"
	"net/http"

	"gorm.io/gorm"

	"github.com/go-fuego/fuego/option"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/openapi"
)

// PocketIDClients tells whether a change to clients reaches one that may use Pocket ID's own API
type PocketIDClients interface {
	RequireAdminAccessForClients(ctx context.Context, tx *gorm.DB, principal authz.Principal, clientIDs ...string) error
}

type Dependencies struct {
	DB              *gorm.DB
	PocketIDClients PocketIDClients
}

type Module struct {
	handler *handler
}

func New(deps Dependencies) *Module {
	return &Module{
		handler: newHandler(newService(deps.DB, deps.PocketIDClients)),
	}
}

// RegisterRoutes mounts the admin CRUD endpoints and the client assignment endpoints
func (m *Module) RegisterRoutes(r *authz.Router) {
	policies := r.Group("/admin/claim-mapping-policies")
	policies.GET("", authz.ClaimMappingPoliciesRead, httpserver.JSON(http.StatusOK, m.handler.list),
		option.Summary("List claim mapping policies"),
		option.Description("Get a paginated list of claim mapping policies with optional search and sorting"),
		option.Tags("Claim Mapping Policies"),
		option.Query("search", "Search term to filter claim mapping policies by name"),
		openapi.List[ClaimMappingPolicy](),
	)
	policies.POST("", authz.ClaimMappingPoliciesWrite, httpserver.BodyJSON(http.StatusCreated, m.handler.create),
		option.Summary("Create claim mapping policy"),
		option.Description("Create a new claim mapping policy"),
		option.Tags("Claim Mapping Policies"),
	)
	policies.GET("/:id", authz.ClaimMappingPoliciesRead, httpserver.JSON(http.StatusOK, m.handler.get),
		option.Summary("Get a claim mapping policy"),
		option.Description("Retrieve an existing claim mapping policy"),
		option.Tags("Claim Mapping Policies"),
		option.Path("id", "Claim mapping policy ID"),
	)
	updateDocs := option.Group(
		option.Summary("Update a claim mapping policy"),
		option.Description("Update an existing claim mapping policy, where PATCH changes only the fields in the body"),
		option.Tags("Claim Mapping Policies"),
		option.Path("id", "Claim mapping policy ID"),
	)
	policies.PUT("/:id", authz.ClaimMappingPoliciesWrite, httpserver.UpdateJSON(m.handler.update), updateDocs)
	policies.PATCH("/:id", authz.ClaimMappingPoliciesWrite, httpserver.UpdateJSON(m.handler.update), updateDocs)
	policies.DELETE("/:id", authz.ClaimMappingPoliciesWrite, httpserver.NoContent(m.handler.delete),
		option.Summary("Delete a claim mapping policy"),
		option.Description("Delete a claim mapping policy by ID"),
		option.Tags("Claim Mapping Policies"),
		option.Path("id", "Claim mapping policy ID"),
	)

	// Clients are attached from the policy side, a client without a policy falls back to the default one
	policies.GET("/:id/clients", authz.ClaimMappingPoliciesRead, httpserver.JSON(http.StatusOK, m.handler.listClients),
		option.Summary("List clients using a claim mapping policy"),
		option.Description("Get a paginated list of the clients assigned to a claim mapping policy"),
		option.Tags("Claim Mapping Policies"),
		option.Path("id", "Claim mapping policy ID"),
		option.Query("search", "Search term to filter clients by name"),
		openapi.List[model.Client](),
	)
	policies.GET("/:id/assignable-clients", authz.ClaimMappingPoliciesRead, httpserver.JSON(http.StatusOK, m.handler.listAssignableClients),
		option.Summary("List clients that can still be assigned to a claim mapping policy"),
		option.Description("Get a paginated list of the clients that are not on this claim mapping policy yet"),
		option.Tags("Claim Mapping Policies"),
		option.Path("id", "Claim mapping policy ID"),
		option.Query("search", "Search term to filter clients by name"),
		openapi.List[model.Client](),
	)
	policies.POST("/:id/clients/:clientId", authz.ClaimMappingPoliciesWrite, httpserver.NoContent(m.handler.assignClient),
		option.Summary("Assign a client to a claim mapping policy"),
		option.Description("Point a client at this claim mapping policy, replacing the policy it was on"),
		option.Tags("Claim Mapping Policies"),
		option.Path("id", "Claim mapping policy ID"),
		option.Path("clientId", "Client ID"),
	)
	policies.DELETE("/:id/clients/:clientId", authz.ClaimMappingPoliciesWrite, httpserver.NoContent(m.handler.removeClient),
		option.Summary("Detach a client from a claim mapping policy"),
		option.Description("Remove a client from this claim mapping policy, so it falls back to the default one"),
		option.Tags("Claim Mapping Policies"),
		option.Path("id", "Claim mapping policy ID"),
		option.Path("clientId", "Client ID"),
	)

	scopes := r.Group("/admin/custom-scopes")
	scopes.GET("", authz.ClaimMappingPoliciesRead, httpserver.JSON(http.StatusOK, m.handler.listCustomScopes),
		option.Summary("List custom scopes"),
		option.Description("Get a paginated list of the custom scopes with optional search and sorting"),
		option.Tags("Custom Scopes"),
		option.Query("search", "Search term to filter scopes by key or name"),
		openapi.List[CustomScope](),
	)
	scopes.GET("/keys", authz.ClaimMappingPoliciesRead, httpserver.JSON(http.StatusOK, m.handler.listCustomScopeKeys),
		option.Summary("List the keys of all custom scopes"),
		option.Description("Get the keys of every custom scope, sorted, for pickers that offer all of them at once"),
		option.Tags("Custom Scopes"),
	)
	scopes.POST("", authz.ClaimMappingPoliciesWrite, httpserver.BodyJSON(http.StatusCreated, m.handler.createCustomScope),
		option.Summary("Create a custom scope"),
		option.Description("Create a custom scope, which claim mappings can then be released with"),
		option.Tags("Custom Scopes"),
	)
	updateCustomScopeDocs := option.Group(
		option.Summary("Update a custom scope"),
		option.Description("Update the name and description of a custom scope, whose key can't change, where PATCH changes only the fields in the body"),
		option.Tags("Custom Scopes"),
		option.Path("id", "Custom scope ID"),
	)
	scopes.PUT("/:id", authz.ClaimMappingPoliciesWrite, httpserver.UpdateJSON(m.handler.updateCustomScope), updateCustomScopeDocs)
	scopes.PATCH("/:id", authz.ClaimMappingPoliciesWrite, httpserver.UpdateJSON(m.handler.updateCustomScope), updateCustomScopeDocs)
	scopes.DELETE("/:id", authz.ClaimMappingPoliciesWrite, httpserver.NoContent(m.handler.deleteCustomScope),
		option.Summary("Delete a custom scope"),
		option.Description("Delete a custom scope that no claim mapping is released with"),
		option.Tags("Custom Scopes"),
		option.Path("id", "Custom scope ID"),
	)
}
