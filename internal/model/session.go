package model

import (
	"encoding/json"
	"time"
)

type Session struct {
	Provider       string    `json:"provider"`
	SessionID      string    `json:"session_id"`
	Started        bool      `json:"started,omitempty"`
	Title          string    `json:"title"`
	Description    string    `json:"description,omitempty"`
	Priority       string    `json:"priority"`
	Tags           []string  `json:"tags,omitempty"`
	CWD            string    `json:"cwd,omitempty"`
	Status         string    `json:"status"`
	WorkflowStatus string    `json:"workflow_status,omitempty"`
	Favorite       bool      `json:"favorite,omitempty"`
	Project        string    `json:"project,omitempty"`
	RepoRoot       string    `json:"repo_root,omitempty"`
	GitBranch      string    `json:"git_branch,omitempty"`
	ForkedFrom     string    `json:"forked_from,omitempty"`
	CodexName      string    `json:"codex_name,omitempty"`
	CodexPreview   string    `json:"codex_preview,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	LastOpenedAt   time.Time `json:"last_opened_at,omitempty"`
	LastSyncedAt   time.Time `json:"last_synced_at,omitempty"`
}

func Normalize(session *Session) {
	if session.Provider == "" {
		session.Provider = "codex"
	}
	if session.Provider == "codex" {
		session.Started = true
	}
	if session.Priority == "" {
		session.Priority = "P2"
	}
	if session.Status == "" {
		session.Status = "active"
	}
	if session.WorkflowStatus == "" {
		session.WorkflowStatus = "todo"
	}
}

func (session *Session) UnmarshalJSON(data []byte) error {
	type plain Session
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value.SessionID == "" {
		var legacy struct {
			ID string `json:"codex_thread_id"`
		}
		if err := json.Unmarshal(data, &legacy); err != nil {
			return err
		}
		value.SessionID = legacy.ID
	}
	*session = Session(value)
	return nil
}

func PriorityRank(priority string) int {
	switch priority {
	case "P0":
		return 0
	case "P1":
		return 1
	case "P3":
		return 3
	default:
		return 2
	}
}
