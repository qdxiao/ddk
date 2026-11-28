package model

import "time"

const (
	TaskQueued            = "queued"
	TaskRunning           = "running"
	TaskSubmitted         = "submitted"
	TaskRevisionRequested = "revision_requested"
	TaskAccepted          = "accepted"
	// TaskCompleted is retained for data written by ddk <= 0.4.1. New tasks
	// become accepted only after their direct delegator reviews the result.
	TaskCompleted = "completed"
	TaskFailed    = "failed"
	TaskCancelled = "cancelled"
)

type DelegatedTask struct {
	ID                 string    `json:"id"`
	PartitionID        string    `json:"partition_id"`
	FromSessionID      string    `json:"from_session_id"`
	ToSessionID        string    `json:"to_session_id"`
	ParentTaskID       string    `json:"parent_task_id,omitempty"`
	Title              string    `json:"title"`
	Objective          string    `json:"objective"`
	Context            []string  `json:"context,omitempty"`
	ExpectedOutput     string    `json:"expected_output,omitempty"`
	AcceptanceCriteria []string  `json:"acceptance_criteria,omitempty"`
	AllowRedelegation  bool      `json:"allow_redelegation"`
	Optional           bool      `json:"optional,omitempty"`
	MaxDepth           int       `json:"max_depth"`
	Depth              int       `json:"depth"`
	MaxRevisions       int       `json:"max_revisions"`
	RevisionCount      int       `json:"revision_count,omitempty"`
	Attempt            int       `json:"attempt,omitempty"`
	Status             string    `json:"status"`
	Result             string    `json:"result,omitempty"`
	ReviewFeedback     string    `json:"review_feedback,omitempty"`
	Error              string    `json:"error,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	StartedAt          time.Time `json:"started_at,omitempty"`
	SubmittedAt        time.Time `json:"submitted_at,omitempty"`
	ReviewedAt         time.Time `json:"reviewed_at,omitempty"`
	CompletedAt        time.Time `json:"completed_at,omitempty"`
}
