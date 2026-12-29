package session

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/francis/components/standalone"
	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type fakeIPLocator struct{}

func (fakeIPLocator) GetLocationByIP(context.Context, string) (string, string, error) {
	return "Switzerland", "Zurich", nil
}

type recordedEvent struct {
	event auditlogs.Event
	data  auditlogs.Data
}

type fakeAuditLogger struct {
	events []recordedEvent
}

func (f *fakeAuditLogger) Record(_ context.Context, event auditlogs.Event, _ auditlogs.Origin, _ string, data auditlogs.Data, _ *gorm.DB) {
	f.events = append(f.events, recordedEvent{event: event, data: data})
}

func (f *fakeAuditLogger) DeviceStringFromUserAgent(userAgent string) string {
	return "device of " + userAgent
}

// endRecorder reports each call as how the sessions ended, the user ID and the session IDs
type endRecorder chan []string

func (r endRecorder) SessionsEnded(ctx context.Context, userID string, sessionIDs []string) {
	// The notifier can't do anything with a canceled context
	if ctx.Err() != nil {
		return
	}
	r <- append([]string{"ended", userID}, sessionIDs...)
}

func (r endRecorder) SessionsExpired(_ context.Context, userID string, sessionIDs []string) error {
	r <- append([]string{"expired", userID}, sessionIDs...)
	return nil
}

func (r endRecorder) DeleteLoginCodes(ctx context.Context, userID string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r <- []string{"codes", userID}
	return nil
}

func (r endRecorder) SignedOutEverywhere(ctx context.Context, userID string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r <- []string{"everywhere", userID}
	return nil
}

func (r endRecorder) next(t *testing.T) []string {
	t.Helper()
	select {
	case ended := <-r:
		return ended
	case <-time.After(10 * time.Second):
		t.Fatal("no sessions ended")
		return nil
	}
}

// failingOnceRecorder fails its first expiry call, so the expiry alarm has to retry it
type failingOnceRecorder struct {
	endRecorder
	failed atomic.Bool
}

func (r *failingOnceRecorder) SessionsExpired(ctx context.Context, userID string, sessionIDs []string) error {
	_ = r.endRecorder.SessionsExpired(ctx, userID, sessionIDs)
	if r.failed.CompareAndSwap(false, true) {
		return errors.New("transient failure")
	}
	return nil
}

func newServiceForTest(t *testing.T) (*Service, endRecorder) {
	t.Helper()

	ended := make(endRecorder, 16)
	return newServiceWithNotifier(t, ended), ended
}

func newServiceWithNotifier(t *testing.T, notifier EndNotifier, hostOpts ...local.HostOption) *Service {
	t.Helper()

	var service *Service
	testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		module, err := New(Dependencies{Actors: h, IPLocator: fakeIPLocator{}, AuditLog: &fakeAuditLogger{}, EndNotifier: notifier})
		require.NoError(t, err)
		service = module.service
	}, hostOpts...)
	return service
}

func TestParseTokenRequiresAUserIDUUID(t *testing.T) {
	_, _, _, ok := parseToken(testutils.UserID("user-1") + ".session.secret")
	require.True(t, ok)
	_, _, _, ok = parseToken("user-1.session.secret")
	require.False(t, ok, "a user ID that isn't a UUID must not reach an actor")
}

func TestValidate(t *testing.T) {
	service, _ := newServiceForTest(t)

	token, err := service.Create(t.Context(), testutils.UserID("user-1"), "phr", "198.51.100.1", "test-agent", time.Hour, true, false)
	require.NoError(t, err)
	expiredToken, err := service.Create(t.Context(), testutils.UserID("user-1"), "phr", "198.51.100.1", "test-agent", -time.Minute, true, false)
	require.NoError(t, err)

	t.Run("starts a session for a client that hung up", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		token, err := service.Create(ctx, testutils.UserID("hung-up"), "phr", "", "browser", time.Hour, true, false)
		require.NoError(t, err)
		_, _, err = service.Validate(t.Context(), token)
		require.NoError(t, err)
	})

	t.Run("accepts a token of an active session", func(t *testing.T) {
		userID, session, err := service.Validate(t.Context(), token)
		require.NoError(t, err)
		require.Equal(t, testutils.UserID("user-1"), userID)
		require.Equal(t, "phr", session.AuthenticationMethod)
		require.Equal(t, "Zurich", session.City)
	})

	for name, invalid := range map[string]string{
		"rejects a token with a wrong secret":   token + "x",
		"rejects a token of another user":       testutils.UserID("user-2") + token[len(testutils.UserID("user-1")):],
		"rejects a token of an expired session": expiredToken,
		"rejects a malformed token":             "not-a-session-token",
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := service.Validate(t.Context(), invalid)
			require.True(t, apperror.IsCode(err, apperror.CodeNotSignedIn), err)
		})
	}
}

