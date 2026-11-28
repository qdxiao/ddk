package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
)

func TestServiceSnapshotAndSingleInstance(t *testing.T) {
	// Unix-domain socket paths are limited to 104 bytes on macOS. t.TempDir()
	// can exceed that limit when the test name is included in the path.
	root, err := os.MkdirTemp("/tmp", "ddk-core-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	s := store.New(filepath.Join(root, "sessions.json"))
	_, err = s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, model.Partition{ID: "part", Name: "Project"})
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(root, "core.sock")
	service, err := Listen(socket, s)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if _, err := Listen(socket, s); err != ErrAlreadyRunning {
		t.Fatalf("second Listen() error = %v", err)
	}
	snapshot, err := NewClient(socket).Snapshot(context.Background())
	if err != nil || len(snapshot.Partitions) != 1 || len(snapshot.Sessions) != 1 {
		t.Fatalf("Snapshot() = %#v, %v", snapshot, err)
	}
}
