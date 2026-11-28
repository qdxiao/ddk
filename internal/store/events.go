package store

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/qdxiao/ddk/internal/eventlog"
	"github.com/qdxiao/ddk/internal/model"
)

func eventsForInitialSnapshot(db database) []model.Event {
	var events []model.Event
	for _, partition := range db.Partitions {
		events = append(events, model.Event{Timestamp: partition.CreatedAt, PartitionID: partition.ID, Type: "partition.created", Phase: "partition", Status: "active", SafeMetadata: map[string]any{"name": partition.Name, "kind": partition.Kind, "imported": true}})
	}
	for _, session := range db.MeshSessions {
		events = append(events, model.Event{Timestamp: session.RegisteredAt, PartitionID: session.PartitionID, SessionID: session.SessionID, Type: "session.joined", Phase: "session", Status: session.Status, SafeMetadata: map[string]any{"imported": true}})
		if session.Profile != nil {
			events = append(events, model.Event{Timestamp: session.ProfileUpdatedAt, PartitionID: session.PartitionID, SessionID: session.SessionID, Type: "profile.published", Phase: "profile", Status: "published", SafeMetadata: map[string]any{"revision": session.Profile.Revision, "display_name": session.Profile.DisplayName, "imported": true}})
		}
	}
	for _, task := range db.Tasks {
		created := task
		created.Status = model.TaskQueued
		created.Result, created.ReviewFeedback, created.Error = "", "", ""
		createdEvent := taskEvent(task.CreatedAt, created, "task.created")
		createdEvent.SafeMetadata["imported"] = true
		events = append(events, createdEvent)
		if task.Status != model.TaskQueued {
			stateEvent := taskEvent(task.UpdatedAt, task, taskEventType(task.Status))
			stateEvent.SafeMetadata["imported"] = true
			events = append(events, stateEvent)
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Timestamp.Before(events[j].Timestamp) })
	return events
}

func (s *Store) MeshSnapshot() (model.MeshSnapshot, error) {
	db, err := s.load()
	if err != nil {
		return model.MeshSnapshot{}, err
	}
	sessions := append([]model.MeshSession(nil), db.MeshSessions...)
	for i := range sessions {
		sessions[i].CapabilityHash = ""
	}
	journal, err := s.EventJournal()
	if err != nil {
		return model.MeshSnapshot{}, err
	}
	sequence, err := journal.LatestSequence(context.Background())
	if err != nil {
		return model.MeshSnapshot{}, err
	}
	return model.MeshSnapshot{
		Partitions: append([]model.Partition(nil), db.Partitions...),
		Sessions:   sessions,
		Tasks:      append([]model.DelegatedTask(nil), db.Tasks...),
		Sequence:   sequence,
	}, nil
}

func (s *Store) Events(query eventlog.Query) ([]model.Event, error) {
	journal, err := s.EventJournal()
	if err != nil {
		return nil, err
	}
	return journal.List(context.Background(), query)
}

// RecordSessionEvent accepts only privacy-filtered lifecycle observations from
// the trusted local hook command. Partition ownership is resolved from ddk's
// current state rather than accepted from hook input.
func (s *Store) RecordSessionEvent(sessionID string, event model.Event) (model.Event, error) {
	db, err := s.load()
	if err != nil {
		return model.Event{}, err
	}
	session, ok := meshSessionByID(db, sessionID)
	if !ok {
		return model.Event{}, fmt.Errorf("session %s is not registered with ddk", sessionID)
	}
	event.PartitionID = session.PartitionID
	event.SessionID = sessionID
	journal, err := s.EventJournal()
	if err != nil {
		return model.Event{}, err
	}
	return journal.Append(context.Background(), event)
}

