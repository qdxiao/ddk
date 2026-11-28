package store

import (
	"path/filepath"
	"testing"

	"github.com/qdxiao/ddk/internal/eventlog"
	"github.com/qdxiao/ddk/internal/model"
)

func TestMeshMutationsProduceSafeEventsAndSnapshot(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part", Name: "Project"}
	tokenA, err := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, partition)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part"}, partition)
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "b", Title: "secret task title", Objective: "secret objective"})
	if err != nil {
		t.Fatal(err)
	}
	events, err := s.Events(eventlog.Query{TaskID: task.ID})
	if err != nil || len(events) != 1 || events[0].Type != "task.created" {
		t.Fatalf("Events() = %#v, %v", events, err)
	}
	if _, leaked := events[0].SafeMetadata["objective"]; leaked {
		t.Fatal("event metadata leaked task objective")
	}
	if events[0].Details == nil || events[0].Details.Objective != "secret objective" || events[0].Details.Title != "secret task title" {
		t.Fatalf("task event details = %#v", events[0].Details)
	}
	snapshot, err := s.MeshSnapshot()
	if err != nil || len(snapshot.Sessions) != 2 || len(snapshot.Tasks) != 1 || snapshot.Sequence == 0 {
		t.Fatalf("MeshSnapshot() = %#v, %v", snapshot, err)
	}
	for _, session := range snapshot.Sessions {
		if session.CapabilityHash != "" {
			t.Fatal("snapshot leaked capability hash")
		}
	}
}
