package auditlogs

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/italypaleale/francis/actor"
	francishost "github.com/italypaleale/francis/host"
	"github.com/italypaleale/francis/host/local"
	"github.com/italypaleale/go-kit/auditlogs/siem"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestStreamStoreShipsEntriesAfterTheCursor(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
		store := &streamStore{db: db}

		// Entries written before the stream is turned on are never shipped
		s.Create(t.Context(), EventSignIn, "203.0.113.1", "curl/8", "", nil, nil)
		waitUntilSettled(t, db)
		seeded, err := store.bootstrapToHead(t.Context())
		require.NoError(t, err)
		assert.True(t, seeded)
		seeded, err = store.bootstrapToHead(t.Context())
		require.NoError(t, err)
		assert.False(t, seeded)

		origin := Origin{Principal: authz.Principal{Kind: authz.KindSession, UserID: "admin"}, IPAddress: "203.0.113.2", UserAgent: "curl/8"}
		first, _ := s.Record(t.Context(), EventClientCreated, origin, "", Data{"clientName": "Grafana"}, nil)
		second, _ := s.Record(t.Context(), EventClientDeleted, origin, "", nil, nil)
		third, _ := s.Record(t.Context(), EventGroupCreated, LDAPSync, "", nil, nil)
		waitUntilSettled(t, db)

		pos, err := store.GetPosition(t.Context())
		require.NoError(t, err)
		events, err := store.ListForShipping(t.Context(), pos, 2)
		require.NoError(t, err)
		require.Len(t, events, 2)
		assert.Equal(t, first.ID, events[0].ID)
		assert.Equal(t, second.ID, events[1].ID)
		pending, err := store.CountPending(t.Context(), pos)
		require.NoError(t, err)
		assert.Equal(t, int64(3), pending)

		// The entry carries who acted, how they authenticated and where from
		assert.Equal(t, string(EventClientCreated), events[0].EventType)
		assert.Equal(t, "session", events[0].AuthMethod)
		assert.Equal(t, "admin", events[0].ActorUserID)
		assert.Equal(t, "203.0.113.2", events[0].ClientIP)
		assert.Equal(t, "Switzerland", events[0].Attributes["country"])
		assert.JSONEq(t, `{"clientName":"Grafana","via":"session"}`, string(events[0].Metadata))

		// Advancing the cursor is a compare-and-swap, so a replica holding a stale cursor loses
		ok, err := store.SetPosition(t.Context(), pos, events[1].Position)
		require.NoError(t, err)
		assert.True(t, ok)
		ok, err = store.SetPosition(t.Context(), pos, events[0].Position)
		require.NoError(t, err)
		assert.False(t, ok)

		pos, err = store.GetPosition(t.Context())
		require.NoError(t, err)
		events, err = store.ListForShipping(t.Context(), pos, 10)
		require.NoError(t, err)
		require.Len(t, events, 1)
		assert.Equal(t, third.ID, events[0].ID)
		assert.Equal(t, "ldap", events[0].AuthMethod)
		assert.Empty(t, events[0].ActorUserID)
	})
}

func TestStreamStoreWaitsForOpenTransactionsOnPostgres(t *testing.T) {
	db := testutils.NewPostgresDatabaseForTest(t)
	previousProvider := common.EnvConfig.DbProvider
	common.EnvConfig.DbProvider = common.DbProviderPostgres
	t.Cleanup(func() { common.EnvConfig.DbProvider = previousProvider })

	s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	store := &streamStore{db: db}
	_, err := store.bootstrapToHead(t.Context())
	require.NoError(t, err)

	// An entry of a transaction that is still open is held back, together with every entry of a later transaction, so none can land behind the cursor
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	early, _ := s.Create(t.Context(), EventSignIn, "", "", "", nil, tx)
	late, _ := s.Create(t.Context(), EventSignIn, "", "", "", nil, nil)

	pos, err := store.GetPosition(t.Context())
	require.NoError(t, err)
	events, err := store.ListForShipping(t.Context(), pos, 10)
	require.NoError(t, err)
	assert.Empty(t, events)

	require.NoError(t, tx.Commit().Error)
	waitUntilSettled(t, db)
	events, err = store.ListForShipping(t.Context(), pos, 10)
	require.NoError(t, err)
	require.Len(t, events, 2)
	assert.Equal(t, early.ID, events[0].ID)
	assert.Equal(t, late.ID, events[1].ID)
}

func TestStreamStoreBootstrapOnPostgres(t *testing.T) {
	db := testutils.NewPostgresDatabaseForTest(t)
	previousProvider := common.EnvConfig.DbProvider
	common.EnvConfig.DbProvider = common.DbProviderPostgres
	t.Cleanup(func() { common.EnvConfig.DbProvider = previousProvider })

	s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	store := &streamStore{db: db}

	// A transaction that already has its ID when the stream starts can still write an entry, which must not land behind the cursor
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	require.NoError(t, tx.Exec("SELECT pg_current_xact_id()").Error)
	_, err := store.bootstrapToHead(t.Context())
	require.NoError(t, err)
	entry, _ := s.Create(t.Context(), EventSignIn, "", "", "", nil, tx)
	require.NoError(t, tx.Commit().Error)
	waitUntilSettled(t, db)

	pos, err := store.GetPosition(t.Context())
	require.NoError(t, err)
	events, err := store.ListForShipping(t.Context(), pos, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, entry.ID, events[0].ID)

	// A cursor copied from another server, whose transaction IDs are far ahead, starts again at the newest entry
	foreign := siem.Position{V: siem.PositionVersion, Seq: pos.Seq + 1_000_000_000, EventCreatedAt: pos.EventCreatedAt}
	ok, err := store.SetPosition(t.Context(), pos, foreign)
	require.NoError(t, err)
	require.True(t, ok)
	seeded, err := store.bootstrapToHead(t.Context())
	require.NoError(t, err)
	assert.True(t, seeded)

	late, _ := s.Create(t.Context(), EventSignIn, "", "", "", nil, nil)
	waitUntilSettled(t, db)
	pos, err = store.GetPosition(t.Context())
	require.NoError(t, err)
	events, err = store.ListForShipping(t.Context(), pos, 10)
	require.NoError(t, err)
	require.NotEmpty(t, events)
	assert.Equal(t, late.ID, events[len(events)-1].ID)
}

