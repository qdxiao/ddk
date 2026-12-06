package model

import "time"

// Partition is the hard communication boundary for a group of Codex sessions.
// Sessions in different partitions must never be returned by mesh queries.
type Partition struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Key       string    `json:"key"`
	Root      string    `json:"root"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Expertise struct {
	Name       string   `json:"name"`
	Level      string   `json:"level,omitempty"`
	Confidence float64  `json:"confidence,omitempty"`
	Evidence   []string `json:"evidence,omitempty"`
	Source     string   `json:"source,omitempty"`
}

type ProjectExperience struct {
	Project          string   `json:"project"`
	Role             string   `json:"role,omitempty"`
	Responsibilities []string `json:"responsibilities,omitempty"`
	Contributions    []string `json:"contributions,omitempty"`
	Technologies     []string `json:"technologies,omitempty"`
	Verification     []string `json:"verification,omitempty"`
}

// AgentProfile is deliberately structured: routing should use declared scopes
// and evidence rather than trying to rank long free-form biographies.
type AgentProfile struct {
	DisplayName        string              `json:"display_name"`
	Summary            string              `json:"summary"`
	PrimaryRole        string              `json:"primary_role"`
	Responsibilities   []string            `json:"responsibilities,omitempty"`
	SecondaryRoles     []string            `json:"secondary_roles,omitempty"`
	OutOfScope         []string            `json:"out_of_scope,omitempty"`
	Expertise          []Expertise         `json:"expertise,omitempty"`
	Projects           []ProjectExperience `json:"projects,omitempty"`
	CollaborationStyle string              `json:"collaboration_style,omitempty"`
	Limitations        []string            `json:"limitations,omitempty"`
	Revision           int                 `json:"revision"`
	UpdatedAt          time.Time           `json:"updated_at"`
}

// MeshSession represents a durable Codex session inside exactly one partition.
// CapabilityHash is never returned to callers.
type MeshSession struct {
	SessionID        string         `json:"session_id"`
	PartitionID      string         `json:"partition_id"`
	CWD              string         `json:"cwd"`
	Model            string         `json:"model,omitempty"`
	PermissionMode   string         `json:"permission_mode,omitempty"`
	Status           string         `json:"status"`
	RuntimeStatus    string         `json:"runtime_status,omitempty"`
	RuntimeUpdatedAt time.Time      `json:"runtime_updated_at,omitempty"`
	CapabilityHash   string         `json:"capability_hash,omitempty"`
	Profile          *AgentProfile  `json:"profile,omitempty"`
	ProfileHistory   []AgentProfile `json:"profile_history,omitempty"`
	RegisteredAt     time.Time      `json:"registered_at"`
	LastSeenAt       time.Time      `json:"last_seen_at"`
	ProfileUpdatedAt time.Time      `json:"profile_updated_at,omitempty"`
}

type Peer struct {
	SessionID   string        `json:"session_id"`
	PartitionID string        `json:"partition_id"`
	Status      string        `json:"status"`
	LastSeenAt  time.Time     `json:"last_seen_at"`
	Profile     *AgentProfile `json:"profile,omitempty"`
}
