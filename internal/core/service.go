package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/qdxiao/ddk/internal/eventlog"
	"github.com/qdxiao/ddk/internal/store"
)

var ErrAlreadyRunning = errors.New("ddk core service is already running")

type Service struct {
	server   *http.Server
	listener net.Listener
	lockFile *os.File
	socket   string
}

func DefaultSocketPath() (string, error) {
	if value := os.Getenv("DDK_CORE_SOCKET"); value != "" {
		return value, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ddk", "core.sock"), nil
}

func Listen(socketPath string, dataStore *store.Store) (*Service, error) {
	if socketPath == "" {
		var err error
		socketPath, err = DefaultSocketPath()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o700); err != nil {
		return nil, err
	}
	lockFile, err := os.OpenFile(socketPath+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lockFile.Close()
		return nil, ErrAlreadyRunning
	}
	_ = os.Remove(socketPath)
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		lockFile.Close()
		return nil, err
	}
	_ = os.Chmod(socketPath, 0o600)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /v1/snapshot", func(w http.ResponseWriter, _ *http.Request) {
		snapshot, err := dataStore.MeshSnapshot()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, snapshot)
	})
	mux.HandleFunc("GET /v1/events", func(w http.ResponseWriter, request *http.Request) {
		query := eventQuery(request)
		events, err := dataStore.Events(query)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"events": events})
	})
	mux.HandleFunc("GET /v1/stream", func(w http.ResponseWriter, request *http.Request) {
		streamEvents(w, request, dataStore)
	})

	service := &Service{server: &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second}, listener: listener, lockFile: lockFile, socket: socketPath}
	go func() { _ = service.server.Serve(listener) }()
	return service, nil
}

func (s *Service) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := s.server.Shutdown(ctx)
	_ = s.listener.Close()
	_ = os.Remove(s.socket)
	_ = syscall.Flock(int(s.lockFile.Fd()), syscall.LOCK_UN)
	_ = s.lockFile.Close()
	return err
}

func eventQuery(request *http.Request) eventlog.Query {
	values := request.URL.Query()
	after, _ := strconv.ParseInt(values.Get("after"), 10, 64)
	before, _ := strconv.ParseInt(values.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(values.Get("limit"))
	return eventlog.Query{
		AfterSequence:  after,
		BeforeSequence: before,
		PartitionID:    values.Get("partition_id"),
		SessionID:      values.Get("session_id"),
		TaskID:         values.Get("task_id"),
		Limit:          limit,
		Descending:     values.Get("order") == "desc",
	}
}

func streamEvents(w http.ResponseWriter, request *http.Request, dataStore *store.Store) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	query := eventQuery(request)
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		events, err := dataStore.Events(query)
		if err != nil {
			fmt.Fprintf(w, "event: error\ndata: %q\n\n", err.Error())
			flusher.Flush()
			return
		}
		for _, event := range events {
			data, _ := json.Marshal(event)
			fmt.Fprintf(w, "id: %d\nevent: mesh-event\ndata: %s\n\n", event.Sequence, data)
			query.AfterSequence = event.Sequence
		}
		if len(events) > 0 {
			flusher.Flush()
		}
		select {
		case <-request.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
