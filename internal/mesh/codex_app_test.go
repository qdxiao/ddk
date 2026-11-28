package mesh

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCodexAppCustomSectionDefinesPartition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	data := []byte(`{"electron-persisted-atom-state":{"sidebar-custom-sections-v3":{"acct":{"sections":[{"id":"section-1","name":"Backend","itemKeys":["codex:thread:local:one","codex:thread:local:two","chatgpt:conversation:x"]}]}}}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := LoadCodexAppPartitions(path, "local")
	if err != nil {
		t.Fatal(err)
	}
	one := snapshot.PartitionFor("one", "local")
	two := snapshot.PartitionFor("two", "local")
	private := snapshot.PartitionFor("three", "local")
	if one.ID != two.ID || one.Name != "Backend" || one.Kind != "codex-app-section" {
		t.Fatalf("section partitions = %#v, %#v", one, two)
	}
	if private.ID == one.ID || private.Kind != "codex-app-private" {
		t.Fatalf("private partition = %#v", private)
	}
}

func TestCodexAppSectionRenameKeepsIdentity(t *testing.T) {
	first := appSectionPartition("acct", "stable-id", "Old")
	second := appSectionPartition("acct", "stable-id", "New")
	if first.ID != second.ID || first.Name == second.Name {
		t.Fatalf("rename changed identity or failed to update name: %#v %#v", first, second)
	}
}

func TestCodexAppRejectsDuplicateSectionMembership(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	data := []byte(`{"electron-persisted-atom-state":{"sidebar-custom-sections-v3":{"acct":{"sections":[{"id":"a","itemKeys":["codex:thread:local:one"]},{"id":"b","itemKeys":["codex:thread:local:one"]}]}}}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCodexAppPartitions(path, "local"); err == nil {
		t.Fatal("expected duplicate membership to fail closed")
	}
}

func TestCodexAppMergesSameHostSectionAcrossAccounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	data := []byte(`{"electron-persisted-atom-state":{
		"mcp-extension-sidebar-catalog":{"accountId":"current"},
		"sidebar-custom-sections-v3":{
			"old-account":{"sections":[{"id":"old","name":"Old name","hostSectionIds":{"local":"host-shared"},"itemKeys":["codex:thread:local:old-session","codex:thread:local:shared"]}]},
			"current":{"sections":[{"id":"new","name":"Current name","hostSectionIds":{"local":"host-shared"},"itemKeys":["codex:thread:local:shared","codex:thread:local:new-session"]}]}
		}}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := LoadCodexAppPartitions(path, "local")
	if err != nil {
		t.Fatal(err)
	}
	want := snapshot.PartitionFor("shared", "local")
	if want.Name != "Current name" || want.Key != "codex-app-host-section:local:host-shared" {
		t.Fatalf("merged partition = %#v", want)
	}
	for _, sessionID := range []string{"old-session", "new-session"} {
		if got := snapshot.PartitionFor(sessionID, "local"); got.ID != want.ID {
			t.Fatalf("%s partition = %#v; want %#v", sessionID, got, want)
		}
	}
}

func TestCodexAppMergesAccountsWithoutCurrentAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	data := []byte(`{"electron-persisted-atom-state":{
		"sidebar-custom-sections-v3":{
			"one":{"sections":[{"id":"old","name":"Shared","hostSectionIds":{"local":"host-shared"},"itemKeys":["codex:thread:local:first"]}]},
			"two":{"sections":[{"id":"new","name":"Shared","hostSectionIds":{"local":"host-shared"},"itemKeys":["codex:thread:local:second"]}]}
		}}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := LoadCodexAppPartitions(path, "local")
	if err != nil {
		t.Fatal(err)
	}
	first := snapshot.PartitionFor("first", "local")
	second := snapshot.PartitionFor("second", "local")
	if first.ID != second.ID || first.Key != "codex-app-host-section:local:host-shared" {
		t.Fatalf("merged partitions = %#v %#v", first, second)
	}
}

func TestCodexAppRejectsDifferentHostSectionsForSameSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	data := []byte(`{"electron-persisted-atom-state":{"sidebar-custom-sections-v3":{
		"one":{"sections":[{"id":"a","hostSectionIds":{"local":"host-a"},"itemKeys":["codex:thread:local:shared"]}]},
		"two":{"sections":[{"id":"b","hostSectionIds":{"local":"host-b"},"itemKeys":["codex:thread:local:shared"]}]}
	}}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCodexAppPartitions(path, "local"); err == nil {
		t.Fatal("expected conflicting logical sections to fail closed")
	}
}

func TestCodexAppHostSectionIdentitySurvivesAccountSwitch(t *testing.T) {
	first := appHostSectionPartition("local", "stable-host-id", "Old")
	second := appHostSectionPartition("local", "stable-host-id", "New")
	if first.ID != second.ID || first.Name == second.Name {
		t.Fatalf("account switch changed identity or failed to update name: %#v %#v", first, second)
	}
}