func TestSessionEndsAt(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name    string
		session Session
		want    time.Time
	}{
		{
			name:    "remembered session lasts until it expires",
			session: Session{LastActiveAt: now.Add(-24 * time.Hour), ExpiresAt: now.Add(time.Hour)},
			want:    now.Add(time.Hour),
		},
		{
			name:    "unused session ends after its idle timeout",
			session: Session{LastActiveAt: now.Add(-20 * time.Minute), ExpiresAt: now.Add(time.Hour), IdleTimeout: 30 * time.Minute},
			want:    now.Add(10 * time.Minute),
		},
		{
			name:    "active session still ends when it expires",
			session: Session{LastActiveAt: now, ExpiresAt: now.Add(10 * time.Minute), IdleTimeout: 30 * time.Minute},
			want:    now.Add(10 * time.Minute),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.session.endsAt())
		})
	}
}

func TestRevoke(t *testing.T) {
	service, ended := newServiceForTest(t)
	auditLog := service.auditLog.(*fakeAuditLogger)

	createSession := func(userID string) (string, Session) {
		token, err := service.Create(t.Context(), userID, "phr", "", "browser", time.Hour, true, false)
		require.NoError(t, err)
		_, session, err := service.Validate(t.Context(), token)
		require.NoError(t, err)
		return token, session
	}

	t.Run("signs out of one session", func(t *testing.T) {
		token, session := createSession(testutils.UserID("revoke-one"))
		otherToken, _ := createSession(testutils.UserID("revoke-one"))

		auditLog.events = nil
		require.NoError(t, service.Revoke(t.Context(), testutils.UserID("revoke-one"), session.ID, auditlogs.Origin{Principal: authz.Principal{UserID: "admin", SessionID: session.ID}}))
		require.Equal(t, []string{"ended", testutils.UserID("revoke-one"), session.ID}, ended.next(t))

		_, _, err := service.Validate(t.Context(), token)
		require.True(t, apperror.IsCode(err, apperror.CodeNotSignedIn))
		_, _, err = service.Validate(t.Context(), otherToken)
		require.NoError(t, err)
		require.Equal(t, []recordedEvent{{event: auditlogs.EventSessionRevoked, data: auditlogs.Data{"device": "device of browser"}}}, auditLog.events)
	})

	t.Run("audits revoking the current session as signing out", func(t *testing.T) {
		_, session := createSession(testutils.UserID("sign-out"))

		auditLog.events = nil
		require.NoError(t, service.Revoke(t.Context(), testutils.UserID("sign-out"), session.ID, auditlogs.Origin{Principal: authz.Principal{UserID: testutils.UserID("sign-out"), SessionID: session.ID}}))
		require.Equal(t, []recordedEvent{{event: auditlogs.EventSignedOut}}, auditLog.events)
		require.Equal(t, []string{"ended", testutils.UserID("sign-out"), session.ID}, ended.next(t))
	})

	t.Run("reports an unknown session", func(t *testing.T) {
		_, session := createSession(testutils.UserID("revoke-unknown"))

		err := service.Revoke(t.Context(), testutils.UserID("another-user"), session.ID, auditlogs.Origin{})
		require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
	})

	t.Run("signs out everywhere except the kept session", func(t *testing.T) {
		keptToken, kept := createSession(testutils.UserID("revoke-all"))
		otherToken, other := createSession(testutils.UserID("revoke-all"))

		auditLog.events = nil
		require.NoError(t, service.RevokeAll(t.Context(), testutils.UserID("revoke-all"), kept.ID, auditlogs.Origin{}))
		require.Equal(t, []recordedEvent{{event: auditlogs.EventSessionRevoked, data: auditlogs.Data{"sessionCount": "1", "exceptCurrent": "true"}}}, auditLog.events)
		require.Equal(t, []string{"ended", testutils.UserID("revoke-all"), other.ID}, ended.next(t))

		_, _, err := service.Validate(t.Context(), keptToken)
		require.NoError(t, err)
		_, _, err = service.Validate(t.Context(), otherToken)
		require.True(t, apperror.IsCode(err, apperror.CodeNotSignedIn))

		sessions, err := service.List(t.Context(), testutils.UserID("revoke-all"))
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		require.Equal(t, kept.ID, sessions[0].ID)
	})
}