// waitUntilSettled waits until the snapshot's xmin has passed every entry, so ListForShipping returns all of them
// The xmin covers the whole Postgres server, so an open transaction of a test in another package can hold it back for a moment
func waitUntilSettled(t *testing.T, db *gorm.DB) {
	if db.Name() == "sqlite" {
		return
	}
	require.Eventually(t, func() bool {
		var unsettled int64
		err := db.Raw("SELECT COUNT(*) FROM audit_logs WHERE stream_seq >= pg_snapshot_xmin(pg_current_snapshot())::text::bigint").Scan(&unsettled).Error
		return err == nil && unsettled == 0
	}, 10*time.Second, 20*time.Millisecond)
}

func TestStreamSeqNeverRepeatsOnSQLite(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	store := &streamStore{db: db}

	// The cleanup can empty the table after the stream shipped everything, and the next entry must still sort after the cursor
	s.Create(t.Context(), EventSignIn, "", "", "", nil, nil)
	pos, err := store.GetPosition(t.Context())
	require.ErrorIs(t, err, siem.ErrPositionNotFound)
	events, err := store.ListForShipping(t.Context(), pos, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.NoError(t, db.Exec("DELETE FROM audit_logs").Error)

	s.Create(t.Context(), EventSignIn, "", "", "", nil, nil)
	events, err = store.ListForShipping(t.Context(), events[0].Position, 10)
	require.NoError(t, err)
	assert.Len(t, events, 1)
}

func TestStreamPruneCutoff(t *testing.T) {
	cutoff := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		shipped time.Time
		want    time.Time
	}{
		{"shipped past the cutoff", cutoff.Add(2 * time.Hour), cutoff},
		{"behind the cutoff", cutoff.Add(-48 * time.Hour), cutoff.Add(-48*time.Hour - streamOrderMargin)},
		{"behind the grace period", cutoff.Add(-streamRetentionGrace), cutoff.Add(-streamRetentionGrace)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, streamPruneCutoff(cutoff, tt.shipped))
		})
	}
}

func TestStreamActorKeepsTheAlarmForReplicasWithTheStreamOn(t *testing.T) {
	// The actor is active on a replica with the stream off, while the bootstrap comes from one with it on, like during a rolling restart that turns the stream on
	host := testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		require.NoError(t, h.RegisterSingletonActor(StreamActorType, newStreamActor(nil), francishost.WithBootstrapData(streamBootstrap{Enabled: true})))
	})
	a := newStreamActor(nil)(actor.SingletonActorID, host.Service()).(*streamActor)

	// The bootstrap sets the keepalive alarm, and the alarm on this replica leaves it in place for a replica with the stream on
	require.Eventually(t, func() bool {
		return a.Alarm(t.Context(), alarmStreamKeepalive, nil) == nil && a.client.DeleteAlarm(t.Context(), alarmStreamKeepalive) == nil
	}, 5*time.Second, 50*time.Millisecond)
}

func TestStreamShipsEntriesToTheCollector(t *testing.T) {
	var (
		lock     sync.Mutex
		received []siem.Event
	)
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
		scanner := bufio.NewScanner(r.Body)
		lock.Lock()
		defer lock.Unlock()
		for scanner.Scan() {
			var event siem.Event
			assert.NoError(t, json.Unmarshal(scanner.Bytes(), &event))
			received = append(received, event)
		}
	}))
	t.Cleanup(collector.Close)

	db := testutils.NewDatabaseForTest(t)
	auditStream, err := newStream(&streamStore{db: db}, &common.EnvConfigSchema{AuditLogStreamURL: collector.URL, AuditLogStreamKey: "Bearer secret"}, "instance")
	require.NoError(t, err)
	s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	s.stream = auditStream

	auditStream.start(t.Context())
	t.Cleanup(auditStream.stop)
	require.Eventually(t, func() bool {
		_, err := auditStream.store.GetPosition(t.Context())
		return err == nil
	}, 5*time.Second, 10*time.Millisecond)

	entry, _ := s.Create(t.Context(), EventPasskeyAdded, "", "", "", nil, nil)
	require.Eventually(t, func() bool {
		lock.Lock()
		defer lock.Unlock()
		return len(received) == 1
	}, 5*time.Second, 50*time.Millisecond)
	assert.Equal(t, entry.ID, received[0].ID)
	assert.Equal(t, "pocket-id", received[0].Source)
	assert.Equal(t, "instance", received[0].InstanceID)
}
