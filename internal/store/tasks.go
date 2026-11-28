package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/qdxiao/ddk/internal/model"
)

func (s *Store) CreateTask(sessionID, capability string, task model.DelegatedTask) (model.DelegatedTask, error) {
	var created model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		caller, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		if strings.TrimSpace(task.ToSessionID) == "" || strings.TrimSpace(task.Title) == "" || strings.TrimSpace(task.Objective) == "" {
			return errors.New("target_session_id, title, and objective are required")
		}
		if task.ToSessionID == caller.SessionID {
			return errors.New("a session cannot delegate a task to itself")
		}
		target, ok := meshSessionByID(db, task.ToSessionID)
		if !ok || target.PartitionID != caller.PartitionID {
			return errors.New("target session not found in this partition")
		}
		depth := 0
		if task.ParentTaskID != "" {
			parent, ok := taskByID(db, task.ParentTaskID)
			if !ok || parent.PartitionID != caller.PartitionID {
				return errors.New("parent task not found in this partition")
			}
			if parent.ToSessionID != caller.SessionID {
				return errors.New("only the assigned session may redelegate a task")
			}
			if !parent.AllowRedelegation {
				return errors.New("parent task does not allow redelegation")
			}
			depth = parent.Depth + 1
			if depth > parent.MaxDepth {
				return errors.New("maximum delegation depth reached")
			}
			if taskChainContainsSession(db, parent, task.ToSessionID) {
				return errors.New("delegation cycle detected")
			}
			task.MaxDepth = parent.MaxDepth
		}
		if task.MaxDepth <= 0 {
			task.MaxDepth = 3
		}
		if task.MaxDepth > 8 {
			return errors.New("max_depth cannot exceed 8")
		}
		if task.MaxRevisions <= 0 {
			task.MaxRevisions = 3
		}
		if task.MaxRevisions > 10 {
			return errors.New("max_revisions cannot exceed 10")
		}
		id, err := newTaskID()
		if err != nil {
			return err
		}
		now := time.Now()
		task.ID = id
		task.PartitionID = caller.PartitionID
		task.FromSessionID = caller.SessionID
		task.Depth = depth
		task.Status = model.TaskQueued
		task.CreatedAt, task.UpdatedAt = now, now
		db.Tasks = append(db.Tasks, task)
		created = task
		return s.save(db)
	})
	return created, err
}

func (s *Store) Inbox(sessionID, capability string, includeFinished bool) ([]model.DelegatedTask, error) {
	db, err := s.load()
	if err != nil {
		return nil, err
	}
	caller, err := authenticatedSession(db, sessionID, capability)
	if err != nil {
		return nil, err
	}
	var tasks []model.DelegatedTask
	for _, task := range db.Tasks {
		if task.PartitionID != caller.PartitionID || task.ToSessionID != caller.SessionID {
			continue
		}
		if !includeFinished && isTerminalTask(task.Status) {
			continue
		}
		tasks = append(tasks, task)
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].CreatedAt.Before(tasks[j].CreatedAt) })
	return tasks, nil
}

func (s *Store) Outbox(sessionID, capability string, activeOnly bool) ([]model.DelegatedTask, error) {
	db, err := s.load()
	if err != nil {
		return nil, err
	}
	caller, err := authenticatedSession(db, sessionID, capability)
	if err != nil {
		return nil, err
	}
	var tasks []model.DelegatedTask
	for _, task := range db.Tasks {
		if task.PartitionID != caller.PartitionID || task.FromSessionID != caller.SessionID {
			continue
		}
		if activeOnly && isTerminalTask(task.Status) {
			continue
		}
		tasks = append(tasks, task)
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].CreatedAt.After(tasks[j].CreatedAt) })
	return tasks, nil
}

func (s *Store) TaskStatus(sessionID, capability, taskID string) (model.DelegatedTask, error) {
	db, err := s.load()
	if err != nil {
		return model.DelegatedTask{}, err
	}
	caller, err := authenticatedSession(db, sessionID, capability)
	if err != nil {
		return model.DelegatedTask{}, err
	}
	task, ok := taskByID(db, taskID)
	if !ok || task.PartitionID != caller.PartitionID || (task.FromSessionID != caller.SessionID && task.ToSessionID != caller.SessionID) {
		return model.DelegatedTask{}, errors.New("task not found in this session's partition scope")
	}
	return task, nil
}

// CompleteTask is a compatibility alias. Since 0.5 a recipient can only
// submit a result; the direct delegator must explicitly accept it.
func (s *Store) CompleteTask(sessionID, capability, taskID, result string) (model.DelegatedTask, error) {
	return s.SubmitTaskResult(sessionID, capability, taskID, result)
}

