package ldapsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/italypaleale/francis/actor"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/common"
)

// The LdapSync singleton actor decides when the recurring LDAP synchronization runs.

// SyncActorType is the actor type for the LDAP sync actor
const SyncActorType = "LdapSync"

const (
	// alarmSync is the name of the repeating alarm that runs the synchronization
	alarmSync = "sync"

	// methodSync runs a synchronization right away and returns its error
	methodSync = "sync"

	// syncInterval is how often the synchronization runs, as the ISO8601 duration the alarm repetition expects
	// There's no jitter: the alarm is cluster-wide, so there are no replicas to spread apart
	syncInterval = "PT1H"
	// syncPeriod is syncInterval as a duration
	syncPeriod = time.Hour

	// Delay the initial sync by 5s
	initialSyncDelay = 5 * time.Second

	// alarmTimeout bounds the alarm operations performed by the actor
	alarmTimeout = 10 * time.Second
)

// syncActor is the cluster-wide singleton that triggers the recurring LDAP synchronization
type syncActor struct {
	log       *slog.Logger
	service   *Service
	appConfig appconfig.AppConfigResolver
	// scheduleDisabled removes the alarm instead of arming it, for environments that drive syncs explicitly
	scheduleDisabled bool
	client           actor.Client[syncState]
}

// syncState is what the actor remembers across restarts
type syncState struct {
	// LastRun is when the last synchronization the alarm ran started, counting only one that succeeded
	LastRun time.Time
}

// NewSyncActor returns the factory that allocates the LDAP sync actor
func NewSyncActor(service *Service, appConfig appconfig.AppConfigResolver, scheduleDisabled bool) actor.Factory {
	return func(actorID string, actorService *actor.Service) actor.Actor {
		return &syncActor{
			log: slog.With(
				slog.String("scope", "actor"),
				slog.String("actorType", SyncActorType),
			),
			service:          service,
			appConfig:        appConfig,
			scheduleDisabled: scheduleDisabled,
			client:           actor.NewActorClient[syncState](SyncActorType, actorID, actorService),
		}
	}
}

// Bootstrap implements actor.ActorBootstrapper
// The host drives it on every startup, routed to the single owning host, so it must stay idempotent
func (a *syncActor) Bootstrap(parentCtx context.Context, _ actor.Envelope) error {
	ctx, cancel := context.WithTimeout(parentCtx, alarmTimeout)
	defer cancel()

	// The schedule may have been enabled in a previous run, so make sure a leftover alarm doesn't keep firing
	if a.scheduleDisabled {
		err := a.client.DeleteAlarm(ctx, alarmSync)
		if err != nil && !errors.Is(err, actor.ErrAlarmNotFound) {
			return fmt.Errorf("error deleting the LDAP sync alarm: %w", err)
		}

		return nil
	}

	// Resume the schedule where it left off, so restarting the replicas one by one doesn't synchronize on every restart
	// A cluster that didn't synchronize within the interval does so right away (with a small delay), matching what the pre-actor scheduled job did
	state, err := a.client.GetState(ctx)
	if err != nil {
		return fmt.Errorf("error retrieving actor state: %w", err)
	}
	dueTime := state.LastRun.Add(syncPeriod)
	if earliest := time.Now().Add(initialSyncDelay); dueTime.Before(earliest) {
		dueTime = earliest
	}

	// Setting the alarm replaces whatever is registered, which both restores an alarm that was lost and picks up a change to the interval
	err = a.client.SetAlarm(ctx, alarmSync, actor.AlarmProperties{
		DueTime:  dueTime,
		Interval: syncInterval,
	})
	if err != nil {
		return fmt.Errorf("error setting the LDAP sync alarm: %w", err)
	}

	a.log.DebugContext(parentCtx, "Registered the recurring LDAP sync alarm", slog.String("interval", syncInterval))

	return nil
}

// Invoke implements actor.ActorInvoke
func (a *syncActor) Invoke(ctx context.Context, method string, _ actor.Envelope) (any, error) {
	if method != methodSync {
		return nil, common.ErrUnsupportedActorMethod{Method: method}
	}

	dbConfig, err := a.appConfig.GetConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("error loading app configuration: %w", err)
	}
	return nil, a.service.SyncAll(ctx, dbConfig)
}

// Alarm implements actor.ActorAlarm
func (a *syncActor) Alarm(ctx context.Context, name string, _ actor.Envelope) error {
	if name != alarmSync {
		return fmt.Errorf("unsupported alarm '%s' for the %s actor", name, SyncActorType)
	}

	// Remember only a synchronization that succeeded, so one that was skipped, failed or interrupted runs again when the cluster starts
	start := time.Now()
	if a.sync(ctx) {
		err := a.client.SetState(ctx, syncState{LastRun: start}, nil)
		if err != nil {
			a.log.WarnContext(ctx, "Failed to save when the LDAP sync last ran", slog.Any("error", err))
		}
	}

	// A failed sync never surfaces as an error: the framework would retry the occurrence and then delete the alarm once the attempts run out, which would stop the synchronization altogether
	// The next occurrence comes around on its own, exactly like the pre-actor scheduled job
	return nil
}

// sync runs one synchronization, unless LDAP is disabled, and reports whether it ran and succeeded
// It logs failures rather than returning them, since the alarm has nowhere useful to send the error
func (a *syncActor) sync(ctx context.Context) bool {
	dbConfig, err := a.appConfig.GetConfig(ctx)
	if err != nil {
		a.log.ErrorContext(ctx, "Failed to load the app configuration, skipping the LDAP sync", slog.Any("error", err))
		return false
	}

	if !dbConfig.LdapEnabled.IsTrue() {
		a.log.DebugContext(ctx, "LDAP is disabled, skipping the sync")
		return false
	}

	a.log.InfoContext(ctx, "Starting the LDAP sync")
	start := time.Now()

	err = a.service.SyncAll(ctx, dbConfig)
	if err != nil {
		a.log.ErrorContext(ctx, "LDAP sync failed, will try again on the next run", slog.Duration("duration", time.Since(start)), slog.Any("error", err))
		return false
	}

	a.log.InfoContext(ctx, "LDAP sync completed", slog.Duration("duration", time.Since(start)))
	return true
}
