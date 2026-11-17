package agentrun

import (
	"context"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestBuildToolsetLeafHasNoDelegateTools(t *testing.T) {
	toolList, _, subAgents := BuildToolset(context.Background(), nil, db.GratiaAgent{
		ID:        uuid.New(),
		AgentType: agents.TypeLeaf,
	}, nil, nil, uuid.Nil, "")

	for _, tool := range toolList {
		if len(tool.Name) > 11 && tool.Name[:11] == "call_agent_" {
			t.Fatalf("leaf agent should not expose delegate tools, got %q", tool.Name)
		}
	}
	if len(subAgents) != 0 {
		t.Fatalf("expected no sub-agents for leaf, got %d", len(subAgents))
	}
}

func TestApplyToolPolicy_DenyAndAllow(t *testing.T) {
	in := []agents.Tool{{Name: "add"}, {Name: "search_knowledge"}, {Name: "gm_delete_agent"}}
	out := applyToolPolicy(in, []byte(`{"allow":["add","search_knowledge"],"deny":["add"]}`))
	if len(out) != 1 || out[0].Name != "search_knowledge" {
		t.Fatalf("got %#v", out)
	}
}
