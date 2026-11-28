package store

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/qdxiao/ddk/internal/model"
)

func TestUpsertGetDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "sessions.json")
	s := New(path)
	session := model.Session{
		SessionID: "thread-1", Title: "退款功能", Priority: "P1", Status: "active",
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := s.Upsert(session); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.Get("thread-1")
	if err != nil || !found || got.Title != session.Title {
		t.Fatalf("Get() = %#v, %v, %v", got, found, err)
	}
	session.Description = "updated"
	if err := s.Upsert(session); err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Description != "updated" {
		t.Fatalf("List() = %#v, %v", list, err)
	}
	if err := s.Delete("thread-1"); err != nil {
		t.Fatal(err)
	}
	list, err = s.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("List() after delete = %#v, %v", list, err)
	}
}

func TestConcurrentUpserts(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			now := time.Now()
			if err := s.Upsert(model.Session{SessionID: fmt.Sprintf("thread-%d", i), Title: "test", Priority: "P2", Status: "active", CreatedAt: now, UpdatedAt: now}); err != nil {
				t.Errorf("Upsert(%d): %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	sessions, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 20 {
		t.Fatalf("expected 20 sessions, got %d", len(sessions))
	}
}

func TestRejectsUnknownSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	if err := writeTestFile(path, []byte(`{"version":99,"sessions":[]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := New(path).List(); err == nil {
		t.Fatal("expected unsupported schema error")
	}
}

func TestMigratesVersionOneDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	data := []byte(`{"version":1,"sessions":[{"codex_thread_id":"old","title":"legacy","priority":"P1","status":"active","created_at":"2025-01-01T00:00:00Z","updated_at":"2025-01-01T00:00:00Z"}]}`)
	if err := writeTestFile(path, data); err != nil {
		t.Fatal(err)
	}
	sessions, err := New(path).List()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].WorkflowStatus != "todo" || sessions[0].Provider != "codex" || sessions[0].SessionID != "old" || !sessions[0].Started {
		t.Fatalf("migration result = %#v", sessions)
	}
}
