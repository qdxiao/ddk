package store

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/qdxiao/ddk/internal/model"
)

func (s *Store) RegisterMeshSession(session model.MeshSession, partition model.Partition) (string, error) {
	if strings.TrimSpace(session.SessionID) == "" || strings.TrimSpace(partition.ID) == "" {
		return "", errors.New("session id and partition id are required")
	}
	token, err := newCapability()
	if err != nil {
		return "", err
	}
	session.CapabilityHash = hashCapability(token)
	now := time.Now()
	if session.RegisteredAt.IsZero() {
		session.RegisteredAt = now
	}
	session.LastSeenAt = now
	if session.Status == "" {
		session.Status = "active"
	}
	if partition.CreatedAt.IsZero() {
		partition.CreatedAt = now
	}
	partition.UpdatedAt = now

	err = s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		upsertPartition(&db, partition)
		for i := range db.MeshSessions {
			if db.MeshSessions[i].SessionID == session.SessionID {
				oldPartitionID := db.MeshSessions[i].PartitionID
				session.RegisteredAt = db.MeshSessions[i].RegisteredAt
				if session.RuntimeStatus == "" {
					session.RuntimeStatus = db.MeshSessions[i].RuntimeStatus
					session.RuntimeUpdatedAt = db.MeshSessions[i].RuntimeUpdatedAt
				}
				session.Profile = db.MeshSessions[i].Profile
				session.ProfileUpdatedAt = db.MeshSessions[i].ProfileUpdatedAt
				db.MeshSessions[i] = session
				if oldPartitionID != session.PartitionID {
					cancelTasksForMovedSession(&db, session.SessionID, oldPartitionID)
				}
				pruneUnusedPartitions(&db)
				return s.save(db)
			}
		}
		db.MeshSessions = append(db.MeshSessions, session)
		return s.save(db)
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// ObserveMeshSession records a session found by the Codex App Server scanner.
// It is intentionally weaker than hook registration: it never issues or rotates
// a capability and never replaces a profile. The lifecycle hook remains the
// authority that proves a session can act as itself.
func (s *Store) ObserveMeshSession(session model.MeshSession, partition model.Partition) error {
	if strings.TrimSpace(session.SessionID) == "" || strings.TrimSpace(partition.ID) == "" {
		return errors.New("session id and partition id are required")
	}
	now := time.Now()
	if session.RegisteredAt.IsZero() {
		session.RegisteredAt = now
	}
	session.LastSeenAt = now
	if session.Status == "" {
		session.Status = "discovered"
	}
	if partition.CreatedAt.IsZero() {
		partition.CreatedAt = now
	}
	partition.UpdatedAt = now

	return s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		upsertPartition(&db, partition)
		for i := range db.MeshSessions {
			current := &db.MeshSessions[i]
			if current.SessionID != session.SessionID {
				continue
			}
			oldPartitionID := current.PartitionID
			current.PartitionID = session.PartitionID
			current.CWD = session.CWD
			if session.Model != "" {
				current.Model = session.Model
			}
			current.LastSeenAt = now
			if session.RuntimeStatus != "" {
				current.RuntimeStatus = session.RuntimeStatus
				current.RuntimeUpdatedAt = session.RuntimeUpdatedAt
			}
			if oldPartitionID != session.PartitionID {
				cancelTasksForMovedSession(&db, session.SessionID, oldPartitionID)
			}
			pruneUnusedPartitions(&db)
			return s.save(db)
		}
		db.MeshSessions = append(db.MeshSessions, session)
		return s.save(db)
	})
}

func (s *Store) MeshIdentity(sessionID, capability string) (model.MeshSession, model.Partition, error) {
	db, err := s.load()
	if err != nil {
		return model.MeshSession{}, model.Partition{}, err
	}
	session, err := authenticatedSession(db, sessionID, capability)
	if err != nil {
		return model.MeshSession{}, model.Partition{}, err
	}
	for _, partition := range db.Partitions {
		if partition.ID == session.PartitionID {
			session.CapabilityHash = ""
			return session, partition, nil
		}
	}
	return model.MeshSession{}, model.Partition{}, errors.New("session partition is missing")
}

