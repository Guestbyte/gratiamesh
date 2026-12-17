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

func TestHasMemoryWriteTools(t *testing.T) {
	if hasMemoryWriteTools(nil) {
		t.Fatal("nil list")
	}
	if hasMemoryWriteTools([]agents.Tool{{Name: "memory_query__happy-1"}}) {
		t.Fatal("query alone is not write")
	}
	if !hasMemoryWriteTools([]agents.Tool{{Name: "memory_write_page__happy-1"}}) {
		t.Fatal("expected memory_write_page prefix")
	}
}
