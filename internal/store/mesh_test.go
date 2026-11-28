package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qdxiao/ddk/internal/model"
)

func TestMeshPartitionIsolationAndProfiles(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	now := time.Now()
	partitionA := model.Partition{ID: "part_a", Name: "A", Key: "a", Root: "/a", CreatedAt: now}
	partitionB := model.Partition{ID: "part_b", Name: "B", Key: "b", Root: "/b", CreatedAt: now}
	tokenA, err := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part_a"}, partitionA)
	if err != nil {
		t.Fatal(err)
	}
	tokenB, err := s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part_a"}, partitionA)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.RegisterMeshSession(model.MeshSession{SessionID: "outside", PartitionID: "part_b"}, partitionB)
	if err != nil {
		t.Fatal(err)
	}

	profile, err := s.PublishProfile("b", tokenB, model.AgentProfile{DisplayName: "DB expert", Summary: "Owns transaction analysis", PrimaryRole: "database"})
	if err != nil || profile.Revision != 1 {
		t.Fatalf("PublishProfile() = %#v, %v", profile, err)
	}
	peers, err := s.ListPeers("a", tokenA)
	if err != nil {
		t.Fatal(err)
	}
	if len(peers) != 1 || peers[0].SessionID != "b" || peers[0].Profile == nil {
		t.Fatalf("peers = %#v", peers)
	}
	if _, err := s.GetPeerProfile("a", tokenA, "outside"); err == nil {
		t.Fatal("expected cross-partition profile access to be denied")
	}
	if _, _, err := s.MeshIdentity("a", "wrong-token"); err == nil {
		t.Fatal("expected invalid capability to be rejected")
	}
	stored, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), tokenA) {
		t.Fatal("raw session capability must not be persisted")
	}
}

func TestMeshSessionFollowsAuthoritativePartitionMove(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partitionA := model.Partition{ID: "part_a", Name: "A"}
	partitionB := model.Partition{ID: "part_b", Name: "B"}
	if _, err := s.RegisterMeshSession(model.MeshSession{SessionID: "one", PartitionID: "part_a"}, partitionA); err != nil {
		t.Fatal(err)
	}
	token, err := s.RegisterMeshSession(model.MeshSession{SessionID: "one", PartitionID: "part_b"}, partitionB)
	if err != nil {
		t.Fatal(err)
	}
	identity, partition, err := s.MeshIdentity("one", token)
	if err != nil || identity.PartitionID != "part_b" || partition.ID != "part_b" {
		t.Fatalf("moved identity = %#v, partition = %#v, err = %v", identity, partition, err)
	}
}

func TestObservePreservesCapabilityAndProfile(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part_a", Name: "A"}
	token, err := s.RegisterMeshSession(model.MeshSession{SessionID: "one", PartitionID: "part_a", CWD: "/old"}, partition)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishProfile("one", token, model.AgentProfile{DisplayName: "Expert", Summary: "Knows the system", PrimaryRole: "backend"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveMeshSession(model.MeshSession{SessionID: "one", PartitionID: "part_a", CWD: "/new"}, partition); err != nil {
		t.Fatal(err)
	}
	identity, _, err := s.MeshIdentity("one", token)
	if err != nil {
		t.Fatalf("scanner must not rotate capability: %v", err)
	}
	if identity.CWD != "/new" || identity.Profile == nil || identity.Profile.DisplayName != "Expert" {
		t.Fatalf("identity = %#v", identity)
	}
}

func TestObserveMovesSessionWithCodexSectionAndPreservesIdentity(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partitionA := model.Partition{ID: "part_a", Name: "A"}
	partitionB := model.Partition{ID: "part_b", Name: "B"}
	token, err := s.RegisterMeshSession(model.MeshSession{SessionID: "one", PartitionID: "part_a", CWD: "/same"}, partitionA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishProfile("one", token, model.AgentProfile{DisplayName: "Expert", Summary: "Knows the system", PrimaryRole: "backend"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ObserveMeshSession(model.MeshSession{SessionID: "one", PartitionID: "part_b", CWD: "/same"}, partitionB); err != nil {
		t.Fatal(err)
	}
	identity, partition, err := s.MeshIdentity("one", token)
	if err != nil {
		t.Fatalf("Codex section sync must preserve capability: %v", err)
	}
	if identity.PartitionID != "part_b" || partition.ID != "part_b" || identity.Profile == nil || identity.Profile.DisplayName != "Expert" {
		t.Fatalf("moved identity = %#v, partition = %#v", identity, partition)
	}
}
