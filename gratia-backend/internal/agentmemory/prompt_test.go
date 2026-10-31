package agentmemory

import (
	"strings"
	"testing"
)

func TestEnrichSystemPrompt_addsHint(t *testing.T) {
	got := EnrichSystemPrompt("You are a team assistant.")
	if !strings.Contains(got, "memory_query") {
		t.Fatalf("expected memory hint in prompt: %q", got)
	}
}

func TestEnrichSystemPrompt_idempotent(t *testing.T) {
	base := EnrichSystemPrompt("base")
	if EnrichSystemPrompt(base) != base {
		t.Fatal("second enrich should not duplicate hint")
	}
}
