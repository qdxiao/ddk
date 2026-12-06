package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
	"github.com/qdxiao/ddk/internal/worker"
)

type request struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolCall struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type toolResult struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

type content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func Serve(in io.Reader, out io.Writer, dataStore *store.Store) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	encoder := json.NewEncoder(out)
	for scanner.Scan() {
		var req request
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			if err := encoder.Encode(response{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}}); err != nil {
				return err
			}
			continue
		}
		if len(req.ID) == 0 {
			continue
		}
		res := handle(req, dataStore)
		if err := encoder.Encode(res); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func handle(req request, dataStore *store.Store) response {
	res := response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		if params.ProtocolVersion == "" {
			params.ProtocolVersion = "2025-03-26"
		}
		res.Result = map[string]any{
			"protocolVersion": params.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "ddk-session-mesh", "version": "0.6.0"},
		}
	case "ping":
		res.Result = map[string]any{}
	case "tools/list":
		res.Result = map[string]any{"tools": tools()}
	case "tools/call":
		var call toolCall
		if err := json.Unmarshal(req.Params, &call); err != nil {
			res.Error = &rpcError{Code: -32602, Message: "invalid tool arguments"}
			return res
		}
		res.Result = callTool(call, dataStore)
	default:
		res.Error = &rpcError{Code: -32601, Message: "method not found"}
	}
	return res
}

func callTool(call toolCall, dataStore *store.Store) toolResult {
	text, err := executeTool(call, dataStore)
	if err != nil {
		return toolResult{Content: []content{{Type: "text", Text: err.Error()}}, IsError: true}
	}
	return toolResult{Content: []content{{Type: "text", Text: text}}}
}

