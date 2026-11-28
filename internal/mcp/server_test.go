package mcp

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
)

func TestServeWhoAmIAndTools(t *testing.T) {
	t.Setenv("DDK_DISABLE_AUTO_DISPATCH", "1")
	s := store.New(filepath.Join(t.TempDir(), "sessions.json"))
	token, err := s.RegisterMeshSession(model.MeshSession{SessionID: "thr", PartitionID: "part"}, model.Partition{ID: "part", Name: "Project"})
	if err != nil {
		t.Fatal(err)
	}
	requests := []map[string]any{
		{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18"}},
		{"jsonrpc": "2.0", "method": "notifications/initialized", "params": map[string]any{}},
		{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}},
		{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{"name": "ddk_whoami", "arguments": map[string]any{"session_id": "thr", "capability": token}}},
	}
	var input strings.Builder
	for _, request := range requests {
		data, _ := json.Marshal(request)
		input.Write(data)
		input.WriteByte('\n')
	}
	var output bytes.Buffer
	if err := Serve(strings.NewReader(input.String()), &output, s); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 3 || !strings.Contains(lines[1], "ddk_publish_profile") || !strings.Contains(lines[2], "Project") {
		t.Fatalf("output = %s", output.String())
	}
	for _, line := range lines {
		var envelope struct {
			JSONRPC string `json:"jsonrpc"`
		}
		if err := json.Unmarshal([]byte(line), &envelope); err != nil || envelope.JSONRPC != "2.0" {
			t.Fatalf("response is not JSON-RPC 2.0: %s", line)
		}
	}
	if !strings.Contains(lines[0], `"protocolVersion":"2025-06-18"`) {
		t.Fatalf("initialize did not negotiate requested protocol: %s", lines[0])
	}
}

func TestDelegateSubmitReviewAndAcceptThroughMCP(t *testing.T) {
	s := store.New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part", Name: "Project"}
	tokenA, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, partition)
	tokenB, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part"}, partition)

	delegate := toolCall{Name: "ddk_delegate_task", Arguments: map[string]any{
		"session_id": "a", "capability": tokenA, "target_session_id": "b",
		"title": "Review", "objective": "Review transaction design", "allow_redelegation": true,
	}}
	delegated := callTool(delegate, s)
	if delegated.IsError || !strings.Contains(delegated.Content[0].Text, `"status": "queued"`) ||
		!strings.Contains(delegated.Content[0].Text, `"transport": "codex_app_send_message_to_thread"`) ||
		!strings.Contains(delegated.Content[0].Text, `"target_session_id": "b"`) ||
		!strings.Contains(delegated.Content[0].Text, "ddk_task_status") {
		t.Fatalf("delegate result = %#v", delegated)
	}
	var payload struct {
		Task     model.DelegatedTask `json:"task"`
		Delivery struct {
			TargetSessionID string `json:"target_session_id"`
			Prompt          string `json:"prompt"`
		} `json:"delivery"`
	}
	if err := json.Unmarshal([]byte(delegated.Content[0].Text), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Delivery.TargetSessionID != "b" || !strings.Contains(payload.Delivery.Prompt, payload.Task.ID) {
		t.Fatalf("delivery packet = %#v", payload.Delivery)
	}
	confirmed := callTool(toolCall{Name: "ddk_confirm_delivery", Arguments: map[string]any{
		"session_id": "a", "capability": tokenA, "task_id": payload.Task.ID,
	}}, s)
	if confirmed.IsError || !strings.Contains(confirmed.Content[0].Text, `"status": "running"`) {
		t.Fatalf("confirm result = %#v", confirmed)
	}
	submitted := callTool(toolCall{Name: "ddk_submit_task_result", Arguments: map[string]any{
		"session_id": "b", "capability": tokenB, "task_id": payload.Task.ID, "result": "Initial result",
	}}, s)
	if submitted.IsError || !strings.Contains(submitted.Content[0].Text, `"status": "submitted"`) ||
		!strings.Contains(submitted.Content[0].Text, `"target_session_id": "a"`) ||
		!strings.Contains(submitted.Content[0].Text, "ddk_accept_task_result") {
		t.Fatalf("submit result = %#v", submitted)
	}
	revision := callTool(toolCall{Name: "ddk_request_task_revision", Arguments: map[string]any{
		"session_id": "a", "capability": tokenA, "task_id": payload.Task.ID, "feedback": "Add verification evidence",
	}}, s)
	if revision.IsError || !strings.Contains(revision.Content[0].Text, `"status": "revision_requested"`) ||
		!strings.Contains(revision.Content[0].Text, `"target_session_id": "b"`) {
		t.Fatalf("revision result = %#v", revision)
	}
	submitted = callTool(toolCall{Name: "ddk_submit_task_result", Arguments: map[string]any{
		"session_id": "b", "capability": tokenB, "task_id": payload.Task.ID, "result": "Looks correct with tests",
	}}, s)
	if submitted.IsError {
		t.Fatalf("second submit result = %#v", submitted)
	}
	accepted := callTool(toolCall{Name: "ddk_accept_task_result", Arguments: map[string]any{
		"session_id": "a", "capability": tokenA, "task_id": payload.Task.ID,
	}}, s)
	if accepted.IsError || !strings.Contains(accepted.Content[0].Text, `"status": "accepted"`) {
		t.Fatalf("accept result = %#v", accepted)
	}
	status := callTool(toolCall{Name: "ddk_task_status", Arguments: map[string]any{
		"session_id": "a", "capability": tokenA, "task_id": payload.Task.ID,
	}}, s)
	if status.IsError || !strings.Contains(status.Content[0].Text, "Looks correct with tests") {
		t.Fatalf("status result = %#v", status)
	}
}

func TestReportDeliveryFailureThroughMCP(t *testing.T) {
	s := store.New(filepath.Join(t.TempDir(), "sessions.json"))
	partition := model.Partition{ID: "part", Name: "Project"}
	tokenA, _ := s.RegisterMeshSession(model.MeshSession{SessionID: "a", PartitionID: "part"}, partition)
	_, _ = s.RegisterMeshSession(model.MeshSession{SessionID: "b", PartitionID: "part"}, partition)
	created, err := s.CreateTask("a", tokenA, model.DelegatedTask{ToSessionID: "b", Title: "Review", Objective: "Review"})
	if err != nil {
		t.Fatal(err)
	}
	failed := callTool(toolCall{Name: "ddk_report_delivery_failure", Arguments: map[string]any{
		"session_id": "a", "capability": tokenA, "task_id": created.ID, "reason": "target unavailable",
	}}, s)
	if failed.IsError || !strings.Contains(failed.Content[0].Text, `"status": "failed"`) || !strings.Contains(failed.Content[0].Text, "target unavailable") {
		t.Fatalf("delivery failure result = %#v", failed)
	}
}
