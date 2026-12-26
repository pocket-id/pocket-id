package scimsync

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type fakeSyncer struct {
	calls          atomic.Int32
	err            error
	syncedProvider string
}

func (s *fakeSyncer) SyncAll(_ context.Context) error {
	s.calls.Add(1)
	return s.err
}

func (s *fakeSyncer) SyncServiceProvider(_ context.Context, serviceProviderID string) error {
	s.syncedProvider = serviceProviderID
	return s.err
}

func TestActorBootstrapArmsRecurringAlarm(t *testing.T) {
	host, act := newSyncActorForTest(t, &fakeSyncer{}, false)

	require.NoError(t, act.Bootstrap(t.Context(), nil))

	properties, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmRecurringSync)
	require.NoError(t, err)
	assert.Equal(t, recurringSyncInterval, properties.Interval)
	assert.WithinDuration(t, time.Now().Add(initialSyncDelay), properties.DueTime, time.Second)
}

func TestActorBootstrapIsIdempotent(t *testing.T) {
	host, act := newSyncActorForTest(t, &fakeSyncer{}, false)

	require.NoError(t, act.Bootstrap(t.Context(), nil))
	require.NoError(t, act.Bootstrap(t.Context(), nil))

	properties, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmRecurringSync)
	require.NoError(t, err)
	assert.Equal(t, recurringSyncInterval, properties.Interval)
}

func TestActorBootstrapRemovesAutomaticAlarmsWhenDisabled(t *testing.T) {
	host, act := newSyncActorForTest(t, &fakeSyncer{}, true)

	for _, name := range []string{alarmRecurringSync, alarmScheduledSync} {
		require.NoError(t, host.SetAlarm(t.Context(), ActorType, actor.SingletonActorID, name, actor.AlarmProperties{
			DueTime: time.Now().Add(time.Hour),
		}))
	}

	require.NoError(t, act.Bootstrap(t.Context(), nil))

	for _, name := range []string{alarmRecurringSync, alarmScheduledSync} {
		_, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, name)
		require.ErrorIs(t, err, actor.ErrAlarmNotFound)
	}
}

func TestScheduleSyncDebounces(t *testing.T) {
	host := testutils.NewActorHostForTest(t, nil)
	m := &Module{actors: host}

	m.ScheduleSync(t.Context())
	first, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmScheduledSync)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(scheduledSyncDelay), first.DueTime, time.Second)
	assert.Empty(t, first.Interval)

	m.ScheduleSync(t.Context())
	second, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmScheduledSync)
	require.NoError(t, err)
	assert.Equal(t, first.DueTime, second.DueTime, "another change must not hold off the pending sync")

	// A sync that is due already may have read the data before this change
	require.NoError(t, host.SetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmScheduledSync, actor.AlarmProperties{DueTime: time.Now().Add(-time.Second)}))
	m.ScheduleSync(t.Context())
	third, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmScheduledSync)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(scheduledSyncDelay), third.DueTime, time.Second)
}

func TestScheduleSyncDoesNothingWhenDisabled(t *testing.T) {
	host := testutils.NewActorHostForTest(t, nil)

	(&Module{actors: host, scheduleDisabled: true}).ScheduleSync(t.Context())

	_, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmScheduledSync)
	require.ErrorIs(t, err, actor.ErrAlarmNotFound)
}

// blockingSyncer holds the actor's turn in a sync until released
type blockingSyncer struct {
	started, release chan struct{}
}

func (s *blockingSyncer) SyncAll(context.Context) error { return nil }

func (s *blockingSyncer) SyncServiceProvider(context.Context, string) error {
	close(s.started)
	<-s.release
	return nil
}

// Changes to users and groups schedule a sync, so a sync that is running must not stall them
func TestScheduleSyncDoesNotWaitForARunningSync(t *testing.T) {
	syncer := &blockingSyncer{started: make(chan struct{}), release: make(chan struct{})}
	host := testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		require.NoError(t, h.RegisterSingletonActor(ActorType, newActor(syncer, true)))
	})
	t.Cleanup(func() { close(syncer.release) })

	go func() {
		_, _ = host.Service().Invoke(context.Background(), ActorType, actor.SingletonActorID, methodSyncProvider, "provider")
	}()
	<-syncer.started

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	(&Module{actors: host}).ScheduleSync(ctx)

	_, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmScheduledSync)
	require.NoError(t, err)
}

func TestActorAlarmsRunSync(t *testing.T) {
	syncer := &fakeSyncer{}
	_, act := newSyncActorForTest(t, syncer, false)

	require.NoError(t, act.Alarm(t.Context(), alarmRecurringSync, nil))
	require.NoError(t, act.Alarm(t.Context(), alarmScheduledSync, nil))
	assert.EqualValues(t, 2, syncer.calls.Load())
}

