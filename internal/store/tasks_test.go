package store

import (
	"path/filepath"
	"testing"

	"github.com/qdxiao/ddk/internal/model"
)

func TestTaskLifecycleAndPartitionIsolation(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partitionA := model.Partition{ID: "part_a", Name: "A"}
	partitionB := model.Partition{ID: "part_b", Name: "B"}
	tokenA, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part_a"}, partitionA)
	tokenB, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part_a"}, partitionA)
	_, _ = s.RegisterMeshSession(model.MeshSession{SessionID: "outside", PartitionID: "part_b"}, partitionB)

	if _, err := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "outside", Title: "secret", Objective: "cross boundary"}); err == nil {
		t.Fatal("expected cross-partition delegation to fail")
	}
	created, err := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "b", Title: "Review", Objective: "Review transaction design"})
	if err != nil {
		t.Fatal(err)
	}
	inbox, err := s.Inbox("b", tokenB, false)
	if err != nil || len(inbox) != 1 || inbox[0].ID != created.ID {
		t.Fatalf("Inbox() = %#v, %v", inbox, err)
	}
	confirmed, err := s.ConfirmTaskDelivery("a", tokenA, created.ID)
	if err != nil || confirmed.Status != model.TaskRunning {
		t.Fatalf("ConfirmTaskDelivery() = %#v, %v", confirmed, err)
	}
	confirmedAgain, err := s.ConfirmTaskDelivery("a", tokenA, created.ID)
	if err != nil || confirmedAgain.Status != model.TaskRunning {
		t.Fatalf("idempotent ConfirmTaskDelivery() = %#v, %v", confirmedAgain, err)
	}
	if _, err := s.ConfirmTaskDelivery("b", tokenB, created.ID); err == nil {
		t.Fatal("expected recipient to be unable to confirm sender delivery")
	}
	if _, err := s.FailTaskDelivery("a", tokenA, created.ID, "late failure"); err == nil {
		t.Fatal("expected delivery failure after confirmation to be rejected")
	}
	if confirmed.StartedAt.IsZero() {
		t.Fatal("confirmed task has no start time")
	}
	if _, err := s.ClaimTaskForDispatch(created.ID); err == nil {
		t.Fatal("expected legacy worker claim after App delivery confirmation to fail")
	}
	submitted, err := s.SubmitTaskResult("b", tokenB, created.ID, "Reviewed, but missing evidence")
	if err != nil || submitted.Status != model.TaskSubmitted || submitted.Attempt != 1 {
		t.Fatalf("SubmitTaskResult() = %#v, %v", submitted, err)
	}
	if _, err := s.AcceptTaskResult("b", tokenB, created.ID); err == nil {
		t.Fatal("expected recipient to be unable to accept its own result")
	}
	revision, err := s.RequestTaskRevision("a", tokenA, created.ID, "include test evidence")
	if err != nil || revision.Status != model.TaskRevisionRequested || revision.RevisionCount != 1 {
		t.Fatalf("RequestTaskRevision() = %#v, %v", revision, err)
	}
	submitted, err = s.SubmitTaskResult("b", tokenB, created.ID, "Reviewed and verified with tests")
	if err != nil || submitted.Status != model.TaskSubmitted || submitted.Attempt != 2 {
		t.Fatalf("second SubmitTaskResult() = %#v, %v", submitted, err)
	}
	accepted, err := s.AcceptTaskResult("a", tokenA, created.ID)
	if err != nil || accepted.Status != model.TaskAccepted {
		t.Fatalf("AcceptTaskResult() = %#v, %v", accepted, err)
	}
	status, err := s.TaskStatus("a", tokenA, created.ID)
	if err != nil || status.Result != "Reviewed and verified with tests" {
		t.Fatalf("TaskStatus() = %#v, %v", status, err)
	}
	outbox, err := s.Outbox("a", tokenA, false)
	if err != nil || len(outbox) != 1 || outbox[0].Status != model.TaskAccepted {
		t.Fatalf("Outbox() = %#v, %v", outbox, err)
	}
}

