package reconcile

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/qdxiao/ddk/internal/codex"
	"github.com/qdxiao/ddk/internal/store"
)

type fakeLister struct{ threads []codex.Thread }

func (f fakeLister) ListThreads(bool) ([]codex.Thread, error) { return f.threads, nil }

func TestRunObservesNonEphemeralSessions(t *testing.T) {
	root := t.TempDir()
	statePath := filepath.Join(t.TempDir(), "state.json")
	state := []byte(`{"electron-persisted-atom-state":{"sidebar-custom-sections-v3":{"acct":{"sections":[{"id":"shared","name":"Shared","itemKeys":["codex:thread:local:kept"]}]}}}}`)
	if err := os.WriteFile(statePath, state, 0o600); err != nil {
		t.Fatal(err)
	}
	s := store.New(filepath.Join(t.TempDir(), "sessions.json"))
	report, err := RunWithState(s, fakeLister{threads: []codex.Thread{
		{ID: "kept", CWD: root},
		{ID: "temporary", CWD: root, Ephemeral: true},
		{ID: "missing-cwd"},
		{ID: "deleted-directory", CWD: filepath.Join(root, "gone")},
	}}, statePath)
	if err != nil {
		t.Fatal(err)
	}
	if report.Seen != 4 || report.Observed != 3 || report.Skipped != 1 || len(report.Errors) != 0 {
		t.Fatalf("report = %#v", report)
	}
	data, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if string(data) == "" {
		t.Fatal("expected observed session to be persisted")
	}
}

func TestRuntimeStatusUsesCodexStatusAndRecentActivity(t *testing.T) {
	now := time.Unix(1_000, 0)
	active := codex.Thread{UpdatedAt: now.Add(-time.Hour).Unix()}
	active.Status.Type = "active"
	if got := runtimeStatus(active, now); got != "running" {
		t.Fatalf("active status = %q", got)
	}
	active.Status.ActiveFlags = []string{"waitingOnApproval"}
	if got := runtimeStatus(active, now); got != "approval" {
		t.Fatalf("approval status = %q", got)
	}
	recent := codex.Thread{UpdatedAt: now.Add(-5 * time.Second).Unix()}
	recent.Status.Type = "notLoaded"
	if got := runtimeStatus(recent, now); got != "running" {
		t.Fatalf("recent status = %q", got)
	}
	recent.UpdatedAt = now.Add(-time.Minute).Unix()
	if got := runtimeStatus(recent, now); got != "idle" {
		t.Fatalf("stale status = %q", got)
	}
}

func TestUniqueThreadsKeepsActiveThenNewestRecord(t *testing.T) {
	old := codex.Thread{ID: "same", UpdatedAt: 10}
	newer := codex.Thread{ID: "same", UpdatedAt: 20}
	other := codex.Thread{ID: "other", UpdatedAt: 15}
	got := uniqueThreads([]codex.Thread{old, other, newer})
	if len(got) != 2 || got[0].UpdatedAt != 20 || got[1].ID != "other" {
		t.Fatalf("deduplicated threads = %#v", got)
	}
	active := old
	active.Status.Type = "active"
	got = uniqueThreads([]codex.Thread{newer, active})
	if len(got) != 1 || got[0].Status.Type != "active" {
		t.Fatalf("active thread was not preferred: %#v", got)
	}
}
