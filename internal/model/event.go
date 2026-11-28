package model

import "time"

// Event is an immutable, privacy-filtered observation emitted by ddk. Sequence
// is assigned by SQLite and is the durable cursor used by desktop clients.
type Event struct {
	ID              string         `json:"id"`
	Sequence        int64          `json:"sequence"`
	Timestamp       time.Time      `json:"timestamp"`
	PartitionID     string         `json:"partition_id,omitempty"`
	SessionID       string         `json:"session_id,omitempty"`
	TaskID          string         `json:"task_id,omitempty"`
	SourceSessionID string         `json:"source_session_id,omitempty"`
	TargetSessionID string         `json:"target_session_id,omitempty"`
	Type            string         `json:"type"`
	Phase           string         `json:"phase,omitempty"`
	Status          string         `json:"status,omitempty"`
	DurationMS      int64          `json:"duration_ms,omitempty"`
	SafeMetadata    map[string]any `json:"safe_metadata,omitempty"`
	Details         *EventDetails  `json:"details,omitempty"`
}

// EventDetails contains the durable task hand-off record requested by the
// local user. Lifecycle hooks never populate it, so prompts, tool arguments,
// command output, and capabilities remain outside the journal.
type EventDetails struct {
	Title              string   `json:"title,omitempty"`
	Objective          string   `json:"objective,omitempty"`
	Context            []string `json:"context,omitempty"`
	ExpectedOutput     string   `json:"expected_output,omitempty"`
	AcceptanceCriteria []string `json:"acceptance_criteria,omitempty"`
	Result             string   `json:"result,omitempty"`
	ReviewFeedback     string   `json:"review_feedback,omitempty"`
	Error              string   `json:"error,omitempty"`
}

type MeshSnapshot struct {
	Partitions []Partition     `json:"partitions"`
	Sessions   []MeshSession   `json:"sessions"`
	Tasks      []DelegatedTask `json:"tasks"`
	Sequence   int64           `json:"sequence"`
}
