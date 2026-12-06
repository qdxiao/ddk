package reconcile

import (
	"fmt"
	"io"
	"time"

	"github.com/qdxiao/ddk/internal/codex"
	"github.com/qdxiao/ddk/internal/mesh"
	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/store"
)

type threadLister interface {
	ListThreads(archived bool) ([]codex.Thread, error)
}

type threadReader interface {
	ReadThread(string) (codex.Thread, error)
}

type Report struct {
	Seen     int
	Observed int
	Skipped  int
	Errors   []error
}

// Run performs one reconciliation pass. App Server discovery complements the
// lifecycle hook, so sessions created before plugin installation are visible.
func Run(s *store.Store, client threadLister) (Report, error) {
	return RunWithState(s, client, "")
}

func RunWithState(s *store.Store, client threadLister, statePath string) (Report, error) {
	threads, err := client.ListThreads(false)
	if err != nil {
		return Report{}, fmt.Errorf("list Codex sessions: %w", err)
	}
	report := Report{Seen: len(threads)}
	var appPartitions mesh.AppPartitions
	for _, thread := range threads {
		if !thread.SectionKnown {
			appPartitions, err = mesh.LoadCodexAppPartitions(statePath, "local")
			if err != nil {
				return report, err
			}
			break
		}
	}
	for _, thread := range uniqueThreads(threads) {
		if thread.ID == "" || thread.Ephemeral {
			report.Skipped++
			continue
		}
		if reader, ok := client.(threadReader); ok {
			current, readErr := reader.ReadThread(thread.ID)
			if readErr != nil {
				report.Errors = append(report.Errors, fmt.Errorf("read current Codex section: %w", readErr))
				continue
			}
			thread.Section, thread.SectionKnown = current.Section, current.SectionKnown
		}
		partition := appPartitions.PartitionFor(thread.ID, "local")
		if thread.SectionKnown {
			partition = mesh.CodexThreadPartition(thread)
		}
		lastSeen := unixTime(thread.LastActiveAt)
		if lastSeen.IsZero() {
			lastSeen = unixTime(thread.UpdatedAt)
		}
		session := model.MeshSession{
			SessionID: thread.ID, PartitionID: partition.ID, CWD: thread.CWD,
			Status: "discovered", RegisteredAt: lastSeen,
			RuntimeStatus: runtimeStatus(thread, time.Now()), RuntimeUpdatedAt: time.Now(),
		}
		if err := s.ObserveMeshSession(session, partition); err != nil {
			report.Errors = append(report.Errors, err)
			continue
		}
		report.Observed++
	}
	return report, nil
}

func uniqueThreads(threads []codex.Thread) []codex.Thread {
	byID := make(map[string]codex.Thread, len(threads))
	order := make([]string, 0, len(threads))
	for _, candidate := range threads {
		if candidate.ID == "" {
			continue
		}
		current, exists := byID[candidate.ID]
		if !exists {
			byID[candidate.ID] = candidate
			order = append(order, candidate.ID)
			continue
		}
		if preferThread(candidate, current) {
			byID[candidate.ID] = candidate
		}
	}
	result := make([]codex.Thread, 0, len(order))
	for _, id := range order {
		result = append(result, byID[id])
	}
	return result
}

func preferThread(candidate, current codex.Thread) bool {
	candidateActive := candidate.Status.Type == "active"
	currentActive := current.Status.Type == "active"
	if candidateActive != currentActive {
		return candidateActive
	}
	return candidate.UpdatedAt > current.UpdatedAt
}

const recentThreadActivityWindow = 15 * time.Second

func runtimeStatus(thread codex.Thread, now time.Time) string {
	switch thread.Status.Type {
	case "active":
		for _, flag := range thread.Status.ActiveFlags {
			if flag == "waitingOnApproval" || flag == "waitingOnUserInput" {
				return "approval"
			}
		}
		return "running"
	case "systemError":
		return "failed"
	}
	updatedAt := unixTime(thread.UpdatedAt)
	if !updatedAt.IsZero() && now.Sub(updatedAt) >= 0 && now.Sub(updatedAt) <= recentThreadActivityWindow {
		return "running"
	}
	return "idle"
}

func Once(s *store.Store, stderr io.Writer) (Report, error) {
	client, err := codex.Start(stderr)
	if err != nil {
		return Report{}, err
	}
	defer client.Close()
	return Run(s, client)
}

func unixTime(value int64) time.Time {
	if value <= 0 {
		return time.Time{}
	}
	return time.Unix(value, 0)
}
