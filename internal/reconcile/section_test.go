package reconcile

import (
	"github.com/qdxiao/ddk/internal/codex"
	"github.com/qdxiao/ddk/internal/store"
	"path/filepath"
	"testing"
)

func TestNativeSectionOverridesMissingLegacyState(t *testing.T) {
	s := store.New(filepath.Join(t.TempDir(), "sessions.json"))
	threads := []codex.Thread{
		{ID: "shared", SectionKnown: true, Section: &codex.Section{ID: "section-test", Name: "test"}},
		{ID: "private", SectionKnown: true},
	}
	report, err := RunWithState(s, fakeLister{threads: threads}, filepath.Join(t.TempDir(), "absent.json"))
	if err != nil || report.Observed != 2 {
		t.Fatalf("%#v %v", report, err)
	}
	snapshot, err := s.MeshSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	partitions := map[string]string{}
	for _, p := range snapshot.Partitions {
		partitions[p.ID] = p.Name
	}
	for _, session := range snapshot.Sessions {
		if session.SessionID == "shared" && partitions[session.PartitionID] != "test" {
			t.Fatal("native section was ignored")
		}
		if session.SessionID == "private" && partitions[session.PartitionID] == "test" {
			t.Fatal("unsectioned thread entered shared partition")
		}
	}
}