func (s *Store) PublishProfile(sessionID, capability string, profile model.AgentProfile) (model.AgentProfile, error) {
	if strings.TrimSpace(profile.DisplayName) == "" || strings.TrimSpace(profile.Summary) == "" || strings.TrimSpace(profile.PrimaryRole) == "" {
		return model.AgentProfile{}, errors.New("display_name, summary, and primary_role are required")
	}
	if len(profile.Summary) > 2000 {
		return model.AgentProfile{}, errors.New("profile summary exceeds 2000 characters")
	}
	var saved model.AgentProfile
	err := s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		authenticated, err := authenticatedSession(db, sessionID, capability)
		if err != nil {
			return err
		}
		for i := range db.MeshSessions {
			if db.MeshSessions[i].SessionID != authenticated.SessionID {
				continue
			}
			profile.Revision = 1
			if db.MeshSessions[i].Profile != nil {
				previous := *db.MeshSessions[i].Profile
				if strings.TrimSpace(profile.PrimaryRole) != strings.TrimSpace(previous.PrimaryRole) {
					return errors.New("primary_role is the persistent expert responsibility; keep the existing role and add new scopes to secondary_roles")
				}
				profile = mergeProfile(previous, profile)
				profile.Revision = previous.Revision + 1
				db.MeshSessions[i].ProfileHistory = append(db.MeshSessions[i].ProfileHistory, previous)
			}
			profile.UpdatedAt = time.Now()
			db.MeshSessions[i].Profile = &profile
			db.MeshSessions[i].ProfileUpdatedAt = profile.UpdatedAt
			db.MeshSessions[i].LastSeenAt = profile.UpdatedAt
			saved = profile
			return s.save(db)
		}
		return errors.New("session not found")
	})
	return saved, err
}

func (s *Store) ListPeers(sessionID, capability string) ([]model.Peer, error) {
	db, err := s.load()
	if err != nil {
		return nil, err
	}
	caller, err := authenticatedSession(db, sessionID, capability)
	if err != nil {
		return nil, err
	}
	var peers []model.Peer
	for _, candidate := range db.MeshSessions {
		if candidate.PartitionID != caller.PartitionID || candidate.SessionID == caller.SessionID {
			continue
		}
		peers = append(peers, model.Peer{
			SessionID: candidate.SessionID, PartitionID: candidate.PartitionID,
			Status: candidate.Status, LastSeenAt: candidate.LastSeenAt, Profile: candidate.Profile,
		})
	}
	sort.SliceStable(peers, func(i, j int) bool { return peers[i].LastSeenAt.After(peers[j].LastSeenAt) })
	return peers, nil
}

func (s *Store) GetPeerProfile(sessionID, capability, targetSessionID string) (model.Peer, error) {
	db, err := s.load()
	if err != nil {
		return model.Peer{}, err
	}
	caller, err := authenticatedSession(db, sessionID, capability)
	if err != nil {
		return model.Peer{}, err
	}
	for _, candidate := range db.MeshSessions {
		if candidate.SessionID != targetSessionID {
			continue
		}
		if candidate.PartitionID != caller.PartitionID {
			return model.Peer{}, errors.New("peer session not found in this partition")
		}
		return model.Peer{SessionID: candidate.SessionID, PartitionID: candidate.PartitionID, Status: candidate.Status, LastSeenAt: candidate.LastSeenAt, Profile: candidate.Profile}, nil
	}
	return model.Peer{}, errors.New("peer session not found")
}

func upsertPartition(db *database, partition model.Partition) {
	for i := range db.Partitions {
		if db.Partitions[i].ID == partition.ID {
			partition.CreatedAt = db.Partitions[i].CreatedAt
			db.Partitions[i] = partition
			return
		}
	}
	db.Partitions = append(db.Partitions, partition)
}

func pruneUnusedPartitions(db *database) {
	used := make(map[string]bool, len(db.MeshSessions))
	for _, session := range db.MeshSessions {
		used[session.PartitionID] = true
	}
	kept := db.Partitions[:0]
	for _, partition := range db.Partitions {
		if used[partition.ID] {
			kept = append(kept, partition)
		}
	}
	db.Partitions = kept
}

func cancelTasksForMovedSession(db *database, sessionID, oldPartitionID string) {
	now := time.Now()
	for i := range db.Tasks {
		task := &db.Tasks[i]
		if task.PartitionID != oldPartitionID || (task.FromSessionID != sessionID && task.ToSessionID != sessionID) || isTerminalTask(task.Status) {
			continue
		}
		task.Status = model.TaskCancelled
		task.Error = "session moved to another Codex App section"
		task.UpdatedAt, task.CompletedAt = now, now
	}
}

func authenticatedSession(db database, sessionID, capability string) (model.MeshSession, error) {
	if sessionID == "" || capability == "" {
		return model.MeshSession{}, errors.New("session_id and capability are required")
	}
	provided := hashCapability(capability)
	for _, session := range db.MeshSessions {
		if session.SessionID != sessionID {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(session.CapabilityHash), []byte(provided)) != 1 {
			return model.MeshSession{}, errors.New("invalid session capability")
		}
		return session, nil
	}
	return model.MeshSession{}, errors.New("mesh session not registered")
}

func newCapability() (string, error) {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		return "", fmt.Errorf("create session capability: %w", err)
	}
	return hex.EncodeToString(data), nil
}

func hashCapability(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
