package app

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
)

func TestAllIsPureListAndIncludesArchived(t *testing.T) {
	var out bytes.Buffer
	s := store.New(filepath.Join(t.TempDir(), "sessions.json"))
	now := time.Now()
	for _, session := range []model.Session{
		{SessionID: "active", Title: "Active", Priority: "P2", Status: "active", WorkflowStatus: "doing", CreatedAt: now, UpdatedAt: now},
		{SessionID: "archived", Title: "Archived", Priority: "P2", Status: "archived", WorkflowStatus: "done", CreatedAt: now, UpdatedAt: now},
	} {
		if err := s.Upsert(session); err != nil {
			t.Fatal(err)
		}
	}
	r := &runtime{in: strings.NewReader(""), out: &out, errOut: &out, store: s}
	if err := r.all(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Active") || !strings.Contains(out.String(), "Archived") {
		t.Fatalf("all output = %s", out.String())
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	root := t.TempDir()
	source := store.New(filepath.Join(root, "source.json"))
	now := time.Now().Round(time.Second)
	original := model.Session{SessionID: "thread", Title: "Refund", Priority: "P1", Status: "active", WorkflowStatus: "blocked", Favorite: true, Project: "shop", CreatedAt: now, UpdatedAt: now}
	if err := source.Upsert(original); err != nil {
		t.Fatal(err)
	}
	exportPath := filepath.Join(root, "export.json")
	var output bytes.Buffer
	r := &runtime{in: strings.NewReader(""), out: &output, errOut: &output, store: source}
	if err := r.exportData([]string{"--output", exportPath}); err != nil {
		t.Fatal(err)
	}
	destination := store.New(filepath.Join(root, "destination.json"))
	r.store = destination
	if err := r.importData([]string{exportPath}); err != nil {
		t.Fatal(err)
	}
	got, found, err := destination.Get("thread")
	if err != nil || !found || got.WorkflowStatus != "blocked" || !got.Favorite {
		t.Fatalf("round trip = %#v, %v, %v", got, found, err)
	}
}

func TestShellInitZsh(t *testing.T) {
	var out bytes.Buffer
	r := &runtime{out: &out}
	if err := r.shellInit([]string{"zsh"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "alias ddl='ddk all'") || !strings.Contains(out.String(), "compctl") {
		t.Fatalf("shell init = %s", out.String())
	}
}
