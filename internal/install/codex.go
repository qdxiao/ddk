package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	ddkplugin "github.com/qdxiao/ddk/plugins/ddk-session-mesh"
)

const (
	MarketplaceName = "ddk-local"
	PluginName      = "ddk-session-mesh"
	LaunchLabel     = "com.ddk.session-mesh"
)

type Result struct {
	MarketplaceRoot string
	PluginDir       string
	LaunchAgent     string
	Executable      string
	Warning         string
}

type commandRunner func(name string, args ...string) ([]byte, error)

func Codex(executable, baseDir, launchAgentsDir string) (Result, error) {
	codexBinary, err := exec.LookPath("codex")
	if err != nil {
		return Result{}, errors.New("codex CLI not found in PATH")
	}
	return codex(executable, baseDir, launchAgentsDir, codexBinary, daemonSearchPath(codexBinary), runCommand)
}

func codex(executable, baseDir, launchAgentsDir, codexBinary, searchPath string, run commandRunner) (Result, error) {
	if runtime.GOOS != "darwin" && launchAgentsDir == "" {
		return Result{}, errors.New("automatic background startup is currently supported on macOS")
	}
	if executable == "" {
		return Result{}, errors.New("ddk executable path is required")
	}
	executable, err := filepath.Abs(executable)
	if err != nil {
		return Result{}, err
	}
	if baseDir == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return Result{}, err
		}
		baseDir = filepath.Join(configDir, "ddk", "codex")
	}
	if launchAgentsDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Result{}, err
		}
		launchAgentsDir = filepath.Join(home, "Library", "LaunchAgents")
	}
	managedExecutable := filepath.Join(baseDir, "bin", "ddk")
	if err := installExecutable(executable, managedExecutable); err != nil {
		return Result{}, fmt.Errorf("install managed ddk executable: %w", err)
	}
	marketplaceRoot := filepath.Join(baseDir, "marketplace")
	pluginDir := filepath.Join(marketplaceRoot, "plugins", PluginName)
	if err := writePlugin(pluginDir, managedExecutable); err != nil {
		return Result{}, err
	}
	if err := writeMarketplace(marketplaceRoot); err != nil {
		return Result{}, err
	}

	if output, err := run(codexBinary, "plugin", "marketplace", "add", marketplaceRoot); err != nil && !alreadyConfigured(output) {
		return Result{}, commandError("add ddk marketplace", output, err)
	}
	// Removing an absent plugin is harmless and makes upgrades deterministic.
	_, _ = run(codexBinary, "plugin", "remove", PluginName)
	if output, err := run(codexBinary, "plugin", "add", PluginName+"@"+MarketplaceName); err != nil {
		return Result{}, commandError("install ddk plugin", output, err)
	}

	launchAgent := filepath.Join(launchAgentsDir, LaunchLabel+".plist")
	if err := writeLaunchAgent(launchAgent, managedExecutable, codexBinary, searchPath, baseDir); err != nil {
		return Result{}, err
	}
	uid := fmt.Sprintf("gui/%d", os.Getuid())
	_, _ = run("launchctl", "bootout", uid, launchAgent)
	var warning string
	if output, err := run("launchctl", "bootstrap", uid, launchAgent); err != nil {
		// A previously loaded KeepAlive agent can survive a restricted or failed
		// bootout. If launchd still reports it as loaded, the monitor remains
		// available and kickstart below is the best-effort upgrade path.
		if _, printErr := run("launchctl", "print", uid+"/"+LaunchLabel); printErr != nil {
			warning = commandError("start ddk background monitor", output, err).Error()
		}
	}
	if warning == "" {
		_, _ = run("launchctl", "kickstart", "-k", uid+"/"+LaunchLabel)
	}
	return Result{MarketplaceRoot: marketplaceRoot, PluginDir: pluginDir, LaunchAgent: launchAgent, Executable: managedExecutable, Warning: warning}, nil
}

