package claude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewSessionID(t *testing.T) {
	id, err := NewSessionID()
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 36 || id[14] != '4' {
		t.Fatalf("invalid UUID v4: %q", id)
	}
}

func TestParseIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions-index.json")
	data := []byte(`{"entries":[{"sessionId":"abc","firstPrompt":"fix tests","summary":"Test fix","created":"2026-01-01T00:00:00Z","modified":"2026-01-02T00:00:00Z","projectPath":"/tmp/project","gitBranch":"main","isSidechain":false},{"sessionId":"child","isSidechain":true}]}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sessions, err := parseIndex(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != "abc" || sessions[0].Title != "Test fix" {
		t.Fatalf("sessions = %#v", sessions)
	}
}
