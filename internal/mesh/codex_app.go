package mesh

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/qdxiao/ddk/internal/codex"
	"github.com/qdxiao/ddk/internal/model"
)

const localHostID = "local"

type appState struct {
	Electron map[string]json.RawMessage `json:"electron-persisted-atom-state"`
}

type sidebarByAccount map[string]struct {
	Sections []struct {
		ID             string            `json:"id"`
		Name           string            `json:"name"`
		ItemKeys       []string          `json:"itemKeys"`
		HostSectionIDs map[string]string `json:"hostSectionIds"`
	} `json:"sections"`
}

type extensionCatalogState struct {
	AccountID string `json:"accountId"`
}

// AppPartitions is an immutable snapshot of Codex Desktop custom sidebar
// sections. A custom section is the sole shared communication boundary. Codex
// sessions outside a custom section receive a private, single-session boundary.
type AppPartitions struct {
	bySession map[string]model.Partition
}

func DefaultCodexAppStatePath() (string, error) {
	if root := strings.TrimSpace(os.Getenv("CODEX_HOME")); root != "" {
		return filepath.Join(root, ".codex-global-state.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".codex", ".codex-global-state.json"), nil
}

func LoadCodexAppPartitions(path, hostID string) (AppPartitions, error) {
	if hostID == "" {
		hostID = localHostID
	}
	if path == "" {
		var err error
		path, err = DefaultCodexAppStatePath()
		if err != nil {
			return AppPartitions{}, err
		}
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return AppPartitions{bySession: map[string]model.Partition{}}, nil
	}
	if err != nil {
		return AppPartitions{}, fmt.Errorf("read Codex App sidebar state: %w", err)
	}
	var state appState
	if err := json.Unmarshal(data, &state); err != nil {
		return AppPartitions{}, fmt.Errorf("decode Codex App sidebar state: %w", err)
	}
	raw, ok := state.Electron["sidebar-custom-sections-v3"]
	if !ok {
		return AppPartitions{bySession: map[string]model.Partition{}}, nil
	}
	var accounts sidebarByAccount
	if err := json.Unmarshal(raw, &accounts); err != nil {
		return AppPartitions{}, fmt.Errorf("decode Codex App sidebar sections v3: %w", err)
	}
	result := AppPartitions{bySession: make(map[string]model.Partition)}
	accountIDs := orderedSidebarAccounts(accounts, preferredSidebarAccount(state.Electron, accounts))
	prefix := "codex:thread:" + hostID + ":"
	partitions := make(map[string]model.Partition)
	for _, accountID := range accountIDs {
		account := accounts[accountID]
		for _, section := range account.Sections {
			if section.ID == "" {
				continue
			}
			partition := appSectionPartition(accountID, section.ID, section.Name)
			if hostSectionID := strings.TrimSpace(section.HostSectionIDs[hostID]); hostSectionID != "" {
				partition = appHostSectionPartition(hostID, hostSectionID, section.Name)
			}
			// The preferred account is processed first, so its display name wins.
			// Membership from every account is still merged into the same logical
			// host section.
			if existing, ok := partitions[partition.ID]; ok {
				partition = existing
			} else {
				partitions[partition.ID] = partition
			}
			for _, itemKey := range section.ItemKeys {
				if !strings.HasPrefix(itemKey, prefix) {
					continue
				}
				sessionID := strings.TrimPrefix(itemKey, prefix)
				if sessionID == "" {
					continue
				}
				if existing, exists := result.bySession[sessionID]; exists && existing.ID != partition.ID {
					return AppPartitions{}, fmt.Errorf("Codex session %s appears in multiple custom sidebar sections (%s and %s)", sessionID, existing.Key, partition.Key)
				}
				result.bySession[sessionID] = partition
			}
		}
	}
	return result, nil
}

// preferredSidebarAccount chooses whose section name is displayed when Codex
// has retained equivalent sidebar snapshots for multiple signed-in accounts.
// It is deliberately not an isolation boundary: all account snapshots are
// merged below.
func preferredSidebarAccount(electron map[string]json.RawMessage, accounts sidebarByAccount) string {
	if len(accounts) == 0 {
		return ""
	}
	if raw, ok := electron["mcp-extension-sidebar-catalog"]; ok {
		var catalog extensionCatalogState
		if json.Unmarshal(raw, &catalog) == nil {
			if _, exists := accounts[catalog.AccountID]; exists && catalog.AccountID != "" {
				return catalog.AccountID
			}
		}
	}
	if raw, ok := electron["chatgpt-sidebar-state-v1"]; ok {
		var current map[string]json.RawMessage
		if json.Unmarshal(raw, &current) == nil && len(current) == 1 {
			for accountID := range current {
				if _, exists := accounts[accountID]; exists {
					return accountID
				}
			}
		}
	}
	if len(accounts) == 1 {
		for accountID := range accounts {
			return accountID
		}
	}
	return ""
}

func orderedSidebarAccounts(accounts sidebarByAccount, preferred string) []string {
	accountIDs := make([]string, 0, len(accounts))
	for accountID := range accounts {
		accountIDs = append(accountIDs, accountID)
	}
	sort.Strings(accountIDs)
	if preferred == "" {
		return accountIDs
	}
	for i, accountID := range accountIDs {
		if accountID == preferred {
			copy(accountIDs[1:i+1], accountIDs[0:i])
			accountIDs[0] = preferred
			break
		}
	}
	return accountIDs
}

func (s AppPartitions) PartitionFor(sessionID, hostID string) model.Partition {
	if partition, ok := s.bySession[sessionID]; ok {
		partition.UpdatedAt = time.Now()
		return partition
	}
	if hostID == "" {
		hostID = localHostID
	}
	key := "codex-app-private:" + hostID + ":" + sessionID
	return newPartition(key, "Private "+shortID(sessionID), "codex-app-private")
}

func ResolveCodexAppPartition(sessionID string) (model.Partition, error) {
	client, err := codex.Start(io.Discard)
	if err == nil {
		thread, readErr := client.ReadThread(sessionID)
		_ = client.Close()
		if readErr != nil {
			return model.Partition{}, fmt.Errorf("read authoritative Codex section: %w", readErr)
		}
		if thread.SectionKnown {
			return CodexThreadPartition(thread), nil
		}
	} else {
		return model.Partition{}, fmt.Errorf("start Codex section lookup: %w", err)
	}
	snapshot, err := LoadCodexAppPartitions("", localHostID)
	if err != nil {
		return model.Partition{}, err
	}
	return snapshot.PartitionFor(sessionID, localHostID), nil
}

func CodexThreadPartition(thread codex.Thread) model.Partition {
	if thread.Section != nil && strings.TrimSpace(thread.Section.ID) != "" {
		return appHostSectionPartition(localHostID, thread.Section.ID, thread.Section.Name)
	}
	return newPartition("codex-app-private:"+localHostID+":"+thread.ID, "Private "+shortID(thread.ID), "codex-app-private")
}

func appSectionPartition(accountID, sectionID, name string) model.Partition {
	key := "codex-app-section:" + accountID + ":" + sectionID
	if strings.TrimSpace(name) == "" {
		name = "Codex section " + shortID(sectionID)
	}
	return newPartition(key, name, "codex-app-section")
}

func appHostSectionPartition(hostID, sectionID, name string) model.Partition {
	key := "codex-app-host-section:" + hostID + ":" + sectionID
	if strings.TrimSpace(name) == "" {
		name = "Codex section " + shortID(sectionID)
	}
	return newPartition(key, name, "codex-app-section")
}

func newPartition(key, name, kind string) model.Partition {
	now := time.Now()
	return model.Partition{
		ID: "part_" + partitionDigest(key), Name: name, Kind: kind, Key: key,
		CreatedAt: now, UpdatedAt: now,
	}
}

func partitionDigest(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:10])
}

func shortID(value string) string {
	if len(value) > 8 {
		return value[:8]
	}
	return value
}