func installExecutable(source, destination string) error {
	sourceInfo, err := os.Stat(source)
	if err != nil {
		return err
	}
	if destinationInfo, statErr := os.Stat(destination); statErr == nil && os.SameFile(sourceInfo, destinationInfo) {
		return os.Chmod(destination, 0o755)
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".ddk-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := io.Copy(temporary, input); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Chmod(0o755); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, destination)
}

func writePlugin(destination, executable string) error {
	return fs.WalkDir(ddkplugin.Files, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == "." || strings.HasSuffix(path, ".go") {
			return nil
		}
		target := filepath.Join(destination, filepath.FromSlash(path))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := ddkplugin.Files.ReadFile(path)
		if err != nil {
			return err
		}
		if path == ".mcp.json" {
			payload := map[string]any{"mcpServers": map[string]any{"ddk": map[string]any{"command": executable, "args": []string{"mcp-server"}}}}
			data, err = json.MarshalIndent(payload, "", "  ")
			if err != nil {
				return err
			}
			data = append(data, '\n')
		}
		if path == "hooks/hooks.json" {
			data, err = rewriteHookExecutable(data, executable)
			if err != nil {
				return fmt.Errorf("rewrite plugin hook executable: %w", err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func rewriteHookExecutable(data []byte, executable string) ([]byte, error) {
	var payload any
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	replaced := rewriteHookCommands(payload, executable)
	if replaced == 0 {
		return nil, errors.New("ddk SessionStart command not found")
	}
	result, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(result, '\n'), nil
}

func rewriteHookCommands(value any, executable string) int {
	switch current := value.(type) {
	case map[string]any:
		replaced := 0
		if command, ok := current["command"].(string); ok {
			switch command {
			case "ddk hook session-start":
				current["command"] = shellQuote(executable) + " hook session-start"
				replaced++
			case "ddk hook lifecycle":
				current["command"] = shellQuote(executable) + " hook lifecycle"
				replaced++
			}
		}
		for _, child := range current {
			replaced += rewriteHookCommands(child, executable)
		}
		return replaced
	case []any:
		replaced := 0
		for _, child := range current {
			replaced += rewriteHookCommands(child, executable)
		}
		return replaced
	default:
		return 0
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func writeMarketplace(root string) error {
	payload := map[string]any{
		"name":      MarketplaceName,
		"interface": map[string]any{"displayName": "ddk local"},
		"plugins": []any{map[string]any{
			"name":     PluginName,
			"source":   map[string]any{"source": "local", "path": "./plugins/" + PluginName},
			"policy":   map[string]any{"installation": "AVAILABLE", "authentication": "ON_INSTALL"},
			"category": "Productivity",
		}},
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, ".agents", "plugins", "marketplace.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func writeLaunchAgent(path, executable, codexBinary, searchPath, baseDir string) error {
	logDir := filepath.Join(baseDir, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return err
	}
	quote := func(value string) string {
		replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;")
		return replacer.Replace(value)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>` + LaunchLabel + `</string>
<key>ProgramArguments</key><array><string>` + quote(executable) + `</string><string>daemon</string></array>
<key>EnvironmentVariables</key><dict>
<key>DDK_CODEX_BIN</key><string>` + quote(codexBinary) + `</string>
<key>PATH</key><string>` + quote(searchPath) + `</string>
</dict>
<key>RunAtLoad</key><true/><key>KeepAlive</key><true/>
<key>StandardOutPath</key><string>` + quote(filepath.Join(logDir, "daemon.log")) + `</string>
<key>StandardErrorPath</key><string>` + quote(filepath.Join(logDir, "daemon.error.log")) + `</string>
</dict></plist>
`
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(plist), 0o644)
}

// daemonSearchPath captures the installer shell's executable search path for
// launchd. GUI agents otherwise receive only /usr/bin:/bin:/usr/sbin:/sbin,
// which breaks npm/pnpm-installed Codex launchers that invoke `node`.
func daemonSearchPath(codexBinary string) string {
	candidates := []string{filepath.Dir(codexBinary)}
	if nodeBinary, err := exec.LookPath("node"); err == nil {
		candidates = append(candidates, filepath.Dir(nodeBinary))
	}
	candidates = append(candidates, filepath.SplitList(os.Getenv("PATH"))...)
	candidates = append(candidates, "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin")

	seen := make(map[string]bool)
	result := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		candidate = filepath.Clean(strings.TrimSpace(candidate))
		if candidate == "." || !filepath.IsAbs(candidate) || seen[candidate] {
			continue
		}
		seen[candidate] = true
		result = append(result, candidate)
	}
	return strings.Join(result, string(os.PathListSeparator))
}

func alreadyConfigured(output []byte) bool {
	text := strings.ToLower(string(output))
	return strings.Contains(text, "already") || strings.Contains(text, "exists")
}

func commandError(action string, output []byte, err error) error {
	if text := strings.TrimSpace(string(output)); text != "" {
		return fmt.Errorf("%s: %w: %s", action, err, text)
	}
	return fmt.Errorf("%s: %w", action, err)
}

func runCommand(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}
