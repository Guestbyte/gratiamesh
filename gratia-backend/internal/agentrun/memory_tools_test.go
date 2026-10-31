package agentrun

import (
	"testing"

	"gratia/internal/agents"
)

func TestHasMemoryTools(t *testing.T) {
	if hasMemoryTools(nil) {
		t.Fatal("nil list")
	}
	if hasMemoryTools([]agents.Tool{{Name: "search_knowledge"}}) {
		t.Fatal("search_knowledge alone")
	}
	if !hasMemoryTools([]agents.Tool{{Name: "memory_query__happy-1"}}) {
		t.Fatal("expected memory_query prefix")
	}
}
