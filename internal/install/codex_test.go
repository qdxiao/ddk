package install

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexWritesSelfContainedPluginAndLaunchAgent(t *testing.T) {
	base := filepath.Join(t.TempDir(), "config")
	launch := filepath.Join(t.TempDir(), "LaunchAgents")
	sourceExecutable := filepath.Join(t.TempDir(), "ddk")
	if err := os.WriteFile(sourceExecutable, []byte("test-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	runner := func(name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		return nil, nil
	}
	result, err := codex(sourceExecutable, base, launch, "/opt/codex/bin/codex", "/opt/node/bin:/usr/bin:/bin", runner)
	if err != nil {
		t.Fatal(err)
	}
	mcp, err := os.ReadFile(filepath.Join(result.PluginDir, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mcp), result.Executable) {
		t.Fatalf("mcp config does not use managed ddk path: %s", mcp)
	}
	hook, err := os.ReadFile(filepath.Join(result.PluginDir, "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	expectedHookCommand := shellQuote(result.Executable) + " hook session-start"
	if !strings.Contains(string(hook), expectedHookCommand) {
		t.Fatalf("hook config does not use managed ddk path: %s", hook)
	}
	if strings.Contains(string(hook), `"command": "ddk hook session-start"`) {
		t.Fatalf("hook config still depends on PATH: %s", hook)
	}
	installed, err := os.ReadFile(result.Executable)
	if err != nil || string(installed) != "test-binary" {
		t.Fatalf("managed executable = %q, %v", installed, err)
	}
	plist, err := os.ReadFile(result.LaunchAgent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plist), "<string>daemon</string>") {
		t.Fatalf("launch agent = %s", plist)
	}
	if !strings.Contains(string(plist), result.Executable) {
		t.Fatalf("launch agent does not use managed executable: %s", plist)
	}
	if !strings.Contains(string(plist), "<key>PATH</key><string>/opt/node/bin:/usr/bin:/bin</string>") {
		t.Fatalf("launch agent does not preserve executable PATH: %s", plist)
	}
	if len(calls) < 4 {
		t.Fatalf("expected plugin and launchctl commands, got %#v", calls)
	}
}

func TestCodexAcceptsAlreadyLoadedLaunchAgentWhenBootstrapFails(t *testing.T) {
	base := filepath.Join(t.TempDir(), "config")
	launch := filepath.Join(t.TempDir(), "LaunchAgents")
	sourceExecutable := filepath.Join(t.TempDir(), "ddk")
	if err := os.WriteFile(sourceExecutable, []byte("test-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	runner := func(name string, args ...string) ([]byte, error) {
		if name == "launchctl" && len(args) > 0 && args[0] == "bootstrap" {
			return []byte("service already loaded"), errors.New("exit status 5")
		}
		return nil, nil
	}
	if _, err := codex(sourceExecutable, base, launch, "/opt/codex/bin/codex", "/usr/bin:/bin", runner); err != nil {
		t.Fatalf("existing loaded agent should keep installation successful: %v", err)
	}
}

func TestCodexReturnsWarningWhenSandboxCannotReloadLaunchAgent(t *testing.T) {
	base := filepath.Join(t.TempDir(), "config")
	launch := filepath.Join(t.TempDir(), "LaunchAgents")
	sourceExecutable := filepath.Join(t.TempDir(), "ddk")
	if err := os.WriteFile(sourceExecutable, []byte("test-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	runner := func(name string, args ...string) ([]byte, error) {
		if name == "launchctl" && len(args) > 0 && (args[0] == "bootstrap" || args[0] == "print") {
			return []byte("Caller not allowed"), errors.New("exit status 5")
		}
		return nil, nil
	}
	result, err := codex(sourceExecutable, base, launch, "/opt/codex/bin/codex", "/usr/bin:/bin", runner)
	if err != nil {
		t.Fatalf("plugin and binary installation should still succeed: %v", err)
	}
	if !strings.Contains(result.Warning, "Caller not allowed") {
		t.Fatalf("warning = %q", result.Warning)
	}
	if data, readErr := os.ReadFile(result.Executable); readErr != nil || string(data) != "test-binary" {
		t.Fatalf("managed binary was not installed: %q, %v", data, readErr)
	}
}

func TestRewriteHookExecutableQuotesSpacesAndApostrophes(t *testing.T) {
	input := []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"ddk hook session-start"}]}]}}`)
	executable := "/tmp/DDK user's bin/ddk"
	result, err := rewriteHookExecutable(input, executable)
	if err != nil {
		t.Fatal(err)
	}
	want := `'` + `/tmp/DDK user'"'"'s bin/ddk` + `' hook session-start`
	var payload struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(result, &payload); err != nil {
		t.Fatal(err)
	}
	got := payload.Hooks["SessionStart"][0].Hooks[0].Command
	if got != want {
		t.Fatalf("rewritten command = %q, want %q", got, want)
	}
}

func TestDaemonSearchPathIncludesCodexAndNodeDirectories(t *testing.T) {
	path := daemonSearchPath("/opt/codex/bin/codex")
	if !strings.Contains(path, "/opt/codex/bin") {
		t.Fatalf("path does not contain codex directory: %s", path)
	}
	if !strings.Contains(path, "/usr/bin") || !strings.Contains(path, "/bin") {
		t.Fatalf("path does not contain system directories: %s", path)
	}
}