func TestRemember(t *testing.T) {
	service, _ := newServiceForTest(t)

	t.Run("drops the idle timeout of the session", func(t *testing.T) {
		token, err := service.Create(t.Context(), testutils.UserID("remember"), "phr", "", "", time.Hour, false, false)
		require.NoError(t, err)
		_, session, err := service.Validate(t.Context(), token)
		require.NoError(t, err)
		require.Equal(t, idleTimeout, session.IdleTimeout)

		remembered, err := service.Remember(t.Context(), testutils.UserID("remember"), session.ID)
		require.NoError(t, err)
		require.Zero(t, remembered.IdleTimeout)

		_, session, err = service.Validate(t.Context(), token)
		require.NoError(t, err)
		require.Zero(t, session.IdleTimeout)
	})

	t.Run("reports an unknown session", func(t *testing.T) {
		_, err := service.Remember(t.Context(), testutils.UserID("remember"), "unknown")
		require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
	})
}

func TestSudo(t *testing.T) {
	service, _ := newServiceForTest(t)
	now := time.Now()

	// seed stores a session whose sudo mode started and was last used that long ago
	seed := func(t *testing.T, sessionID string, started, used time.Duration) {
		t.Helper()
		_, err := service.actorService.Invoke(t.Context(), ActorType, testutils.UserID("sudo"), MethodCreate, Session{
			ID:            sessionID,
			LastActiveAt:  now,
			ExpiresAt:     now.Add(time.Hour),
			SudoStartedAt: now.Add(-started),
			SudoUsedAt:    now.Add(-used),
		})
		require.NoError(t, err)
	}
	sudoUntil := func(t *testing.T, sessionID string) time.Time {
		t.Helper()
		sessions, err := service.List(t.Context(), testutils.UserID("sudo"))
		require.NoError(t, err)
		for _, session := range sessions {
			if session.ID == sessionID {
				return session.SudoUntil()
			}
		}
		require.Fail(t, "session not found")
		return time.Time{}
	}

	t.Run("only a passkey sign-in starts sudo mode", func(t *testing.T) {
		token, err := service.Create(t.Context(), testutils.UserID("sudo"), "phr", "", "", time.Hour, true, false)
		require.NoError(t, err)
		_, session, err := service.Validate(t.Context(), token)
		require.NoError(t, err)
		require.WithinDuration(t, now.Add(sudoIdleTimeout), session.SudoUntil(), time.Minute)

		token, err = service.Create(t.Context(), testutils.UserID("sudo"), "otp", "", "", time.Hour, true, false)
		require.NoError(t, err)
		_, session, err = service.Validate(t.Context(), token)
		require.NoError(t, err)
		require.False(t, session.SudoUntil().After(now))
	})

	t.Run("using sudo mode keeps it from ending for being unused", func(t *testing.T) {
		seed(t, "used", 5*time.Minute, 5*time.Minute)
		service.KeepSudo(t.Context(), testutils.UserID("sudo"), "used")
		require.WithinDuration(t, now.Add(sudoIdleTimeout), sudoUntil(t, "used"), time.Minute)
	})

	t.Run("sudo mode ends after its maximum duration however much it is used", func(t *testing.T) {
		seed(t, "long", sudoDuration-time.Minute, time.Minute)
		service.KeepSudo(t.Context(), testutils.UserID("sudo"), "long")
		require.WithinDuration(t, now.Add(time.Minute), sudoUntil(t, "long"), time.Second)
	})

	t.Run("only proving the passkey again restarts sudo mode that has ended", func(t *testing.T) {
		seed(t, "ended", 30*time.Minute, sudoIdleTimeout+time.Minute)
		service.KeepSudo(t.Context(), testutils.UserID("sudo"), "ended")
		require.False(t, sudoUntil(t, "ended").After(time.Now()))

		require.NoError(t, service.StartSudo(t.Context(), testutils.UserID("sudo"), "ended"))
		require.WithinDuration(t, now.Add(sudoIdleTimeout), sudoUntil(t, "ended"), time.Minute)
	})
}

