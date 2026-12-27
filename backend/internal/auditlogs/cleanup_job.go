package auditlogs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/italypaleale/francis/builtin/cronjob"
	"github.com/italypaleale/go-kit/auditlogs/siem"
	"gorm.io/gorm"

	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
)

const (
	// cleanupJobInterval is how often each audit cleanup job runs
	cleanupJobInterval = 24 * time.Hour
	// cleanupJobJitter spreads each occurrence around its scheduled time, so the cleanup jobs don't all hit the database at once
	cleanupJobJitter = 5 * time.Minute
	// cleanupBatchSize bounds how many entries one statement deletes in SQLite, since other writes wait for it
	cleanupBatchSize = 1000
	// cleanupBatchPause is the gap between two batches, in which the other writes get their turn and SQLite can reuse its write-ahead log instead of growing it
	cleanupBatchPause = 50 * time.Millisecond
	// streamRetentionGrace is how much longer than the retention the cleanup keeps entries the audit log stream hasn't shipped yet
	streamRetentionGrace = 30 * 24 * time.Hour
	// streamOrderMargin is how much older than the newest shipped entry an unshipped one can be, since the stream orders entries by transaction rather than by time
	streamOrderMargin = time.Hour
)

type cleanupJobs struct {
	db            *gorm.DB
	retentionDays int
	// streaming keeps entries the audit log stream hasn't shipped yet
	streaming bool
}

// newCleanupJobs returns the cron job actors for audit retention
func newCleanupJobs(db *gorm.DB, retentionDays int, streaming bool) ([]*cronjob.CronJob, error) {
	jobs := &cleanupJobs{db: db, retentionDays: retentionDays, streaming: streaming}

	clearAuditLogs, err := newCleanupJob("ClearAuditLogs", jobs.clearAuditLogs)
	if err != nil {
		return nil, err
	}

	return []*cronjob.CronJob{clearAuditLogs}, nil
}

// newCleanupJob applies the shared daily schedule to each audit cleanup
func newCleanupJob(name string, fn func(context.Context) error) (*cronjob.CronJob, error) {
	cronActor, err := cronjob.New(
		name,
		cronjob.WithJob(fn),
		cronjob.WithInterval(cleanupJobInterval),
		cronjob.WithJitter(cleanupJobJitter),
		// Also run right after the job is first registered, so rows that expired while Pocket ID wasn't running are removed at startup
		cronjob.WithImmediate(),
		cronjob.WithLogger(slog.Default()),
	)
	if err != nil {
		return nil, fmt.Errorf("error creating %s cron job: %w", name, err)
	}

	return cronActor, nil
}

// clearAuditLogs deletes audit logs older than the configured retention window
func (j *cleanupJobs) clearAuditLogs(ctx context.Context) error {
	cutoff := time.Now().AddDate(0, 0, -j.retentionDays)

	// Keep the entries the audit log stream hasn't shipped yet, so a collector that is down doesn't lose them
	if j.streaming {
		cutoff = j.streamCutoff(ctx, cutoff)
	}

	// Delete in batches on SQLite, so removing a large backlog doesn't block the other writes until it is done
	var deleted int64
	for {
		batch := j.db.
			Model(&AuditLog{}).
			Select("id").
			Where("created_at < ?", datatype.DateTime(cutoff))
		// Postgres only locks the deleted entries, so it removes all of them at once
		if j.db.Name() == "sqlite" {
			batch = batch.Limit(cleanupBatchSize)
		}
		st := j.db.
			WithContext(ctx).
			Delete(&AuditLog{}, "id IN (?)", batch)
		if st.Error != nil {
			return fmt.Errorf("failed to delete old audit logs: %w", st.Error)
		}

		deleted += st.RowsAffected
		if st.RowsAffected < cleanupBatchSize {
			break
		}

		// Leave a gap for the other writes
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cleanupBatchPause):
		}
	}

	slog.InfoContext(ctx, "Deleted old audit logs", slog.Int64("count", deleted))

	return nil
}

// streamCutoff moves the cleanup cutoff back to keep the entries the audit log stream hasn't shipped yet
func (j *cleanupJobs) streamCutoff(ctx context.Context, cutoff time.Time) time.Time {
	// Without a cursor the stream hasn't started, and it never ships the entries written before it does
	store := &streamStore{db: j.db}
	pos, err := store.GetPosition(ctx)
	if errors.Is(err, siem.ErrPositionNotFound) {
		return cutoff
	}

	// Nothing is held back when the stream has shipped everything, and everything allowed is when it can't tell
	var pending int64
	if err == nil {
		pending, err = store.CountPending(ctx, pos)
	}
	if err != nil {
		slog.WarnContext(ctx, "Failed to read how far the audit log stream has shipped, keeping old audit logs for the grace period", slog.Any("error", err))
		return cutoff.Add(-streamRetentionGrace)
	}
	if pending == 0 {
		return cutoff
	}

	streamCutoff := streamPruneCutoff(cutoff, time.Unix(pos.EventCreatedAt, 0))
	if streamCutoff.Before(cutoff) {
		slog.WarnContext(ctx, "Keeping old audit logs that the audit log stream hasn't shipped yet", slog.Int64("pending", pending), slog.Time("keepingFrom", streamCutoff))
	}
	return streamCutoff
}

// streamPruneCutoff moves the cleanup cutoff back to shortly before the newest shipped entry, but never further than streamRetentionGrace, so a collector that stays down can't grow the table forever
func streamPruneCutoff(cutoff time.Time, shipped time.Time) time.Time {
	keepFrom := shipped.Add(-streamOrderMargin)
	floor := cutoff.Add(-streamRetentionGrace)
	switch {
	case !keepFrom.Before(cutoff):
		return cutoff
	case keepFrom.Before(floor):
		return floor
	default:
		return keepFrom
	}
}
