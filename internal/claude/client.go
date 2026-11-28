package claude

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Session struct {
	ID        string
	Title     string
	Preview   string
	CWD       string
	GitBranch string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type indexFile struct {
	Entries []indexEntry `json:"entries"`
}

type indexEntry struct {
	SessionID   string `json:"sessionId"`
	FirstPrompt string `json:"firstPrompt"`
	Summary     string `json:"summary"`
	Created     string `json:"created"`
	Modified    string `json:"modified"`
	ProjectPath string `json:"projectPath"`
	GitBranch   string `json:"gitBranch"`
	IsSidechain bool   `json:"isSidechain"`
}

func FindBinary() (string, error) {
	if value := os.Getenv("DDK_CLAUDE_BIN"); value != "" {
		return value, nil
	}
	path, err := exec.LookPath("claude")
	if err != nil {
		return "", errors.New("Claude Code CLI not found in PATH")
	}
	return path, nil
}

func NewSessionID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	data[6] = (data[6] & 0x0f) | 0x40
	data[8] = (data[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(data)
	return fmt.Sprintf("%s-%s-%s-%s-%s", encoded[0:8], encoded[8:12], encoded[12:16], encoded[16:20], encoded[20:32]), nil
}

func LaunchNew(sessionID, name, cwd, prompt string, stdin io.Reader, stdout, stderr io.Writer) error {
	args := []string{"--session-id", sessionID, "--name", name}
	if prompt != "" {
		args = append(args, prompt)
	}
	return launch(cwd, args, stdin, stdout, stderr)
}

func LaunchResume(sessionID, name, cwd, prompt string, stdin io.Reader, stdout, stderr io.Writer) error {
	args := []string{"--resume", sessionID, "--name", name}
	if prompt != "" {
		args = append(args, prompt)
	}
	return launch(cwd, args, stdin, stdout, stderr)
}

func LaunchFork(sourceID, newID, name, cwd, prompt string, stdin io.Reader, stdout, stderr io.Writer) error {
	args := []string{"--resume", sourceID, "--fork-session", "--session-id", newID, "--name", name}
	if prompt != "" {
		args = append(args, prompt)
	}
	return launch(cwd, args, stdin, stdout, stderr)
}

func launch(cwd string, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	path, err := FindBinary()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = cwd
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("Claude Code exited with status %d", exitErr.ExitCode())
		}
		return fmt.Errorf("launch Claude Code: %w", err)
	}
	return nil
}

func Version() (string, error) {
	path, err := FindBinary()
	if err != nil {
		return "", err
	}
	data, err := exec.Command(path, "--version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("claude --version: %s", strings.TrimSpace(string(data)))
	}
	return strings.TrimSpace(string(data)), nil
}

func ListSessions() ([]Session, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", "sessions-index.json"))
	if err != nil {
		return nil, err
	}
	byID := map[string]Session{}
	for _, path := range paths {
		sessions, readErr := parseIndex(path)
		if readErr != nil {
			continue
		}
		for _, session := range sessions {
			current, exists := byID[session.ID]
			if !exists || session.UpdatedAt.After(current.UpdatedAt) {
				byID[session.ID] = session
			}
		}
	}
	result := make([]Session, 0, len(byID))
	for _, session := range byID {
		result = append(result, session)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result, nil
}

func parseIndex(path string) ([]Session, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var index indexFile
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, err
	}
	var sessions []Session
	for _, entry := range index.Entries {
		if entry.SessionID == "" || entry.IsSidechain {
			continue
		}
		created, _ := time.Parse(time.RFC3339Nano, entry.Created)
		updated, _ := time.Parse(time.RFC3339Nano, entry.Modified)
		title := strings.TrimSpace(entry.Summary)
		if title == "" {
			title = strings.TrimSpace(entry.FirstPrompt)
		}
		sessions = append(sessions, Session{ID: entry.SessionID, Title: title, Preview: entry.FirstPrompt, CWD: entry.ProjectPath, GitBranch: entry.GitBranch, CreatedAt: created, UpdatedAt: updated})
	}
	return sessions, nil
}
