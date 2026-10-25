package handlers

import "testing"

func TestSessionMetadataPinned(t *testing.T) {
	meta := []byte(`{"pinned":true,"source":"x"}`)
	if !sessionMetadataBool(meta, "pinned") {
		t.Fatal("expected pinned true")
	}
	merged := mergeSessionMetadataBool(meta, "pinned", false)
	if sessionMetadataBool(merged, "pinned") {
		t.Fatal("expected pinned false after merge")
	}
}