func TestCreateEndsTheLeastActiveSessionOfAUserWithTooMany(t *testing.T) {
	service, ended := newServiceForTest(t)
	userID := testutils.UserID("many-sessions")

	tokens := make([]string, 101)
	for i := range tokens {
		token, err := service.Create(t.Context(), userID, "phr", "", "", time.Hour, true, false)
		require.NoError(t, err)
		tokens[i] = token

		// The first session is used again after the second one started
		if i == 1 {
			// The Windows clock can stand still for up to 16 ms, and the second session must be older than all later activity
			time.Sleep(20 * time.Millisecond)
			_, sessionID, _, _ := parseToken(tokens[0])
			_, err = service.actorService.Invoke(t.Context(), ActorType, userID, methodTouch, sessionRequest{SessionID: sessionID})
			require.NoError(t, err)
		}
	}

	_, _, err := service.Validate(t.Context(), tokens[1])
	require.True(t, apperror.IsCode(err, apperror.CodeNotSignedIn))
	_, sessionID, _, _ := parseToken(tokens[1])
	require.Equal(t, []string{"ended", userID, sessionID}, ended.next(t))

	for _, token := range []string{tokens[0], tokens[2], tokens[100]} {
		_, _, err = service.Validate(t.Context(), token)
		require.NoError(t, err)
	}
}

func TestSignOutEverywhere(t *testing.T) {
	service, ended := newServiceForTest(t)

	token, err := service.Create(t.Context(), testutils.UserID("everywhere"), "phr", "", "", time.Hour, true, false)
	require.NoError(t, err)
	_, sessionID, _, _ := parseToken(token)

	require.NoError(t, service.SignOutEverywhere(t.Context(), testutils.UserID("everywhere"), auditlogs.Origin{}))
	require.Equal(t, []string{"codes", testutils.UserID("everywhere")}, ended.next(t))
	require.Equal(t, []string{"ended", testutils.UserID("everywhere"), sessionID}, ended.next(t))
	require.Equal(t, []string{"everywhere", testutils.UserID("everywhere")}, ended.next(t))
}

func TestSignOutDeletedUser(t *testing.T) {
	service, ended := newServiceForTest(t)
	auditLog := service.auditLog.(*fakeAuditLogger)
	userID := testutils.UserID("deleted")
	token, err := service.Create(t.Context(), userID, "phr", "", "", time.Hour, true, false)
	require.NoError(t, err)
	_, sessionID, _, _ := parseToken(token)

	auditLog.events = nil
	require.NoError(t, service.SignOutDeletedUser(t.Context(), userID))
	require.Equal(t, []string{"codes", userID}, ended.next(t))
	require.Equal(t, []string{"ended", userID, sessionID}, ended.next(t))
	require.Equal(t, []string{"everywhere", userID}, ended.next(t))
	require.Empty(t, auditLog.events, "an entry can't reference a user who no longer exists")

	_, _, err = service.Validate(t.Context(), token)
	require.True(t, apperror.IsCode(err, apperror.CodeNotSignedIn))
}

func TestSigningOutSurvivesAClientThatHangsUp(t *testing.T) {
	service, ended := newServiceForTest(t)
	userID := testutils.UserID("hangs-up")
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	createSession := func() string {
		token, err := service.Create(t.Context(), userID, "phr", "", "", time.Hour, true, false)
		require.NoError(t, err)
		_, sessionID, _, _ := parseToken(token)
		return sessionID
	}

	sessionID := createSession()
	require.NoError(t, service.Revoke(canceled, userID, sessionID, auditlogs.Origin{}))
	require.Equal(t, []string{"ended", userID, sessionID}, ended.next(t))

	sessionID = createSession()
	require.NoError(t, service.RevokeAll(canceled, userID, "", auditlogs.Origin{}))
	require.Equal(t, []string{"ended", userID, sessionID}, ended.next(t))

	require.NoError(t, service.SignOutEverywhere(canceled, userID, auditlogs.Origin{}))
	require.Equal(t, []string{"codes", userID}, ended.next(t))
	require.Equal(t, []string{"everywhere", userID}, ended.next(t))
}