func executeTool(call toolCall, dataStore *store.Store) (string, error) {
	sessionID, capability, err := identityArgs(call.Arguments)
	if err != nil {
		return "", err
	}
	switch call.Name {
	case "ddk_whoami":
		session, partition, err := dataStore.MeshIdentity(sessionID, capability)
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"session": session, "partition": partition})
	case "ddk_list_peers":
		peers, err := dataStore.ListPeers(sessionID, capability)
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"peers": peers})
	case "ddk_get_profile":
		target, _ := call.Arguments["target_session_id"].(string)
		if target == "" {
			return "", errors.New("target_session_id is required")
		}
		peer, err := dataStore.GetPeerProfile(sessionID, capability, target)
		if err != nil {
			return "", err
		}
		return encode(peer)
	case "ddk_publish_profile":
		raw, ok := call.Arguments["profile"]
		if !ok {
			return "", errors.New("profile is required")
		}
		data, err := json.Marshal(raw)
		if err != nil {
			return "", err
		}
		var profile model.AgentProfile
		if err := json.Unmarshal(data, &profile); err != nil {
			return "", fmt.Errorf("decode profile: %w", err)
		}
		saved, err := dataStore.PublishProfile(sessionID, capability, profile)
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"published": true, "profile": saved})
	case "ddk_delegate_task":
		task := model.DelegatedTask{
			ToSessionID:        targetArg(call.Arguments),
			Title:              stringArg(call.Arguments, "title"),
			Objective:          stringArg(call.Arguments, "objective"),
			Context:            stringSliceArg(call.Arguments, "context"),
			ExpectedOutput:     stringArg(call.Arguments, "expected_output"),
			AcceptanceCriteria: stringSliceArg(call.Arguments, "acceptance_criteria"),
			ParentTaskID:       stringArg(call.Arguments, "parent_task_id"),
			AllowRedelegation:  boolArg(call.Arguments, "allow_redelegation"),
			Optional:           boolArg(call.Arguments, "optional"),
			MaxDepth:           intArg(call.Arguments, "max_depth"),
			MaxRevisions:       intArg(call.Arguments, "max_revisions"),
		}
		created, err := dataStore.CreateTask(sessionID, capability, task)
		if err != nil {
			return "", err
		}
		return encode(map[string]any{
			"task": created,
			"delivery": map[string]any{
				"transport":         "codex_app_send_message_to_thread",
				"target_session_id": created.ToSessionID,
				"prompt":            worker.TaskPrompt(created),
			},
			"next_action": "Deliver the exact prompt to target_session_id with Codex send_message_to_thread, then call ddk_confirm_delivery. If delivery fails, call ddk_report_delivery_failure.",
		})
	case "ddk_confirm_delivery":
		task, err := dataStore.ConfirmTaskDelivery(sessionID, capability, stringArg(call.Arguments, "task_id"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"delivery_confirmed": true, "task": task})
	case "ddk_report_delivery_failure":
		task, err := dataStore.FailTaskDelivery(sessionID, capability, stringArg(call.Arguments, "task_id"), stringArg(call.Arguments, "reason"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"delivery_failed": true, "task": task})
	case "ddk_inbox":
		tasks, err := dataStore.Inbox(sessionID, capability, boolArg(call.Arguments, "include_finished"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"tasks": tasks})
	case "ddk_outbox":
		tasks, err := dataStore.Outbox(sessionID, capability, boolArg(call.Arguments, "active_only"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"tasks": tasks})
	case "ddk_task_status":
		task, err := dataStore.TaskStatus(sessionID, capability, stringArg(call.Arguments, "task_id"))
		if err != nil {
			return "", err
		}
		return encode(task)
	case "ddk_submit_task_result", "ddk_complete_task":
		task, err := dataStore.SubmitTaskResult(sessionID, capability, stringArg(call.Arguments, "task_id"), stringArg(call.Arguments, "result"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{
			"submitted": true,
			"task":      task,
			"delivery": map[string]any{
				"transport":         "codex_app_send_message_to_thread",
				"target_session_id": task.FromSessionID,
				"prompt":            worker.ResultPrompt(task),
			},
			"next_action": "Deliver the exact result-review prompt to target_session_id with Codex send_message_to_thread. The task remains submitted until the direct delegator accepts it or requests a revision.",
		})
	case "ddk_accept_task_result":
		task, err := dataStore.AcceptTaskResult(sessionID, capability, stringArg(call.Arguments, "task_id"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"accepted": true, "task": task})
	case "ddk_request_task_revision":
		task, err := dataStore.RequestTaskRevision(sessionID, capability, stringArg(call.Arguments, "task_id"), stringArg(call.Arguments, "feedback"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{
			"revision_requested": true,
			"task":               task,
			"delivery": map[string]any{
				"transport":         "codex_app_send_message_to_thread",
				"target_session_id": task.ToSessionID,
				"prompt":            worker.RevisionPrompt(task),
			},
			"next_action": "Deliver the exact revision prompt to target_session_id with Codex send_message_to_thread so the assigned expert can continue.",
		})
	case "ddk_reject_task_result":
		task, err := dataStore.RejectTaskResult(sessionID, capability, stringArg(call.Arguments, "task_id"), stringArg(call.Arguments, "reason"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{"rejected": true, "task": task})
	case "ddk_fail_task":
		task, err := dataStore.FailTask(sessionID, capability, stringArg(call.Arguments, "task_id"), stringArg(call.Arguments, "reason"))
		if err != nil {
			return "", err
		}
		return encode(map[string]any{
			"failed": true,
			"task":   task,
			"delivery": map[string]any{
				"transport":         "codex_app_send_message_to_thread",
				"target_session_id": task.FromSessionID,
				"prompt":            worker.FailurePrompt(task),
			},
			"next_action": "Deliver the exact failure prompt to target_session_id with Codex send_message_to_thread so the direct delegator does not wait indefinitely.",
		})
	default:
		return "", fmt.Errorf("unknown tool %q", call.Name)
	}
}

func targetArg(args map[string]any) string {
	return stringArg(args, "target_session_id")
}

func stringArg(args map[string]any, name string) string {
	value, _ := args[name].(string)
	return value
}

func boolArg(args map[string]any, name string) bool {
	value, _ := args[name].(bool)
	return value
}

func intArg(args map[string]any, name string) int {
	value, _ := args[name].(float64)
	return int(value)
}

func stringSliceArg(args map[string]any, name string) []string {
	values, _ := args[name].([]any)
	result := make([]string, 0, len(values))
	for _, value := range values {
		if text, ok := value.(string); ok && text != "" {
			result = append(result, text)
		}
	}
	return result
}

func identityArgs(args map[string]any) (string, string, error) {
	sessionID, _ := args["session_id"].(string)
	capability, _ := args["capability"].(string)
	if sessionID == "" || capability == "" {
		return "", "", errors.New("session_id and capability are required")
	}
	return sessionID, capability, nil
}

func encode(value any) (string, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	return string(data), err
}

func tools() []tool {
	identity := map[string]any{
		"session_id": map[string]any{"type": "string", "description": "Current Codex session id supplied by the ddk SessionStart context."},
		"capability": map[string]any{"type": "string", "description": "Opaque session capability supplied by the ddk SessionStart context."},
	}
	identitySchema := func(extra map[string]any, required ...string) map[string]any {
		properties := map[string]any{}
		for key, value := range identity {
			properties[key] = value
		}
		for key, value := range extra {
			properties[key] = value
		}
		return map[string]any{"type": "object", "properties": properties, "required": append([]string{"session_id", "capability"}, required...), "additionalProperties": false}
	}
	profileSchema := map[string]any{
		"type":        "object",
		"description": "Detailed, evidence-based description of this persistent session's role and expertise in the current partition.",
		"properties": map[string]any{
			"display_name":        map[string]any{"type": "string"},
			"summary":             map[string]any{"type": "string"},
			"primary_role":        map[string]any{"type": "string"},
			"responsibilities":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"secondary_roles":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"out_of_scope":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"expertise":           map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			"projects":            map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			"collaboration_style": map[string]any{"type": "string"},
			"limitations":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
		"required": []string{"display_name", "summary", "primary_role"},
	}
	stringList := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	return []tool{
		{Name: "ddk_whoami", Description: "Return this session's authenticated identity and partition.", InputSchema: identitySchema(nil)},
		{Name: "ddk_list_peers", Description: "List only persistent Codex sessions in the caller's partition. Cross-partition sessions are never returned.", InputSchema: identitySchema(nil)},
		{Name: "ddk_get_profile", Description: "Read one peer's detailed expert profile, only when it belongs to the caller's partition.", InputSchema: identitySchema(map[string]any{"target_session_id": map[string]any{"type": "string"}}, "target_session_id")},
		{Name: "ddk_publish_profile", Description: "Accumulate verified expertise for this session. Read ddk_whoami first and synthesize the existing introduction with new work. Keep primary_role unchanged; structured facts are merged and deduplicated, previous revisions are retained in session.profile_history. Summary is caller-synthesized, not server-generated.", InputSchema: identitySchema(map[string]any{"profile": profileSchema}, "profile")},
		{Name: "ddk_delegate_task", Description: "Persist a task for one explicitly selected same-partition session and return an authenticated Codex App delivery packet. The caller must deliver it with send_message_to_thread and confirm or report delivery.", InputSchema: identitySchema(map[string]any{
			"target_session_id":   map[string]any{"type": "string"},
			"title":               map[string]any{"type": "string"},
			"objective":           map[string]any{"type": "string"},
			"context":             stringList,
			"expected_output":     map[string]any{"type": "string"},
			"acceptance_criteria": stringList,
			"parent_task_id":      map[string]any{"type": "string"},
			"allow_redelegation":  map[string]any{"type": "boolean", "default": false},
			"optional":            map[string]any{"type": "boolean", "default": false, "description": "Optional child results do not block submission of their parent task."},
			"max_depth":           map[string]any{"type": "integer", "minimum": 1, "maximum": 8, "default": 3},
			"max_revisions":       map[string]any{"type": "integer", "minimum": 1, "maximum": 10, "default": 3},
		}, "target_session_id", "title", "objective")},
		{Name: "ddk_confirm_delivery", Description: "After Codex App accepts the delivery packet, mark the sender's queued task as running. This operation is idempotent.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}}, "task_id")},
		{Name: "ddk_report_delivery_failure", Description: "If Codex App rejects a queued delivery packet, let the authenticated sender mark the task failed with the transport reason.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}, "reason": map[string]any{"type": "string"}}, "task_id", "reason")},
		{Name: "ddk_inbox", Description: "List tasks assigned to the current session inside its partition.", InputSchema: identitySchema(map[string]any{"include_finished": map[string]any{"type": "boolean", "default": false}})},
		{Name: "ddk_outbox", Description: "List tasks sent by the current session, including completed results unless active_only is set.", InputSchema: identitySchema(map[string]any{"active_only": map[string]any{"type": "boolean", "default": false}})},
		{Name: "ddk_task_status", Description: "Read a delegated task when the caller is its sender or recipient.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}}, "task_id")},
		{Name: "ddk_submit_task_result", Description: "Submit a self-contained result to the direct delegator for review. Required child tasks must already be accepted. Returns an exact result-review delivery packet that wakes the delegator.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}, "result": map[string]any{"type": "string"}}, "task_id", "result")},
		{Name: "ddk_accept_task_result", Description: "Accept a submitted result after the direct delegator verifies it against the task's acceptance criteria.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}}, "task_id")},
		{Name: "ddk_request_task_revision", Description: "Reject a submitted result with concrete review feedback and return an exact revision delivery packet for the assigned expert.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}, "feedback": map[string]any{"type": "string"}}, "task_id", "feedback")},
		{Name: "ddk_reject_task_result", Description: "Terminate a submitted result as failed when it cannot be accepted or usefully revised. The direct delegator must provide a concrete reason.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}, "reason": map[string]any{"type": "string"}}, "task_id", "reason")},
		{Name: "ddk_complete_task", Description: "Deprecated compatibility alias for ddk_submit_task_result. It submits for review and does not mark the task accepted.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}, "result": map[string]any{"type": "string"}}, "task_id", "result")},
		{Name: "ddk_fail_task", Description: "Mark an assigned task failed with a concrete reason and return an exact failure delivery packet that wakes the direct delegator.", InputSchema: identitySchema(map[string]any{"task_id": map[string]any{"type": "string"}, "reason": map[string]any{"type": "string"}}, "task_id", "reason")},
	}
}
