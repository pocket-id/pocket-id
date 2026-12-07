package auditlogs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"github.com/italypaleale/go-kit/auditlogs/siem"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/model"
)

// StreamCursorKey is the kv key that holds how far the audit log stream has shipped
const StreamCursorKey = "audit_log_stream_cursor"

// streamStore implements siem.Store on audit_logs, ordering entries by stream_seq, which the database assigns in an order no committed entry can appear behind
// On SQLite it is an AUTOINCREMENT column, and since every transaction takes the write lock when it begins, insert order is commit order
// On Postgres it is the ID of the inserting transaction, and an entry is only read once every transaction with a lower ID has ended
type streamStore struct {
	db *gorm.DB
}

// streamRow is an audit log entry along with its place in the stream
type streamRow struct {
	AuditLog
	StreamSeq int64
}

func (s *streamStore) GetPosition(ctx context.Context) (siem.Position, error) {
	var row model.KV
	err := s.db.WithContext(ctx).Where("key = ?", StreamCursorKey).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return siem.Position{}, siem.ErrPositionNotFound
	} else if err != nil {
		return siem.Position{}, err
	}

	return siem.ParsePosition(*row.Value)
}

func (s *streamStore) SetPosition(ctx context.Context, prev siem.Position, next siem.Position) (bool, error) {
	// The encoded cursor is byte-stable, so comparing it against the stored value is a compare-and-swap
	res := s.db.WithContext(ctx).
		Model(&model.KV{}).
		Where("key = ? AND value = ?", StreamCursorKey, prev.Encode()).
		Update("value", next.Encode())
	return res.RowsAffected == 1, res.Error
}

// bootstrapToHead stores a cursor at the newest entry unless there is one already, so turning the stream on doesn't ship the history before it
// The cursor's time is now, so the cleanup keeps every entry written after it until the entry is shipped
func (s *streamStore) bootstrapToHead(ctx context.Context) (bool, error) {
	// Find the head of the stream, and on Postgres also the next transaction ID the server hands out
	head := siem.Position{V: siem.PositionVersion, EventCreatedAt: time.Now().Unix()}
	var nextXID int64
	if s.db.Name() == "sqlite" {
		// An empty table leaves the cursor at zero, which is still behind every future entry because AUTOINCREMENT never reuses a value
		err := s.db.WithContext(ctx).Raw(`SELECT COALESCE(MAX(stream_seq), 0) FROM audit_logs`).Scan(&head.Seq).Error
		if err != nil {
			return false, err
		}
	} else {
		// A transaction at or above the snapshot's xmin may still write an entry, so the cursor starts there, which can ship a few entries written just before it
		err := s.db.WithContext(ctx).
			Raw(`SELECT pg_snapshot_xmin(snap.s)::text::bigint, pg_snapshot_xmax(snap.s)::text::bigint FROM (SELECT pg_current_snapshot() AS s) AS snap`).
			Row().
			Scan(&head.Seq, &nextXID)
		if err != nil {
			return false, err
		}
	}

	// Store the head unless a cursor exists
	value := head.Encode()
	res := s.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&model.KV{Key: StreamCursorKey, Value: &value})
	if res.Error != nil || res.RowsAffected == 1 || s.db.Name() == "sqlite" {
		return res.RowsAffected == 1, res.Error
	}

	// A Postgres cursor ahead of the next transaction ID comes from another server, such as one the database was copied from with pg_dump, and nothing would ship until this server caught up with it
	pos, err := s.GetPosition(ctx)
	if err != nil || pos.Seq <= nextXID {
		return false, err
	}
	slog.WarnContext(ctx, "The audit log stream cursor is ahead of this database server, probably because the database was copied from another server, so the stream starts again at the newest entry")
	return s.SetPosition(ctx, pos, head)
}

func (s *streamStore) ListForShipping(ctx context.Context, pos siem.Position, limit int) ([]siem.Event, error) {
	var rows []streamRow
	err := s.pending(ctx, pos).
		Select("*").
		Order("stream_seq, id").
		Limit(limit).
		Find(&rows).
		Error
	if err != nil {
		return nil, err
	}

	events := make([]siem.Event, len(rows))
	for i, row := range rows {
		events[i] = row.toEvent()
	}
	return events, nil
}

func (s *streamStore) CountPending(ctx context.Context, pos siem.Position) (int64, error) {
	var count int64
	err := s.pending(ctx, pos).Count(&count).Error
	return count, err
}

// pending selects the settled entries that sort after the cursor
func (s *streamStore) pending(ctx context.Context, pos siem.Position) *gorm.DB {
	query := s.db.WithContext(ctx).Table("audit_logs")
	if s.db.Name() == "sqlite" {
		return query.Where("stream_seq > ?", pos.Seq)
	}

	// Entries below the snapshot's xmin are settled, because every transaction with a lower ID has committed or rolled back
	// Several entries share a transaction ID, so the entry ID breaks the tie, and the empty ID of a bootstrapped cursor sorts before all of them
	eventID := pos.EventID
	if eventID == "" {
		eventID = uuid.Nil().String()
	}
	return query.
		Where("stream_seq < pg_snapshot_xmin(pg_current_snapshot())::text::bigint").
		Where("(stream_seq, id) > (?, ?::uuid)", pos.Seq, eventID)
}

// toEvent maps an entry to the SIEM wire format
func (r streamRow) toEvent() siem.Event {
	metadata, _ := json.Marshal(r.Data) //nolint:errchkjson // Marshaling a map of strings can't fail

	// Entries of actions taken with a credential name it in data, the others only have an actor type such as ldap or system
	authMethod := r.Data["via"]
	if authMethod == "" {
		authMethod = string(r.ActorType)
	}

	event := siem.Event{
		ID:           r.ID,
		Time:         r.CreatedAt.ToTime(),
		EventType:    string(r.Event),
		Outcome:      "success",
		AuthMethod:   authMethod,
		TargetUserID: r.UserID,
		UserAgent:    r.UserAgent,
		Attributes: map[string]string{
			"actorType": string(r.ActorType),
			"actorId":   r.ActorID,
			"actorName": r.ActorName,
			"country":   r.Country,
			"city":      r.City,
		},
		Metadata: metadata,
		Position: siem.Position{
			V:              siem.PositionVersion,
			Seq:            r.StreamSeq,
			EventID:        r.ID,
			EventCreatedAt: r.CreatedAt.ToTime().Unix(),
		},
	}
	if r.ActorType == ActorUser {
		event.ActorUserID = r.ActorID
	}
	if r.IpAddress != nil {
		event.ClientIP = *r.IpAddress
	}
	return event
}
