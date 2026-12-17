package agentmemory

import (
	"strings"
	"testing"
)

func TestEnrichSystemPrompt_readOnly(t *testing.T) {
	got := EnrichSystemPrompt("You are a team assistant.", false)
	if !strings.Contains(got, "memory_query") {
		t.Fatalf("expected memory hint in prompt: %q", got)
	}
	if !strings.Contains(got, "Read-only memory access") {
		t.Fatalf("expected read-only hint: %q", got)
	}
	if strings.Contains(got, "You have write access") {
		t.Fatalf("read-only prompt must not claim write access: %q", got)
	}
}

func TestEnrichSystemPrompt_write(t *testing.T) {
	got := EnrichSystemPrompt("You are a team assistant.", true)
	if !strings.Contains(got, "You have write access") {
		t.Fatalf("expected write hint: %q", got)
	}
	if strings.Contains(got, "Read-only memory access") {
		t.Fatalf("write prompt must not claim read-only: %q", got)
	}
}

func TestEnrichSystemPrompt_idempotent(t *testing.T) {
	base := EnrichSystemPrompt("base", false)
	if EnrichSystemPrompt(base, false) != base {
		t.Fatal("second enrich should not duplicate hint")
	}
}