func TestSenderCanReportQueuedDeliveryFailure(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part", Name: "Project"}
	tokenA, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, partition)
	tokenB, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part"}, partition)
	created, err := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "b", Title: "Review", Objective: "Review transaction design"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.FailTaskDelivery("b", tokenB, created.ID, "not sender"); err == nil {
		t.Fatal("expected recipient to be unable to report transport failure")
	}
	failed, err := s.FailTaskDelivery("a", tokenA, created.ID, "Codex App rejected delivery")
	if err != nil || failed.Status != model.TaskFailed || failed.Error == "" {
		t.Fatalf("FailTaskDelivery() = %#v, %v", failed, err)
	}
	failedAgain, err := s.FailTaskDelivery("a", tokenA, created.ID, "duplicate")
	if err != nil || failedAgain.Status != model.TaskFailed || failedAgain.Error != failed.Error {
		t.Fatalf("idempotent FailTaskDelivery() = %#v, %v", failedAgain, err)
	}
}

func TestRedelegationDepthAndCycle(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part", Name: "Project"}
	tokenA, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, partition)
	tokenB, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part"}, partition)
	tokenC, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "c", PartitionID: "part"}, partition)
	parent, err := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "b", Title: "Parent", Objective: "Coordinate", AllowRedelegation: true, MaxDepth: 2})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreateTask("b", tokenB, model.DelegatedTask{ToSessionID: "c", ParentTaskID: parent.ID, Title: "Child", Objective: "Investigate"})
	if err != nil || child.Depth != 1 {
		t.Fatalf("child = %#v, %v", child, err)
	}
	if _, err := s.CreateTask("c", tokenC, model.DelegatedTask{ToSessionID: "a", ParentTaskID: child.ID, Title: "Cycle", Objective: "Return to origin"}); err == nil {
		t.Fatal("expected delegation cycle to be rejected")
	}
}

func TestRequiredChildMustBeAcceptedBeforeParentSubmission(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part", Name: "Project"}
	tokenA, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, partition)
	tokenB, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part"}, partition)
	tokenC, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "c", PartitionID: "part"}, partition)
	parent, err := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "b", Title: "Integrate", Objective: "Integrate expert work", AllowRedelegation: true})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s.ConfirmTaskDelivery("a", tokenA, parent.ID)
	child, err := s.CreateTask("b", tokenB, model.DelegatedTask{ToSessionID: "c", ParentTaskID: parent.ID, Title: "Specialty", Objective: "Provide specialty review"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s.ConfirmTaskDelivery("b", tokenB, child.ID)
	if _, err := s.SubmitTaskResult("b", tokenB, parent.ID, "premature integration"); err == nil {
		t.Fatal("expected required child to block parent submission")
	}
	if _, err := s.SubmitTaskResult("c", tokenC, child.ID, "specialist result"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AcceptTaskResult("b", tokenB, child.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SubmitTaskResult("b", tokenB, parent.ID, "integrated result"); err != nil {
		t.Fatalf("parent submission after child acceptance: %v", err)
	}
}

func TestOptionalChildDoesNotBlockParentSubmission(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part", Name: "Project"}
	tokenA, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, partition)
	tokenB, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part"}, partition)
	_, _ = s.RegisterMeshSession(model.MeshSession{SessionID: "c", PartitionID: "part"}, partition)
	parent, _ := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "b", Title: "Integrate", Objective: "Integrate", AllowRedelegation: true})
	_, _ = s.ConfirmTaskDelivery("a", tokenA, parent.ID)
	if _, err := s.CreateTask("b", tokenB, model.DelegatedTask{ToSessionID: "c", ParentTaskID: parent.ID, Title: "Nice to have", Objective: "Optional research", Optional: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SubmitTaskResult("b", tokenB, parent.ID, "valid without optional research"); err != nil {
		t.Fatalf("optional child blocked parent: %v", err)
	}
}

func TestDelegatorCanRejectSubmittedResult(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part", Name: "Project"}
	tokenA, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, partition)
	tokenB, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part"}, partition)
	task, _ := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "b", Title: "Review", Objective: "Review"})
	_, _ = s.ConfirmTaskDelivery("a", tokenA, task.ID)
	_, _ = s.SubmitTaskResult("b", tokenB, task.ID, "unsupported claim")
	rejected, err := s.RejectTaskResult("a", tokenA, task.ID, "evidence is unavailable")
	if err != nil || rejected.Status != model.TaskFailed || rejected.Error != "evidence is unavailable" {
		t.Fatalf("RejectTaskResult() = %#v, %v", rejected, err)
	}
}
