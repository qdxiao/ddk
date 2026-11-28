package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/qdxiao/ddk/internal/eventlog"
	"github.com/qdxiao/ddk/internal/model"
)

const schemaVersion = 6

type database struct {
	Version      int                   `json:"version"`
	Sessions     []model.Session       `json:"sessions"`
	Partitions   []model.Partition     `json:"partitions,omitempty"`
	MeshSessions []model.MeshSession   `json:"mesh_sessions,omitempty"`
	Tasks        []model.DelegatedTask `json:"tasks,omitempty"`
}

type Store struct {
	path        string
	journalPath string
	journalOnce sync.Once
	journal     *eventlog.Journal
	journalErr  error
}

func DefaultPath() (string, error) {
	if path := os.Getenv("DDK_DATA_FILE"); path != "" {
		return path, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config directory: %w", err)
	}
	return filepath.Join(dir, "ddk", "sessions.json"), nil
}

func New(path string) *Store {
	ext := filepath.Ext(path)
	journalPath := strings.TrimSuffix(path, ext) + ".events.db"
	return &Store{path: path, journalPath: journalPath}
}

func (s *Store) Path() string { return s.path }

func (s *Store) EventPath() string { return s.journalPath }

func (s *Store) EventJournal() (*eventlog.Journal, error) {
	s.journalOnce.Do(func() {
		s.journal, s.journalErr = eventlog.Open(s.journalPath)
		if s.journalErr == nil {
			s.journalErr = s.seedJournalFromJSON()
		}
	})
	return s.journal, s.journalErr
}

// seedJournalFromJSON creates a useful initial history for installations that
// predate the SQLite journal. It records task creation and the last known task
// state without pretending that unobserved intermediate transitions exist.
func (s *Store) seedJournalFromJSON() error {
	if _, found, err := s.journal.LoadSnapshot(context.Background()); err != nil || found {
		return err
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var db database
	if err := json.Unmarshal(data, &db); err != nil {
		return fmt.Errorf("decode journal seed: %w", err)
	}
	return s.journal.Commit(context.Background(), data, eventsForInitialSnapshot(db))
}

func (s *Store) List() ([]model.Session, error) {
	db, err := s.load()
	if err != nil {
		return nil, err
	}
	return append([]model.Session(nil), db.Sessions...), nil
}

func (s *Store) Get(id string) (model.Session, bool, error) {
	db, err := s.load()
	if err != nil {
		return model.Session{}, false, err
	}
	for _, session := range db.Sessions {
		if session.SessionID == id {
			return session, true, nil
		}
	}
	return model.Session{}, false, nil
}

func (s *Store) Upsert(session model.Session) error {
	model.Normalize(&session)
	return s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		found := false
		for i := range db.Sessions {
			if db.Sessions[i].SessionID == session.SessionID && db.Sessions[i].Provider == session.Provider {
				db.Sessions[i] = session
				found = true
				break
			}
		}
		if !found {
			db.Sessions = append(db.Sessions, session)
		}
		return s.save(db)
	})
}

func (s *Store) Replace(sessions []model.Session) error {
	return s.withLock(func() error {
		for i := range sessions {
			model.Normalize(&sessions[i])
		}
		return s.save(database{Version: schemaVersion, Sessions: append([]model.Session(nil), sessions...)})
	})
}

func (s *Store) Delete(id string) error {
	return s.withLock(func() error {
		db, err := s.load()
		if err != nil {
			return err
		}
		for i := range db.Sessions {
			if db.Sessions[i].SessionID == id {
				db.Sessions = append(db.Sessions[:i], db.Sessions[i+1:]...)
				return s.save(db)
			}
		}
		return errors.New("session not found")
	})
}

func (s *Store) load() (database, error) {
	journal, err := s.EventJournal()
	if err != nil {
		return database{}, err
	}
	data, found, err := journal.LoadSnapshot(context.Background())
	if err != nil {
		return database{}, err
	}
	if !found {
		data, err = os.ReadFile(s.path)
	}
	if errors.Is(err, os.ErrNotExist) {
		return database{Version: schemaVersion}, nil
	}
	if err != nil {
		return database{}, fmt.Errorf("read %s: %w", s.path, err)
	}
	var db database
	if err := json.Unmarshal(data, &db); err != nil {
		return database{}, fmt.Errorf("decode %s: %w", s.path, err)
	}
	if db.Version != 1 && db.Version != 2 && db.Version != 3 && db.Version != 4 && db.Version != 5 && db.Version != schemaVersion {
		return database{}, fmt.Errorf("unsupported data version %d", db.Version)
	}
	for i := range db.Sessions {
		model.Normalize(&db.Sessions[i])
	}
	for i := range db.Tasks {
		if db.Tasks[i].MaxRevisions <= 0 {
			db.Tasks[i].MaxRevisions = 3
		}
	}
	db.Version = schemaVersion
	return db, nil
}

func (s *Store) save(db database) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	before, err := s.load()
	if err != nil {
		return err
	}
	db.Version = schemaVersion
	sort.SliceStable(db.Sessions, func(i, j int) bool {
		return db.Sessions[i].CreatedAt.Before(db.Sessions[j].CreatedAt)
	})
	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return fmt.Errorf("encode data: %w", err)
	}
	data = append(data, '\n')
	journal, err := s.EventJournal()
	if err != nil {
		return err
	}
	if err := journal.Commit(context.Background(), data, eventsForTransition(before, db)); err != nil {
		return fmt.Errorf("commit state and events: %w", err)
	}
	// Keep the historical JSON file as a human-readable compatibility mirror.
	// SQLite is canonical after the transaction above succeeds.
	return writeJSONMirror(s.path, data)
}

func writeJSONMirror(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".sessions-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary data file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary data file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace data file: %w", err)
	}
	return nil
}

func (s *Store) withLock(fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	lockPath := s.path + ".lock"
	deadline := time.Now().Add(3 * time.Second)
	for {
		err := os.Mkdir(lockPath, 0o700)
		if err == nil {
			defer os.Remove(lockPath)
			return fn()
		}
		if !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("lock metadata: %w", err)
		}
		if info, statErr := os.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > 30*time.Second {
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for metadata lock")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TouchOpened(session *model.Session) {
	now := time.Now()
	session.LastOpenedAt = now
	session.UpdatedAt = now
}
