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
	if !strings.Contains(prompt, "pick exactly ONE sub-agent") {
		t.Fatalf("expected delegation instruction: %q", prompt)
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
