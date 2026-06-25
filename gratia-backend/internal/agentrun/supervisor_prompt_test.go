package agentrun

import (
	"strings"
	"testing"

	"gratia/internal/agents"
)

func TestBuildSupervisorSystemPromptListsDelegates(t *testing.T) {
	prompt := buildSupervisorSystemPrompt("Route wisely.", []agents.Tool{
		{Name: "call_agent_toyota", Description: "Toyota specialist"},
	})
	if !strings.Contains(prompt, "call_agent_toyota") {
		t.Fatalf("expected delegate tool in prompt: %q", prompt)
	}
	// The router workflow must instruct delegation exactly once per turn
	// (the rest is prose) so it does not loop calling sub-agents.
	for _, want := range []string{
		"delegate",
		"ONE sub-agent",
		"summarize",
		"Do NOT call any sub-agent a second time",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q. full prompt:\n%s", want, prompt)
		}
	}
}

func TestBuildSupervisorSystemPromptNoDelegates(t *testing.T) {
	prompt := buildSupervisorSystemPrompt("Only me.", []agents.Tool{
		{Name: "search_knowledge", Description: "search"},
	})
	if prompt != "Only me." {
		t.Fatalf("expected unchanged prompt, got %q", prompt)
	}
}