func eventsForTransition(before, after database) []model.Event {
	now := time.Now().UTC()
	var events []model.Event

	beforePartitions := make(map[string]model.Partition, len(before.Partitions))
	for _, partition := range before.Partitions {
		beforePartitions[partition.ID] = partition
	}
	afterPartitions := make(map[string]model.Partition, len(after.Partitions))
	for _, partition := range after.Partitions {
		afterPartitions[partition.ID] = partition
		previous, found := beforePartitions[partition.ID]
		switch {
		case !found:
			events = append(events, model.Event{Timestamp: now, PartitionID: partition.ID, Type: "partition.created", Phase: "partition", Status: "active", SafeMetadata: map[string]any{"name": partition.Name, "kind": partition.Kind}})
		case previous.Name != partition.Name:
			events = append(events, model.Event{Timestamp: now, PartitionID: partition.ID, Type: "partition.renamed", Phase: "partition", Status: "active", SafeMetadata: map[string]any{"name": partition.Name, "previous_name": previous.Name}})
		}
	}
	for id, partition := range beforePartitions {
		if _, found := afterPartitions[id]; !found {
			events = append(events, model.Event{Timestamp: now, PartitionID: id, Type: "partition.deleted", Phase: "partition", Status: "deleted", SafeMetadata: map[string]any{"name": partition.Name}})
		}
	}

	beforeSessions := make(map[string]model.MeshSession, len(before.MeshSessions))
	for _, session := range before.MeshSessions {
		beforeSessions[session.SessionID] = session
	}
	for _, session := range after.MeshSessions {
		previous, found := beforeSessions[session.SessionID]
		switch {
		case !found:
			events = append(events, model.Event{Timestamp: now, PartitionID: session.PartitionID, SessionID: session.SessionID, Type: "session.joined", Phase: "session", Status: session.Status})
		case previous.PartitionID != session.PartitionID:
			events = append(events, model.Event{Timestamp: now, PartitionID: session.PartitionID, SessionID: session.SessionID, Type: "session.moved", Phase: "session", Status: session.Status, SafeMetadata: map[string]any{"previous_partition_id": previous.PartitionID}})
		case previous.Status != session.Status:
			events = append(events, model.Event{Timestamp: now, PartitionID: session.PartitionID, SessionID: session.SessionID, Type: "session.status_changed", Phase: "session", Status: session.Status, SafeMetadata: map[string]any{"previous_status": previous.Status}})
		case previous.RuntimeStatus != session.RuntimeStatus:
			events = append(events, model.Event{Timestamp: now, PartitionID: session.PartitionID, SessionID: session.SessionID, Type: "session.runtime_status_changed", Phase: "session", Status: session.RuntimeStatus, SafeMetadata: map[string]any{"previous_status": previous.RuntimeStatus}})
		}
		previousRevision, revision := 0, 0
		if previous.Profile != nil {
			previousRevision = previous.Profile.Revision
		}
		if session.Profile != nil {
			revision = session.Profile.Revision
		}
		if revision > previousRevision {
			events = append(events, model.Event{Timestamp: now, PartitionID: session.PartitionID, SessionID: session.SessionID, Type: "profile.published", Phase: "profile", Status: "published", SafeMetadata: map[string]any{"revision": revision, "display_name": session.Profile.DisplayName}})
		}
	}

	beforeTasks := make(map[string]model.DelegatedTask, len(before.Tasks))
	for _, task := range before.Tasks {
		beforeTasks[task.ID] = task
	}
	for _, task := range after.Tasks {
		previous, found := beforeTasks[task.ID]
		if !found {
			events = append(events, taskEvent(now, task, "task.created"))
			continue
		}
		if previous.Status != task.Status {
			events = append(events, taskEvent(now, task, taskEventType(task.Status)))
		}
	}
	return events
}

func taskEvent(at time.Time, task model.DelegatedTask, eventType string) model.Event {
	return model.Event{
		Timestamp: at, PartitionID: task.PartitionID, TaskID: task.ID,
		SourceSessionID: task.FromSessionID, TargetSessionID: task.ToSessionID,
		Type: eventType, Phase: "task", Status: task.Status,
		SafeMetadata: map[string]any{"parent_task_id": task.ParentTaskID, "attempt": task.Attempt, "revision_count": task.RevisionCount, "optional": task.Optional},
		Details: &model.EventDetails{
			Title: task.Title, Objective: task.Objective, Context: append([]string(nil), task.Context...),
			ExpectedOutput: task.ExpectedOutput, AcceptanceCriteria: append([]string(nil), task.AcceptanceCriteria...),
			Result: task.Result, ReviewFeedback: task.ReviewFeedback, Error: task.Error,
		},
	}
}

func taskEventType(status string) string {
	switch status {
	case model.TaskRunning:
		return "task.delivered"
	case model.TaskSubmitted:
		return "task.submitted"
	case model.TaskRevisionRequested:
		return "task.revision_requested"
	case model.TaskAccepted, model.TaskCompleted:
		return "task.completed"
	case model.TaskFailed:
		return "task.failed"
	case model.TaskCancelled:
		return "task.cancelled"
	default:
		return "task.status_changed"
	}
}
