package eventlog

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/qdxiao/ddk/internal/model"
	_ "modernc.org/sqlite"
)

type Journal struct {
	db *sql.DB
}

type Query struct {
	AfterSequence  int64
	BeforeSequence int64
	PartitionID    string
	SessionID      string
	TaskID         string
	Limit          int
	Descending     bool
}

func Open(path string) (*Journal, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create event journal directory: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open event journal: %w", err)
	}
	db.SetMaxOpenConns(1)
	j := &Journal{db: db}
	if err := j.init(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return j, nil
}

func (j *Journal) Close() error { return j.db.Close() }

func (j *Journal) init(ctx context.Context) error {
	statements := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA synchronous=NORMAL`,
		`PRAGMA busy_timeout=3000`,
		`CREATE TABLE IF NOT EXISTS state_snapshot (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			payload BLOB NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS events (
			sequence INTEGER PRIMARY KEY AUTOINCREMENT,
			id TEXT NOT NULL UNIQUE,
			timestamp TEXT NOT NULL,
			partition_id TEXT NOT NULL DEFAULT '',
			session_id TEXT NOT NULL DEFAULT '',
			task_id TEXT NOT NULL DEFAULT '',
			source_session_id TEXT NOT NULL DEFAULT '',
			target_session_id TEXT NOT NULL DEFAULT '',
			type TEXT NOT NULL,
			phase TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			safe_metadata TEXT NOT NULL DEFAULT '{}',
			details TEXT NOT NULL DEFAULT '{}'
		)`,
		`CREATE INDEX IF NOT EXISTS events_partition_sequence ON events(partition_id, sequence)`,
		`CREATE INDEX IF NOT EXISTS events_session_sequence ON events(session_id, sequence)`,
		`CREATE INDEX IF NOT EXISTS events_task_sequence ON events(task_id, sequence)`,
	}
	for _, statement := range statements {
		if _, err := j.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("initialize event journal: %w", err)
		}
	}
	if err := j.ensureColumn(ctx, "events", "details", `TEXT NOT NULL DEFAULT '{}'`); err != nil {
		return err
	}
	return nil
}

func (j *Journal) ensureColumn(ctx context.Context, table, column, definition string) error {
	rows, err := j.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, kind string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if found {
		return nil
	}
	_, err = j.db.ExecContext(ctx, `ALTER TABLE `+table+` ADD COLUMN `+column+` `+definition)
	return err
}

// Commit atomically replaces the canonical state snapshot and appends the
// immutable events produced by that state transition.
func (j *Journal) Commit(ctx context.Context, snapshot []byte, events []model.Event) error {
	tx, err := j.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO state_snapshot(id, payload, updated_at) VALUES(1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET payload=excluded.payload, updated_at=excluded.updated_at`, snapshot, now.Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("write state snapshot: %w", err)
	}
	for i := range events {
		event := &events[i]
		if event.ID == "" {
			event.ID, err = newEventID()
			if err != nil {
				return err
			}
		}
		if event.Timestamp.IsZero() {
			event.Timestamp = now
		}
		metadata, err := json.Marshal(event.SafeMetadata)
		if err != nil {
			return fmt.Errorf("encode safe event metadata: %w", err)
		}
		details, err := json.Marshal(event.Details)
		if err != nil {
			return fmt.Errorf("encode event details: %w", err)
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO events(
			id, timestamp, partition_id, session_id, task_id, source_session_id,
			target_session_id, type, phase, status, duration_ms, safe_metadata, details
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			event.ID, event.Timestamp.UTC().Format(time.RFC3339Nano), event.PartitionID,
			event.SessionID, event.TaskID, event.SourceSessionID, event.TargetSessionID,
			event.Type, event.Phase, event.Status, event.DurationMS, string(metadata), string(details))
		if err != nil {
			return fmt.Errorf("append event %s: %w", event.Type, err)
		}
		event.Sequence, _ = result.LastInsertId()
	}
	return tx.Commit()
}

func (j *Journal) Append(ctx context.Context, event model.Event) (model.Event, error) {
	snapshot, found, err := j.LoadSnapshot(ctx)
	if err != nil {
		return model.Event{}, err
	}
	if !found {
		snapshot = []byte(`{"version":6}`)
	}
	events := []model.Event{event}
	if err := j.Commit(ctx, snapshot, events); err != nil {
		return model.Event{}, err
	}
	return events[0], nil
}

func (j *Journal) LoadSnapshot(ctx context.Context) ([]byte, bool, error) {
	var payload []byte
	err := j.db.QueryRowContext(ctx, `SELECT payload FROM state_snapshot WHERE id=1`).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read state snapshot: %w", err)
	}
	return payload, true, nil
}

func (j *Journal) LatestSequence(ctx context.Context) (int64, error) {
	var sequence int64
	if err := j.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sequence), 0) FROM events`).Scan(&sequence); err != nil {
		return 0, err
	}
	return sequence, nil
}

func (j *Journal) List(ctx context.Context, query Query) ([]model.Event, error) {
	limit := query.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	order := "ASC"
	if query.Descending {
		order = "DESC"
	}
	statement := `SELECT sequence, id, timestamp, partition_id, session_id,
		task_id, source_session_id, target_session_id, type, phase, status, duration_ms, safe_metadata, details
		FROM events
		WHERE sequence > ?
		AND (? = 0 OR sequence < ?)
		AND (? = '' OR partition_id = ?)
		AND (? = '' OR session_id = ? OR source_session_id = ? OR target_session_id = ?)
		AND (? = '' OR task_id = ?)
		ORDER BY sequence ` + order + ` LIMIT ?`
	rows, err := j.db.QueryContext(ctx, statement, query.AfterSequence,
		query.BeforeSequence, query.BeforeSequence,
		query.PartitionID, query.PartitionID,
		query.SessionID, query.SessionID, query.SessionID, query.SessionID,
		query.TaskID, query.TaskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []model.Event
	for rows.Next() {
		var event model.Event
		var timestamp, metadata, details string
		if err := rows.Scan(&event.Sequence, &event.ID, &timestamp, &event.PartitionID,
			&event.SessionID, &event.TaskID, &event.SourceSessionID, &event.TargetSessionID,
			&event.Type, &event.Phase, &event.Status, &event.DurationMS, &metadata, &details); err != nil {
			return nil, err
		}
		event.Timestamp, _ = time.Parse(time.RFC3339Nano, timestamp)
		_ = json.Unmarshal([]byte(metadata), &event.SafeMetadata)
		if details != "" && details != "null" && details != "{}" {
			_ = json.Unmarshal([]byte(details), &event.Details)
		}
		result = append(result, event)
	}
	return result, rows.Err()
}

func newEventID() (string, error) {
	data := make([]byte, 12)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return "evt_" + hex.EncodeToString(data), nil
}
