package codex

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type Client struct {
	path    string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	scanner *bufio.Scanner
	nextID  int64
	logs    *lockedBuffer
}

type lockedBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

type rpcResponse struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type Thread struct {
	Section      *Section `json:"section"`
	SectionKnown bool     `json:"-"`
	ID           string   `json:"id"`
	SessionID    string   `json:"sessionId"`
	Name         string   `json:"name"`
	Preview      string   `json:"preview"`
	CWD          string   `json:"cwd"`
	Ephemeral    bool     `json:"ephemeral"`
	IsPinned     bool     `json:"isPinned"`
	CreatedAt    int64    `json:"createdAt"`
	UpdatedAt    int64    `json:"updatedAt"`
	LastActiveAt int64    `json:"lastActiveAt"`
	Status       struct {
		Type        string   `json:"type"`
		ActiveFlags []string `json:"activeFlags"`
	} `json:"status"`
}

type Section struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Presence matters: explicit null means private; an absent field means the
// older server needs desktop-state compatibility lookup.
func (t *Thread) UnmarshalJSON(data []byte) error {
	type wire Thread
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*t = Thread(decoded)
	_, t.SectionKnown = fields["section"]
	return nil
}

func (c *Client) ReadThread(id string) (Thread, error) {
	var result struct {
		Thread Thread `json:"thread"`
	}
	err := c.call("thread/read", map[string]any{"threadId": id, "includeTurns": false}, &result)
	return result.Thread, err
}

func FindBinary() (string, error) {
	if value := os.Getenv("DDK_CODEX_BIN"); value != "" {
		return value, nil
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		return "", errors.New("codex CLI not found in PATH")
	}
	return path, nil
}

func Start(stderr io.Writer) (*Client, error) {
	path, err := FindBinary()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, "app-server", "--listen", "stdio://")
	logs := &lockedBuffer{}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, err
	}
	cmd.Stderr = logs
	if os.Getenv("DDK_DEBUG") != "" {
		cmd.Stderr = io.MultiWriter(stderr, logs)
	}
	if err := cmd.Start(); err != nil {
		stdin.Close()
		return nil, fmt.Errorf("start codex app-server: %w", err)
	}
	client := &Client{path: path, cmd: cmd, stdin: stdin, scanner: bufio.NewScanner(stdout), nextID: 1, logs: logs}
	client.scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var initialized json.RawMessage
	if err := client.call("initialize", map[string]any{
		"clientInfo":   map[string]any{"name": "ddk", "title": "ddk", "version": "0.6.0"},
		"capabilities": map[string]any{"experimentalApi": true},
	}, &initialized); err != nil {
		client.Close()
		if details := strings.TrimSpace(logs.String()); details != "" {
			return nil, fmt.Errorf("initialize app-server: %w (%s)", err, details)
		}
		return nil, fmt.Errorf("initialize app-server: %w", err)
	}
	if err := client.notify("initialized", map[string]any{}); err != nil {
		client.Close()
		return nil, err
	}
	return client, nil
}

func (c *Client) Close() error {
	if c.stdin != nil {
		_ = c.stdin.Close()
		c.stdin = nil
	}
	if c.cmd == nil {
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- c.cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil && c.cmd.ProcessState != nil && !c.cmd.ProcessState.Success() {
			return nil
		}
		return nil
	case <-time.After(2 * time.Second):
		_ = c.cmd.Process.Kill()
		<-done
		return nil
	}
}

func (c *Client) CreateThread(cwd, name string) (Thread, error) {
	var response struct {
		Thread Thread `json:"thread"`
	}
	params := map[string]any{"cwd": cwd, "serviceName": "ddk", "ephemeral": false}
	if err := c.call("thread/start", params, &response); err != nil {
		return Thread{}, err
	}
	if response.Thread.ID == "" {
		return Thread{}, errors.New("app-server returned an empty thread id")
	}
	if name != "" {
		if err := c.SetName(response.Thread.ID, name); err != nil {
			return Thread{}, fmt.Errorf("thread created as %s, but setting its name failed: %w", response.Thread.ID, err)
		}
		response.Thread.Name = name
	}
	return response.Thread, nil
}

func (c *Client) SetName(threadID, name string) error {
	var response json.RawMessage
	return c.call("thread/name/set", map[string]any{"threadId": threadID, "name": name}, &response)
}

func (c *Client) SetPinned(threadID string, pinned bool) error {
	var response json.RawMessage
	return c.call("thread/metadata/update", map[string]any{"threadId": threadID, "isPinned": pinned}, &response)
}

func (c *Client) ForkThread(threadID, name string) (Thread, error) {
	var response struct {
		Thread Thread `json:"thread"`
	}
	if err := c.call("thread/fork", map[string]any{"threadId": threadID}, &response); err != nil {
		return Thread{}, err
	}
	if response.Thread.ID == "" {
		return Thread{}, errors.New("app-server returned an empty forked thread id")
	}
	if name != "" {
		if err := c.SetName(response.Thread.ID, name); err != nil {
			return Thread{}, fmt.Errorf("thread forked as %s, but setting its name failed: %w", response.Thread.ID, err)
		}
		response.Thread.Name = name
	}
	return response.Thread, nil
}

