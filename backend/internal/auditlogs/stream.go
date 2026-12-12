package auditlogs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/go-kit/auditlogs/siem"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/version"
)

// StreamActorType is the singleton actor that runs the audit log stream on the replica where it is active, so only one replica ships events at a time
const StreamActorType = "AuditLogStream"

const (
	// alarmStreamKeepalive keeps the actor active while the stream is on, so after the replica running it goes away the next tick starts the stream on another one
	alarmStreamKeepalive = "keepalive"
	// streamKeepaliveInterval is how often the keepalive alarm fires, as an ISO8601 duration
	streamKeepaliveInterval = "PT1M"
	// streamAlarmTimeout bounds the alarm operations of the actor
	streamAlarmTimeout = 10 * time.Second
)

// stream runs the shipper in the background of the replica where the stream actor is active
type stream struct {
	shipper *siem.Shipper
	store   *streamStore

	lock    sync.Mutex
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
}

func newStream(store *streamStore, config *common.EnvConfigSchema, instanceID string) (*stream, error) {
	shipper, err := siem.NewShipper(siem.ShipperOptions{
		Store:               store,
		URL:                 config.AuditLogStreamURL,
		Source:              "pocket-id",
		InstanceID:          instanceID,
		Format:              siem.Format(config.AuditLogStreamFormat),
		Key:                 config.AuditLogStreamKey,
		AuthorizationHeader: config.AuditLogStreamAuthHeader,
		HeaderPrefix:        "X-Pocket-Id",
		UserAgent:           "pocket-id/" + version.Current,
		// The collector is usually an internal host, and only the operator sets its URL, while redirects are never followed
		AllowPrivateIPs: true,
		Logger:          slog.With(slog.String("component", "auditlogstream")),
	})
	if err != nil {
		return nil, fmt.Errorf("invalid AUDIT_LOG_STREAM_* configuration: %w", err)
	}

	return &stream{shipper: shipper, store: store}, nil
}

// start runs the stream in the background unless it is running already
// The stream outlives the call that starts it, so it only keeps the values of parentCtx and runs until stop
func (s *stream) start(parentCtx context.Context) {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.running {
		return
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(parentCtx))
	done := make(chan struct{})
	s.running, s.cancel, s.done = true, cancel, done

	go func() {
		defer close(done)
		if s.bootstrapCursor(ctx) != nil {
			return
		}
		// Run returns only once ctx is canceled, after which the shipper can run again
		_ = s.shipper.Run(ctx)
	}()
}

// stop stops the stream and waits for it to return
func (s *stream) stop() {
	s.lock.Lock()
	defer s.lock.Unlock()
	if !s.running {
		return
	}

	s.cancel()
	<-s.done
	s.running, s.cancel, s.done = false, nil, nil
}

// nudge wakes the stream when it runs on this replica, and otherwise the other replica ships the entry within the flush interval
func (s *stream) nudge() {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.running {
		s.shipper.Nudge()
	}
}

// bootstrapCursor retries seeding the cursor until it succeeds or ctx is canceled
func (s *stream) bootstrapCursor(ctx context.Context) error {
	delay := time.Second
	for {
		seeded, err := s.store.bootstrapToHead(ctx)
		if err == nil {
			if seeded {
				slog.InfoContext(ctx, "Started the audit log stream at the newest entry, so earlier entries are not shipped")
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}

		slog.WarnContext(ctx, "Failed to set up the audit log stream cursor, retrying", slog.Any("error", err), slog.Duration("retryIn", delay))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, time.Minute)
	}
}

// streamActor starts the stream where it is active and stops it when it is deactivated
type streamActor struct {
	// stream is nil when the stream is off on the replica the actor is active on
	stream *stream
	client actor.Client[struct{}]
}

// streamBootstrap is what each replica sends with its bootstrap of the stream actor, which runs on the replica the actor is active on, whose setting can differ during a rolling restart
type streamBootstrap struct {
	Enabled bool
}

func newStreamActor(s *stream) actor.Factory {
	return func(actorID string, service *actor.Service) actor.Actor {
		return &streamActor{stream: s, client: actor.NewActorClient[struct{}](StreamActorType, actorID, service)}
	}
}

// Bootstrap implements actor.ActorBootstrapper
// Every replica runs it when it starts, routed to the replica the actor is active on, so it must stay idempotent
func (a *streamActor) Bootstrap(parentCtx context.Context, env actor.Envelope) error {
	ctx, cancel := context.WithTimeout(parentCtx, streamAlarmTimeout)
	defer cancel()

	var data streamBootstrap
	err := env.Decode(&data)
	if err != nil {
		return fmt.Errorf("error decoding the bootstrap data of the %s actor: %w", StreamActorType, err)
	}

	// A replica with the stream off deletes the keepalive alarm, so it stops once every replica has it off
	if !data.Enabled {
		err = a.client.DeleteAlarm(ctx, alarmStreamKeepalive)
		if err != nil && !errors.Is(err, actor.ErrAlarmNotFound) {
			return fmt.Errorf("error deleting the audit log stream keepalive alarm: %w", err)
		}
		return nil
	}

	// A replica with the stream on keeps the alarm, which moves the actor to a replica with the stream on once the one it is active on goes away
	err = a.client.SetAlarm(ctx, alarmStreamKeepalive, actor.AlarmProperties{
		DueTime:  time.Now().Add(time.Minute),
		Interval: streamKeepaliveInterval,
	})
	if err != nil {
		return fmt.Errorf("error setting the audit log stream keepalive alarm: %w", err)
	}

	// Start the stream right away when the actor is active on a replica that has it on
	if a.stream != nil {
		a.stream.start(ctx)
	}
	return nil
}

// Alarm implements actor.ActorAlarm
// On a replica with the stream off it does nothing, because during a rolling restart that turns the stream on, deleting the alarm would leave the stream off for good
func (a *streamActor) Alarm(ctx context.Context, name string, _ actor.Envelope) error {
	if name != alarmStreamKeepalive {
		return fmt.Errorf("unsupported alarm '%s' for the %s actor", name, StreamActorType)
	}

	if a.stream != nil {
		a.stream.start(ctx)
	}
	return nil
}

// Deactivate implements actor.ActorDeactivate
// It runs when the replica stops, so the stream can resume on the replica that activates the actor next
func (a *streamActor) Deactivate(_ context.Context) error {
	if a.stream != nil {
		a.stream.stop()
	}
	return nil
}
