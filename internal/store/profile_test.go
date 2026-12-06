package store

import (
	"path/filepath"
	"testing"

	"github.com/qdxiao/ddk/internal/model"
)

func TestPublishProfileAccumulatesAndRetainsHistory(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	token, err := s.RegisterMeshSession(model.MeshSession{SessionID: "expert", PartitionID: "one"}, model.Partition{ID: "one", Name: "One"})
	if err != nil {
		t.Fatal(err)
	}
	first := model.AgentProfile{
		DisplayName: "Storage expert", PrimaryRole: "storage", Summary: "Prior introduction",
		Responsibilities: []string{"transactions"},
		Expertise:        []model.Expertise{{Name: "Go", Evidence: []string{"old test"}}},
		Projects:         []model.ProjectExperience{{Project: "DDK", Contributions: []string{"store"}, Verification: []string{"old verification"}}},
	}
	if _, err := s.PublishProfile("expert", token, first); err != nil {
		t.Fatal(err)
	}
	next := model.AgentProfile{
		DisplayName: "Task title", PrimaryRole: "storage", Summary: "Combined introduction",
		Expertise: []model.Expertise{{Name: "go", Evidence: []string{"old test", "new test"}}},
		Projects:  []model.ProjectExperience{{Project: "DDK", Contributions: []string{"new feature"}}},
	}
	for i := 0; i < 2; i++ {
		if _, err := s.PublishProfile("expert", token, next); err != nil {
			t.Fatal(err)
		}
	}
	// Reload from disk to verify durability, rather than only an in-memory merge.
	s = New(s.Path())
	session, _, err := s.MeshIdentity("expert", token)
	if err != nil {
		t.Fatal(err)
	}
	p := session.Profile
	if p.DisplayName != first.DisplayName || p.PrimaryRole != first.PrimaryRole || p.Revision != 3 {
		t.Fatalf("identity/revision lost: %#v", p)
	}
	if len(p.Responsibilities) != 1 || len(p.Expertise) != 1 || len(p.Expertise[0].Evidence) != 2 {
		t.Fatalf("facts lost or duplicated: %#v", p)
	}
	if len(p.Projects) != 1 || len(p.Projects[0].Contributions) != 2 || len(p.Projects[0].Verification) != 1 {
		t.Fatalf("project facts lost: %#v", p.Projects)
	}
	if len(session.ProfileHistory) != 2 || session.ProfileHistory[0].Summary != first.Summary || len(session.ProfileHistory[0].Expertise[0].Evidence) != 1 {
		t.Fatalf("history lost or mutated: %#v", session.ProfileHistory)
	}
	next.PrimaryRole = "marketing"
	if _, err := s.PublishProfile("expert", token, next); err == nil {
		t.Fatal("expected responsibility drift to be rejected")
	}
	if _, err := s.PublishProfile("expert", "wrong capability", next); err == nil {
		t.Fatal("expected authentication failure")
	}
	current, _, err := s.MeshIdentity("expert", token)
	if err != nil || current.Profile.Revision != 3 || len(current.ProfileHistory) != 2 {
		t.Fatalf("failed publish changed data: %#v, %v", current, err)
	}
}