func TestActorAlarmSwallowsSyncFailures(t *testing.T) {
	syncer := &fakeSyncer{err: errors.New("provider unavailable")}
	_, act := newSyncActorForTest(t, syncer, false)

	require.NoError(t, act.Alarm(t.Context(), alarmRecurringSync, nil))
	assert.EqualValues(t, 1, syncer.calls.Load())
}

func TestActorRunsManualSyncInItsTurn(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newService(db, nil, nil, appconfig.StaticResolver{})
	require.NoError(t, db.Create(&model.Client{Base: model.Base{ID: "client-1"}, Name: "Client 1"}).Error)
	provider, err := service.CreateServiceProvider(t.Context(), &ScimServiceProviderCreateDTO{Endpoint: "https://scim.example.com/v1", ClientID: "client-1"})
	require.NoError(t, err)

	syncer := &fakeSyncer{}
	host := testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		require.NoError(t, h.RegisterSingletonActor(ActorType, newActor(syncer, true)))
	})
	h := &handler{service: service, actors: host.Service()}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)

	// The sync reaches the service provider even though automatic syncs are disabled
	c.Params = gin.Params{{Key: "id", Value: provider.ID}}
	require.NoError(t, h.syncServiceProvider(c))
	assert.Equal(t, provider.ID, syncer.syncedProvider)

	// A missing provider is reported as such, before the actor is involved
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	require.True(t, apperror.IsCode(h.syncServiceProvider(c), apperror.CodeNotFound))
}

func TestActorRejectsUnknownOperations(t *testing.T) {
	_, act := newSyncActorForTest(t, &fakeSyncer{}, false)

	_, err := act.Invoke(t.Context(), "unknown", nil)
	require.Error(t, err)

	err = act.Alarm(t.Context(), "unknown", nil)
	require.Error(t, err)
	assert.ErrorContains(t, err, "unsupported alarm")
}

func TestRegisteredSingletonBootstrapsAndFires(t *testing.T) {
	syncer := &fakeSyncer{}
	host := testutils.NewActorHostForTest(t,
		func(t *testing.T, host *local.Host) {
			err := host.RegisterSingletonActor(ActorType, newActor(syncer, false))
			require.NoError(t, err)
		},
		local.WithAlarmsPollInterval(5*time.Minute),
		local.WithAlarmsFetchAheadInterval(5*time.Minute),
	)

	// The host bootstraps singleton actors asynchronously after it becomes ready
	require.Eventually(t, func() bool {
		_, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmRecurringSync)
		return err == nil
	}, 10*time.Second, 20*time.Millisecond)

	// The first occurrence is delivered without waiting for the normal five-minute alarm poll
	require.Eventually(t, func() bool {
		return syncer.calls.Load() > 0
	}, initialSyncDelay+30*time.Second, 50*time.Millisecond)
}

func TestModuleRegistersSingletonAndSchedulesClusterWideSync(t *testing.T) {
	var module *Module
	host := testutils.NewActorHostForTest(t, func(t *testing.T, host *local.Host) {
		var err error
		module, err = New(Dependencies{
			DB:     testutils.NewDatabaseForTest(t),
			Actors: host,
		})
		require.NoError(t, err)
	})

	// The host bootstraps singleton actors asynchronously after it becomes ready
	require.Eventually(t, func() bool {
		_, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmRecurringSync)
		return err == nil
	}, 10*time.Second, 20*time.Millisecond)

	module.ScheduleSync(t.Context())

	properties, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmScheduledSync)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(scheduledSyncDelay), properties.DueTime, time.Second)
}

// newSyncActorForTest starts a test actor host and allocates the actor without registering it
func newSyncActorForTest(t *testing.T, syncer syncer, scheduleDisabled bool) (*local.Host, *syncActor) {
	t.Helper()

	host := testutils.NewActorHostForTest(t, nil)
	act, ok := newActor(syncer, scheduleDisabled)(actor.SingletonActorID, host.Service()).(*syncActor)
	require.True(t, ok)

	return host, act
}

// Restarting the replicas one by one must not synchronize the providers on every restart, but a failed sync must not postpone the next one
func TestActorBootstrapResumesTheScheduleAfterASync(t *testing.T) {
	alarmDueTime := func(t *testing.T, syncer *fakeSyncer) time.Time {
		t.Helper()
		host, act := newSyncActorForTest(t, syncer, false)

		require.NoError(t, act.Alarm(t.Context(), alarmScheduledSync, nil))
		require.NoError(t, act.Bootstrap(t.Context(), nil))

		properties, err := host.GetAlarm(t.Context(), ActorType, actor.SingletonActorID, alarmRecurringSync)
		require.NoError(t, err)
		return properties.DueTime
	}

	assert.WithinDuration(t, time.Now().Add(recurringSyncPeriod), alarmDueTime(t, &fakeSyncer{}), time.Second)
	assert.WithinDuration(t, time.Now().Add(initialSyncDelay), alarmDueTime(t, &fakeSyncer{err: errors.New("provider unavailable")}), time.Second)
}
