package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
)

type LifecycleEvent struct {
	SessionID     string `json:"session_id"`
	HookEventName string `json:"hook_event_name"`
	ToolName      string `json:"tool_name"`
	ToolUseID     string `json:"tool_use_id"`
	TurnID        string `json:"turn_id"`
	Reason        string `json:"reason"`
}

func Lifecycle(in io.Reader, out io.Writer, dataStore *store.Store) error {
	var input LifecycleEvent
	if err := json.NewDecoder(in).Decode(&input); err != nil {
		return fmt.Errorf("decode lifecycle hook event: %w", err)
	}
	eventType, phase, status := lifecycleType(input.HookEventName)
	if eventType != "" && strings.TrimSpace(input.SessionID) != "" {
		metadata := map[string]any{}
		if input.ToolName != "" {
			metadata["tool_name"] = input.ToolName
		}
		if input.ToolUseID != "" {
			metadata["tool_use_id"] = input.ToolUseID
		}
		if input.TurnID != "" {
			metadata["turn_id"] = input.TurnID
		}
		if _, err := dataStore.RecordSessionEvent(input.SessionID, model.Event{
			Type: eventType, Phase: phase, Status: status, SafeMetadata: metadata,
		}); err != nil && !strings.Contains(err.Error(), "is not registered with ddk") {
			return err
		}
	}
	// Every configured event accepts an empty JSON result. Stop in particular
	// requires JSON rather than plain stdout when exiting successfully.
	return json.NewEncoder(out).Encode(map[string]any{})
}

func lifecycleType(name string) (eventType, phase, status string) {
	switch name {
	case "UserPromptSubmit":
		return "turn.started", "turn", "running"
	case "PreToolUse":
		return "tool.started", "tool", "running"
	case "PostToolUse":
		return "tool.completed", "tool", "completed"
	case "PermissionRequest":
		return "approval.required", "approval", "waiting_approval"
	case "Stop":
		return "turn.completed", "turn", "completed"
	case "Interrupt":
		return "turn.interrupted", "turn", "interrupted"
	case "SessionEnd":
		return "session.ended", "session", "offline"
	default:
		return "", "", ""
	}
}
