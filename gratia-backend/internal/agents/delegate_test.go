package agents

import (
	"strings"
	"testing"
)

func TestDelegateToolSlugPrefersDisplayName(t *testing.T) {
	got := DelegateToolSlug("Sofia_Open_Agent", "e2e-agent-1779063355201-copy")
	if got != "sofia_open_agent" {
		t.Fatalf("got %q", got)
	}
	got = DelegateToolSlug("Toyota", "e2e-agent-1779063355201")
	if got != "toyota" {
		t.Fatalf("got %q", got)
	}
}

func TestCallAgentToolNameForAgent(t *testing.T) {
	if got := CallAgentToolNameForAgent("Toyota", "e2e-agent-1779063355201"); got != "call_agent_toyota" {
		t.Fatalf("got %q", got)
	}
	if got := CallAgentToolNameForAgent("Sofia_Open_Agent", "e2e-agent-copy"); got != "call_agent_sofia_open_agent" {
		t.Fatalf("got %q", got)
	}
}

func TestDelegateToolDescription(t *testing.T) {
	desc := DelegateToolDescription("Toyota", "Toyota Corolla manual")
	if !strings.Contains(desc, "Toyota") || !strings.Contains(desc, "Corolla") || !strings.Contains(desc, "ONLY") {
		t.Fatalf("unexpected description: %q", desc)
	}
}