func (s *Store) SubmitTaskResult(sessionID, capability, taskID, result string) (model.DelegatedTask, error) {
	if strings.TrimSpace(result) == "" {
		return model.DelegatedTask{}, errors.New("result is required")
	}
	var submitted model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		caller, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			task := &db.Tasks[i]
			if task.ID != taskID || task.PartitionID != caller.PartitionID || task.ToSessionID != caller.SessionID {
				continue
			}
			if task.Status != model.TaskRunning && task.Status != model.TaskRevisionRequested {
				return fmt.Errorf("task is %s; a result can only be submitted while running or revising", task.Status)
			}
			if pending := unacceptedRequiredChildren(db, task.ID); len(pending) > 0 {
				return fmt.Errorf("cannot submit result before required child tasks are accepted: %s", strings.Join(pending, ", "))
			}
			now := time.Now()
			task.Status = model.TaskSubmitted
			task.Result = result
			task.Error = ""
			task.ReviewFeedback = ""
			task.Attempt++
			task.UpdatedAt, task.SubmittedAt = now, now
			submitted = *task
			return s.save(db)
		}
		return errors.New("assigned task not found")
	})
	return submitted, err
}

func (s *Store) AcceptTaskResult(sessionID, capability, taskID string) (model.DelegatedTask, error) {
	var accepted model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		caller, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			task := &db.Tasks[i]
			if task.ID != taskID || task.PartitionID != caller.PartitionID || task.FromSessionID != caller.SessionID {
				continue
			}
			if task.Status == model.TaskAccepted {
				accepted = *task
				return nil
			}
			if task.Status != model.TaskSubmitted {
				return fmt.Errorf("task is %s; only a submitted result can be accepted", task.Status)
			}
			now := time.Now()
			task.Status = model.TaskAccepted
			task.ReviewFeedback = ""
			task.UpdatedAt, task.ReviewedAt, task.CompletedAt = now, now, now
			accepted = *task
			return s.save(db)
		}
		return errors.New("sent task not found in this session's partition scope")
	})
	return accepted, err
}

func (s *Store) RequestTaskRevision(sessionID, capability, taskID, feedback string) (model.DelegatedTask, error) {
	if strings.TrimSpace(feedback) == "" {
		return model.DelegatedTask{}, errors.New("feedback is required")
	}
	var revision model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		caller, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			task := &db.Tasks[i]
			if task.ID != taskID || task.PartitionID != caller.PartitionID || task.FromSessionID != caller.SessionID {
				continue
			}
			if task.Status != model.TaskSubmitted {
				return fmt.Errorf("task is %s; revision can only be requested for a submitted result", task.Status)
			}
			if task.RevisionCount >= task.MaxRevisions {
				return fmt.Errorf("maximum revisions reached (%d)", task.MaxRevisions)
			}
			now := time.Now()
			task.Status = model.TaskRevisionRequested
			task.RevisionCount++
			task.ReviewFeedback = feedback
			task.UpdatedAt, task.ReviewedAt = now, now
			revision = *task
			return s.save(db)
		}
		return errors.New("sent task not found in this session's partition scope")
	})
	return revision, err
}

func (s *Store) RejectTaskResult(sessionID, capability, taskID, reason string) (model.DelegatedTask, error) {
	if strings.TrimSpace(reason) == "" {
		return model.DelegatedTask{}, errors.New("reason is required")
	}
	var rejected model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		caller, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			task := &db.Tasks[i]
			if task.ID != taskID || task.PartitionID != caller.PartitionID || task.FromSessionID != caller.SessionID {
				continue
			}
			if task.Status != model.TaskSubmitted {
				return fmt.Errorf("task is %s; only a submitted result can be rejected", task.Status)
			}
			now := time.Now()
			task.Status = model.TaskFailed
			task.Error = reason
			task.ReviewFeedback = reason
			task.UpdatedAt, task.ReviewedAt, task.CompletedAt = now, now, now
			rejected = *task
			return s.save(db)
		}
		return errors.New("sent task not found in this session's partition scope")
	})
	return rejected, err
}

func (s *Store) FailTask(sessionID, capability, taskID, reason string) (model.DelegatedTask, error) {
	if strings.TrimSpace(reason) == "" {
		return model.DelegatedTask{}, errors.New("reason is required")
	}
	return s.finishTask(sessionID, capability, taskID, model.TaskFailed, "", reason)
}

func (s *Store) finishTask(sessionID, capability, taskID, status, result, reason string) (model.DelegatedTask, error) {
	var finished model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		caller, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			task := &db.Tasks[i]
			if task.ID != taskID || task.PartitionID != caller.PartitionID || task.ToSessionID != caller.SessionID {
				continue
			}
			if task.Status != model.TaskRunning && task.Status != model.TaskRevisionRequested {
				return fmt.Errorf("task is %s; it cannot be failed by the recipient", task.Status)
			}
			now := time.Now()
			task.Status, task.Result, task.Error = status, result, reason
			task.UpdatedAt, task.CompletedAt = now, now
			finished = *task
			return s.save(db)
		}
		return errors.New("assigned task not found")
	})
	return finished, err
}

