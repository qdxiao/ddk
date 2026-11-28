package eventlog

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/qdxiao/ddk/internal/model"
)

func TestOpenMigratesLegacyEventTableWithDetailsColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE events (
		sequence INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT NOT NULL UNIQUE, timestamp TEXT NOT NULL,
		partition_id TEXT NOT NULL DEFAULT '', session_id TEXT NOT NULL DEFAULT '', task_id TEXT NOT NULL DEFAULT '',
		source_session_id TEXT NOT NULL DEFAULT '', target_session_id TEXT NOT NULL DEFAULT '', type TEXT NOT NULL,
		phase TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT '', duration_ms INTEGER NOT NULL DEFAULT 0,
		safe_metadata TEXT NOT NULL DEFAULT '{}')`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	journal, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	if _, err := journal.Append(context.Background(), model.Event{Type: "task.created", Details: &model.EventDetails{Objective: "input"}}); err != nil {
		t.Fatal(err)
	}
}

func TestCommitSnapshotAndEventsAtomically(t *testing.T) {
	journal, err := Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	events := []model.Event{{Type: "task.created", PartitionID: "part", TaskID: "task_1", SafeMetadata: map[string]any{"status": "queued"}, Details: &model.EventDetails{Objective: "inspect input", Result: "done"}}}
	if err := journal.Commit(context.Background(), []byte(`{"version":6,"tasks":[]}`), events); err != nil {
		t.Fatal(err)
	}
	snapshot, found, err := journal.LoadSnapshot(context.Background())
	if err != nil || !found || len(snapshot) == 0 {
		t.Fatalf("LoadSnapshot() = %q, %v, %v", snapshot, found, err)
	}
	got, err := journal.List(context.Background(), Query{PartitionID: "part"})
	if err != nil || len(got) != 1 || got[0].Sequence != 1 || got[0].TaskID != "task_1" || got[0].Details == nil || got[0].Details.Result != "done" {
		t.Fatalf("List() = %#v, %v", got, err)
	}
	if err := journal.Commit(context.Background(), snapshot, []model.Event{{Type: "task.completed", PartitionID: "part", TaskID: "task_1"}}); err != nil {
		t.Fatal(err)
	}
	descending, err := journal.List(context.Background(), Query{PartitionID: "part", Descending: true, Limit: 1})
	if err != nil || len(descending) != 1 || descending[0].Sequence != 2 {
		t.Fatalf("descending List() = %#v, %v", descending, err)
	}
}
