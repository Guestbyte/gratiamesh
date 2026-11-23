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
	for _, want := range []string{
		"Route each user question",
		"exactly ONE specialist",
		"Never call a second specialist",
		"Specialists:",
		"Toyota specialist",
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