func (s *Store) ClaimTaskForDispatch(taskID string) (model.DelegatedTask, error) {
	var claimed model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			if db.Tasks[i].ID != taskID {
				continue
			}
			if db.Tasks[i].Status != model.TaskQueued {
				return fmt.Errorf("task is %s, not queued", db.Tasks[i].Status)
			}
			now := time.Now()
			db.Tasks[i].Status, db.Tasks[i].StartedAt, db.Tasks[i].UpdatedAt = model.TaskRunning, now, now
			claimed = db.Tasks[i]
			return s.save(db)
		}
		return errors.New("task not found")
	})
	return claimed, err
}

// ConfirmTaskDelivery lets the authenticated sender acknowledge that Codex App
// accepted the task packet for the target session. It is idempotent so a caller
// can safely recover after losing the MCP response.
func (s *Store) ConfirmTaskDelivery(sessionID, capability, taskID string) (model.DelegatedTask, error) {
	var confirmed model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		caller, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			task := &db.Tasks[i]
			if task.ID != taskID || task.PartitionID != caller.PartitionID || task.FromSessionID != caller.SessionID {
				continue
			}
			if task.Status != model.TaskQueued {
				confirmed = *task
				return nil
			}
			now := time.Now()
			task.Status, task.StartedAt, task.UpdatedAt = model.TaskRunning, now, now
			confirmed = *task
			return s.save(db)
		}
		return errors.New("sent task not found in this session's partition scope")
	})
	return confirmed, err
}

// FailTaskDelivery records a transport failure before Codex App accepted the
// task. Only the authenticated sender may report this transition.
func (s *Store) FailTaskDelivery(sessionID, capability, taskID, reason string) (model.DelegatedTask, error) {
	if strings.TrimSpace(reason) == "" {
		return model.DelegatedTask{}, errors.New("reason is required")
	}
	var failed model.DelegatedTask
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		caller, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			task := &db.Tasks[i]
			if task.ID != taskID || task.PartitionID != caller.PartitionID || task.FromSessionID != caller.SessionID {
				continue
			}
			if task.Status == model.TaskFailed {
				failed = *task
				return nil
			}
			if task.Status != model.TaskQueued {
				return fmt.Errorf("task is %s; delivery failure can only be reported while queued", task.Status)
			}
			now := time.Now()
			task.Status, task.Error = model.TaskFailed, reason
			task.UpdatedAt, task.CompletedAt = now, now
			failed = *task
			return s.save(db)
		}
		return errors.New("sent task not found in this session's partition scope")
	})
	return failed, err
}

func (s *Store) FailDispatchedTask(taskID, reason string) error {
	return s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		for i := range db.Tasks {
			if db.Tasks[i].ID != taskID {
				continue
			}
			if isTerminalTask(db.Tasks[i].Status) {
				return nil
			}
			now := time.Now()
			db.Tasks[i].Status, db.Tasks[i].Error = model.TaskFailed, reason
			db.Tasks[i].UpdatedAt, db.Tasks[i].CompletedAt = now, now
			return s.save(db)
		}
		return errors.New("task not found")
	})
}

func (s *Store) RawTask(taskID string) (model.DelegatedTask, bool, error) {
	db, err := s.load()
	if err != nil {
		return model.DelegatedTask{}, false, err
	}
	task, ok := taskByID(db, taskID)
	return task, ok, nil
}

func meshSessionByID(db database, id string) (model.MeshSession, bool) {
	for _, session := range db.MeshSessions {
		if session.SessionID == id {
			return session, true
		}
	}
	return model.MeshSession{}, false
}

func taskByID(db database, id string) (model.DelegatedTask, bool) {
	for _, task := range db.Tasks {
		if task.ID == id {
			return task, true
		}
	}
	return model.DelegatedTask{}, false
}

func taskChainContainsSession(db database, task model.DelegatedTask, sessionID string) bool {
	for {
		if task.FromSessionID == sessionID || task.ToSessionID == sessionID {
			return true
		}
		if task.ParentTaskID == "" {
			return false
		}
		parent, ok := taskByID(db, task.ParentTaskID)
		if !ok {
			return false
		}
		task = parent
	}
}

func isTerminalTask(status string) bool {
	return status == model.TaskAccepted || status == model.TaskCompleted || status == model.TaskFailed || status == model.TaskCancelled
}

func unacceptedRequiredChildren(db database, parentTaskID string) []string {
	var pending []string
	for _, child := range db.Tasks {
		if child.ParentTaskID != parentTaskID || child.Optional {
			continue
		}
		if child.Status != model.TaskAccepted && child.Status != model.TaskCompleted {
			pending = append(pending, fmt.Sprintf("%s(%s)", child.ID, child.Status))
		}
	}
	sort.Strings(pending)
	return pending
}

func newTaskID() (string, error) {
	data := make([]byte, 12)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return "task_" + hex.EncodeToString(data), nil
}
