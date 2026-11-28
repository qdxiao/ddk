package app

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qdxiao/ddk/internal/store"
)

func TestValidPriority(t *testing.T) {
	got, err := validPriority("p1")
	if err != nil || got != "P1" {
		t.Fatalf("validPriority() = %q, %v", got, err)
	}
	if _, err := validPriority("high"); err == nil {
		t.Fatal("expected invalid priority error")
	}
}

func TestCreateClaudeWithoutOpening(t *testing.T) {
	t.Setenv("DDK_CLAUDE_BIN", "/fake/claude")
	var out bytes.Buffer
	s := store.New(filepath.Join(t.TempDir(), "sessions.json"))
	r := &runtime{in: strings.NewReader(""), out: &out, errOut: &out, store: s}
	if err := r.create([]string{"--provider", "claude", "--name", "Claude task", "--priority", "P1", "--cwd", t.TempDir(), "--no-open"}); err != nil {
		t.Fatal(err)
	}
	sessions, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].Provider != "claude" || sessions[0].Started || sessions[0].SessionID == "" {
		t.Fatalf("created session = %#v", sessions)
	}
}

func TestSplitTags(t *testing.T) {
	got := splitTags("Payment, backend, payment")
	if len(got) != 2 || got[0] != "backend" || got[1] != "Payment" {
		t.Fatalf("splitTags() = %#v", got)
	}
}