func TestSignOutEverywhereNotifiesWhenTheSessionsCannotBeEnded(t *testing.T) {
	ended := make(endRecorder, 16)
	host := testutils.NewActorHostForTest(t, func(*testing.T, *local.Host) {})
	service := newService(host.Service(), fakeIPLocator{}, &fakeAuditLogger{}, ended)

	require.Error(t, service.SignOutEverywhere(t.Context(), testutils.UserID("everywhere"), auditlogs.Origin{}))
	require.Equal(t, []string{"codes", testutils.UserID("everywhere")}, ended.next(t))
	require.Equal(t, []string{"everywhere", testutils.UserID("everywhere")}, ended.next(t))
}

func TestExpiry(t *testing.T) {
	t.Run("reports the expired session", func(t *testing.T) {
		service, ended := newServiceForTest(t)

		token, err := service.Create(t.Context(), testutils.UserID("expiring"), "phr", "", "", -time.Minute, true, false)
		require.NoError(t, err)
		_, sessionID, _, _ := parseToken(token)

		require.Equal(t, []string{"expired", testutils.UserID("expiring"), sessionID}, ended.next(t))
	})

	t.Run("retries a failed cleanup", func(t *testing.T) {
		recorder := &failingOnceRecorder{endRecorder: make(endRecorder, 16)}
		service := newServiceWithNotifier(t, recorder)

		token, err := service.Create(t.Context(), testutils.UserID("expiring"), "phr", "", "", -time.Minute, true, false)
		require.NoError(t, err)
		_, sessionID, _, _ := parseToken(token)

		require.Equal(t, []string{"expired", testutils.UserID("expiring"), sessionID}, recorder.next(t))
		require.Equal(t, []string{"expired", testutils.UserID("expiring"), sessionID}, recorder.next(t))
	})

	t.Run("reports sessions that expire on the SQLite provider", func(t *testing.T) {
		ended := make(endRecorder, 64)
		// The SQLite provider keeps due times in milliseconds, unlike the in-memory one the other tests use
		service := newServiceWithNotifier(t, ended, local.WithStandaloneSQLiteProvider(standalone.StandaloneSQLiteOptions{ConnectionString: "file:" + filepath.Join(t.TempDir(), "actors.db")}))

		const count = 40
		for i := range count {
			_, err := service.Create(t.Context(), testutils.UserID("expiring-"+strconv.Itoa(i)), "phr", "", "", 200*time.Millisecond+time.Duration(i)*time.Millisecond, true, false)
			require.NoError(t, err)
		}

		for range count {
			require.Equal(t, "expired", ended.next(t)[0])
		}
	})

	t.Run("waits for a session that is still in use", func(t *testing.T) {
		service, ended := newServiceForTest(t)

		token, err := service.Create(t.Context(), testutils.UserID("in-use"), "phr", "", "", time.Hour, false, false)
		require.NoError(t, err)
		_, sessionID, _, _ := parseToken(token)

		// The alarm fires early when the session was used or remembered after it was set
		require.NoError(t, service.actorService.SetAlarm(t.Context(), ActorType, testutils.UserID("in-use"), sessionID, actor.AlarmProperties{DueTime: time.Now()}))

		select {
		case event := <-ended:
			t.Fatalf("unexpected event for a session in use: %v", event)
		case <-time.After(2 * time.Second):
		}
		_, _, err = service.Validate(t.Context(), token)
		require.NoError(t, err)
	})

	t.Run("doesn't fire for a revoked session", func(t *testing.T) {
		service, ended := newServiceForTest(t)

		token, err := service.Create(t.Context(), testutils.UserID("revoked"), "phr", "", "", time.Second, true, false)
		require.NoError(t, err)
		_, sessionID, _, _ := parseToken(token)
		require.NoError(t, service.Revoke(t.Context(), testutils.UserID("revoked"), sessionID, auditlogs.Origin{}))
		require.Equal(t, []string{"ended", testutils.UserID("revoked"), sessionID}, ended.next(t))

		select {
		case event := <-ended:
			t.Fatalf("unexpected event after the session was revoked: %v", event)
		case <-time.After(2 * time.Second):
		}
	})
}