func (c *Client) ListThreads(archived bool) ([]Thread, error) {
	var all []Thread
	var cursor any
	for {
		params := map[string]any{
			"limit":         100,
			"archived":      archived,
			"cursor":        cursor,
			"sortKey":       "updated_at",
			"sortDirection": "desc",
			"sourceKinds":   []string{"cli", "vscode", "appServer"},
		}
		var response struct {
			Data       []Thread `json:"data"`
			NextCursor *string  `json:"nextCursor"`
		}
		if err := c.call("thread/list", params, &response); err != nil {
			return nil, err
		}
		all = append(all, response.Data...)
		if response.NextCursor == nil || *response.NextCursor == "" {
			break
		}
		cursor = *response.NextCursor
	}
	return all, nil
}

func (c *Client) ResumeThread(threadID string) error {
	var response struct {
		Thread Thread `json:"thread"`
	}
	if err := c.call("thread/resume", map[string]any{"threadId": threadID}, &response); err != nil {
		return err
	}
	if response.Thread.ID == "" {
		return errors.New("app-server returned an empty resumed thread id")
	}
	return nil
}

// RunTurn starts a conservative, non-interactive turn and waits for its
// terminal notification. Destructive operations that require approval are
// denied rather than silently approved by the background worker.
func (c *Client) RunTurn(threadID, prompt string) error {
	var started struct {
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	if err := c.call("turn/start", map[string]any{
		"threadId":       threadID,
		"input":          []map[string]any{{"type": "text", "text": prompt}},
		"approvalPolicy": "never",
	}, &started); err != nil {
		return err
	}
	if started.Turn.ID == "" {
		return errors.New("app-server returned an empty turn id")
	}
	for c.scanner.Scan() {
		var event struct {
			Method string `json:"method"`
			Params struct {
				Turn struct {
					ID     string `json:"id"`
					Status string `json:"status"`
					Error  *struct {
						Message string `json:"message"`
					} `json:"error"`
				} `json:"turn"`
			} `json:"params"`
		}
		if json.Unmarshal(c.scanner.Bytes(), &event) != nil || event.Method != "turn/completed" || event.Params.Turn.ID != started.Turn.ID {
			continue
		}
		if event.Params.Turn.Status == "completed" {
			return nil
		}
		if event.Params.Turn.Error != nil && event.Params.Turn.Error.Message != "" {
			return fmt.Errorf("delegated turn %s: %s", event.Params.Turn.Status, event.Params.Turn.Error.Message)
		}
		return fmt.Errorf("delegated turn ended with status %s", event.Params.Turn.Status)
	}
	if err := c.scanner.Err(); err != nil {
		return fmt.Errorf("read delegated turn events: %w", err)
	}
	return errors.New("app-server closed before delegated turn completed")
}

func (c *Client) call(method string, params any, result any) error {
	id := c.nextID
	c.nextID++
	if err := c.write(map[string]any{"method": method, "id": id, "params": params}); err != nil {
		return err
	}
	for c.scanner.Scan() {
		line := c.scanner.Bytes()
		var envelope struct {
			ID *int64 `json:"id"`
		}
		if json.Unmarshal(line, &envelope) != nil || envelope.ID == nil || *envelope.ID != id {
			continue
		}
		var response rpcResponse
		if err := json.Unmarshal(line, &response); err != nil {
			return fmt.Errorf("decode app-server response: %w", err)
		}
		if response.Error != nil {
			return fmt.Errorf("app-server error %d: %s", response.Error.Code, response.Error.Message)
		}
		if result != nil && len(response.Result) > 0 && string(response.Result) != "null" {
			if err := json.Unmarshal(response.Result, result); err != nil {
				return fmt.Errorf("decode %s result: %w", method, err)
			}
		}
		return nil
	}
	if err := c.scanner.Err(); err != nil {
		return fmt.Errorf("read app-server response: %w", err)
	}
	return errors.New("app-server closed before responding")
}

func (c *Client) notify(method string, params any) error {
	return c.write(map[string]any{"method": method, "params": params})
}

func (c *Client) write(message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if _, err := c.stdin.Write(data); err != nil {
		return fmt.Errorf("write app-server request: %w", err)
	}
	return nil
}

func Launch(threadID, cwd, prompt string, stdin io.Reader, stdout, stderr io.Writer) error {
	path, err := FindBinary()
	if err != nil {
		return err
	}
	args := []string{"resume"}
	if cwd != "" {
		args = append(args, "-C", cwd)
	}
	args = append(args, threadID)
	if prompt != "" {
		args = append(args, prompt)
	}
	cmd := exec.Command(path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("codex exited with status %d", exitErr.ExitCode())
		}
		return fmt.Errorf("launch codex: %w", err)
	}
	return nil
}

func RunCommand(name string, args ...string) ([]byte, error) {
	path, err := FindBinary()
	if err != nil {
		return nil, err
	}
	commandArgs := append([]string{name}, args...)
	cmd := exec.Command(path, commandArgs...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return output, fmt.Errorf("codex %s failed: %s", name, strings.TrimSpace(string(output)))
	}
	return output, nil
}
