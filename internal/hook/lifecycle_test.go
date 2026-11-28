package hook

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qdxiao/ddk/internal/eventlog"
	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
)

func TestLifecycleStoresOnlySafeMetadata(t *testing.T) {
	s := store.New(filepath.Join(t.TempDir(), "sessions.json"))
	_, err := s.RegisterMeshSession(model.MeshSession{SessionID: "thr", PartitionID: "part"}, model.Partition{ID: "part", Name: "Project"})
	if err != nil {
		t.Fatal(err)
	}
	input := `{"session_id":"thr","hook_event_name":"PreToolUse","turn_id":"turn_1","tool_name":"Bash","tool_use_id":"tool_1","tool_input":{"command":"secret"}}`
	var out bytes.Buffer
	if err := Lifecycle(strings.NewReader(input), &out, s); err != nil {
		t.Fatal(err)
	}
	events, err := s.Events(eventlog.Query{SessionID: "thr"})
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.Type != "tool.started" || last.SafeMetadata["tool_name"] != "Bash" {
		t.Fatalf("event = %#v", last)
	}
	metadata, _ := json.Marshal(last.SafeMetadata)
	if strings.Contains(string(metadata), "secret") {
		t.Fatal("lifecycle event leaked tool input")
	}
}
