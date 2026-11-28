package hook

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qdxiao/ddk/internal/store"
)

func TestSessionStartRegistersAndReturnsContext(t *testing.T) {
	root := t.TempDir()
	t.Setenv("CODEX_HOME", root)
	s := store.New(filepath.Join(root, "data.json"))
	input := `{"session_id":"thr_1","cwd":` + quoted(root) + `,"model":"test","permission_mode":"default"}`
	var out bytes.Buffer
	if err := SessionStart(strings.NewReader(input), &out, s); err != nil {
		t.Fatal(err)
	}
	var response sessionStartOutput
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	context := response.HookSpecificOutput.AdditionalContext
	if !strings.Contains(context, "thr_1") || !strings.Contains(context, "capability=") || !strings.Contains(context, "partition") {
		t.Fatalf("context = %s", context)
	}
}

func quoted(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}
