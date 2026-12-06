package hook

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/qdxiao/ddk/internal/mesh"
	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
)

type SessionEvent struct {
	SessionID      string `json:"session_id"`
	CWD            string `json:"cwd"`
	Model          string `json:"model"`
	PermissionMode string `json:"permission_mode"`
	Source         string `json:"source"`
}

type sessionStartOutput struct {
	HookSpecificOutput struct {
		HookEventName     string `json:"hookEventName"`
		AdditionalContext string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

func SessionStart(in io.Reader, out io.Writer, dataStore *store.Store) error {
	return sessionStart(in, out, dataStore, mesh.ResolveCodexAppPartition)
}

func sessionStart(in io.Reader, out io.Writer, dataStore *store.Store, resolve func(string) (model.Partition, error)) error {
	var event SessionEvent
	if err := json.NewDecoder(in).Decode(&event); err != nil {
		return fmt.Errorf("decode SessionStart event: %w", err)
	}
	partition, err := resolve(event.SessionID)
	if err != nil {
		return fmt.Errorf("resolve partition: %w", err)
	}
	token, err := dataStore.RegisterMeshSession(model.MeshSession{
		SessionID: event.SessionID, PartitionID: partition.ID, CWD: event.CWD,
		Model: event.Model, PermissionMode: event.PermissionMode, Status: "active",
	}, partition)
	if err != nil {
		return fmt.Errorf("register mesh session: %w", err)
	}
	_, _ = dataStore.RecordSessionEvent(event.SessionID, model.Event{Type: "session.started", Phase: "session", Status: "active", SafeMetadata: map[string]any{"source": event.Source}})

	var response sessionStartOutput
	response.HookSpecificOutput.HookEventName = "SessionStart"
	response.HookSpecificOutput.AdditionalContext = fmt.Sprintf(
		"You are registered with the local ddk Session Mesh as session %s in partition %s (%s). "+
			"Partition boundaries are mandatory: never attempt to discover or communicate with sessions outside this partition. "+
			"For ddk MCP tools, use session_id=%s and capability=%s. "+
			"After you have genuinely familiarized yourself with this project, publish a detailed, evidence-based expert profile with ddk_publish_profile. "+
			"Before updating, read your existing profile with ddk_whoami; preserve your primary role and cumulatively synthesize earlier knowledge with this task's verified contributions. Never replace your expertise with only the latest task. "+
			"For a complex task, keep doing the portions you understand, delegate bounded portions that need another expert, and review every direct child result. "+
			"A required delegated task is not complete when submitted: do not give a final integrated answer until you have accepted it, and request a revision with concrete feedback when it is inadequate. "+
			"Do not claim expertise that is not supported by inspected code, completed work, or verification.",
		event.SessionID, partition.ID, partition.Name, event.SessionID, token,
	)
	return json.NewEncoder(out).Encode(response)
}
