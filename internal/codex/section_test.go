package codex

import (
	"encoding/json"
	"testing"
)

func TestSectionPresence(t *testing.T) {
	for _, tc := range []struct {
		data   string
		known  bool
		shared bool
	}{
		{`{"id":"a"}`, false, false},
		{`{"id":"a","section":null}`, true, false},
		{`{"id":"a","section":{"id":"s","name":"test"}}`, true, true},
	} {
		var thread Thread
		if err := json.Unmarshal([]byte(tc.data), &thread); err != nil {
			t.Fatal(err)
		}
		if thread.SectionKnown != tc.known || (thread.Section != nil) != tc.shared {
			t.Fatalf("incorrect section decode: %#v", thread)
		}
	}
}
