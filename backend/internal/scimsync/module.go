package scimsync

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-fuego/fuego/option"
	"github.com/italypaleale/francis/actor"
	francishost "github.com/italypaleale/francis/host"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/openapi"
)

type Dependencies struct {
	DB                       *gorm.DB
	Actors                   francishost.Host
	HTTPClient               *http.Client
	AppConfig                appconfig.AppConfigResolver
	SkipCertVerifyHTTPClient *http.Client

	// ScheduleDisabled keeps automatic synchronizations from being armed
	// It's set in the test environment, where SCIM syncs are driven explicitly by the end-to-end tests
	ScheduleDisabled bool
}

type Module struct {
	handler          *handler
	actors           actor.Host
	scheduleDisabled bool
}

func New(deps Dependencies) (*Module, error) {
	service := newService(deps.DB, deps.HTTPClient, deps.SkipCertVerifyHTTPClient, deps.AppConfig)

	// Register the singleton so recurring and debounced synchronizations run once for the entire cluster
	err := deps.Actors.RegisterSingletonActor(ActorType, NewActor(service, deps.ScheduleDisabled))
	if err != nil {
		return nil, fmt.Errorf("error registering the %s actor: %w", ActorType, err)
	}

	return &Module{
		handler:          &handler{service: service, actors: deps.Actors.Service()},
		actors:           deps.Actors,
		scheduleDisabled: deps.ScheduleDisabled,
	}, nil
}

// RegisterRoutes mounts the SCIM service provider endpoints, which belong to a client
func (m *Module) RegisterRoutes(r *authz.Router) {
	admin := r.Group("/admin")
	admin.GET("/clients/:id/scim-service-provider", authz.ClientsRead, httpserver.JSON(http.StatusOK, m.handler.getServiceProviderByClient),
		option.Summary("Get SCIM service provider"),
		option.Description("Get the SCIM service provider configuration for a client"),
		option.Tags("Clients"),
		option.Path("id", "Client ID"),
	)
	// A sync sends every user and group to the endpoint, so whoever chooses it or starts a sync must also be able to read them
	sendsDirectory := authz.AllOf(authz.ClientsWrite, authz.UsersRead, authz.GroupsRead)
	admin.POST("/scim/service-provider", sendsDirectory, httpserver.BodyJSON(http.StatusCreated, m.handler.createServiceProvider),
		option.Summary("Create SCIM service provider"),
		option.Description("Create a new SCIM service provider"),
		option.Tags("SCIM"),
	)
	admin.POST("/scim/service-provider/:id/sync", sendsDirectory, httpserver.Handle(m.handler.syncServiceProvider),
		option.Summary("Sync SCIM service provider"),
		option.Description("Trigger synchronization for a SCIM service provider"),
		option.Tags("SCIM"),
		option.Path("id", "Service Provider ID"),
		openapi.Status(http.StatusOK, ""),
	)
	updateServiceProviderDocs := option.Group(
		option.Summary("Update SCIM service provider"),
		option.Description("Update an existing SCIM service provider, where PATCH changes only the fields in the body, an omitted token keeps the stored one, an empty token removes it and a changed endpoint requires the token"),
		option.Tags("SCIM"),
		option.Path("id", "Service Provider ID"),
	)
	admin.PUT("/scim/service-provider/:id", sendsDirectory, httpserver.UpdateJSON(m.handler.updateServiceProvider), updateServiceProviderDocs)
	admin.PATCH("/scim/service-provider/:id", sendsDirectory, httpserver.UpdateJSON(m.handler.updateServiceProvider), updateServiceProviderDocs)
	admin.DELETE("/scim/service-provider/:id", authz.ClientsWrite, httpserver.NoContent(m.handler.deleteServiceProvider),
		option.Summary("Delete SCIM service provider"),
		option.Description("Delete a SCIM service provider by ID"),
		option.Tags("SCIM"),
		option.Path("id", "Service Provider ID"),
	)
}

// ScheduleSync schedules a debounced cluster-wide synchronization after SCIM-relevant data changes
func (m *Module) ScheduleSync(ctx context.Context) {
	if m.scheduleDisabled {
		return
	}

	// A pending sync covers this change too, and moving it back would let a user who keeps changing their account hold it off
	pending, err := m.actors.GetAlarm(ctx, ActorType, actor.SingletonActorID, alarmScheduledSync)
	if err == nil && pending.DueTime.After(time.Now()) {
		return
	}

	// The alarm is set without the actor, because a running sync holds its turn and would stall every caller until it ends
	err = m.actors.SetAlarm(ctx, ActorType, actor.SingletonActorID, alarmScheduledSync, actor.AlarmProperties{
		DueTime: time.Now().Add(scheduledSyncDelay),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to schedule SCIM sync", slog.Any("error", err))
	}
}
