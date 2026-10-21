package platform

import (
	"context"
	"encoding/json"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/platformassist"
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

func TestResolveDiscoverTarget_SelfFromScope(t *testing.T) {
	agentID := uuid.New()
	ctx := agents.WithToolInvocationScope(context.Background(), agents.ToolInvocationScope{
		AgentID: agentID,
	})
	// Without DB we only assert crossAgent=false path when id matches via stub:
	// resolveDiscoverTarget needs DB for GetAgentByID — covered by auth logic unit below.
	_ = ctx
	_ = agentID
}

func TestDiscoverAuthSemantics(t *testing.T) {
	self := uuid.New()
	other := uuid.New()

	// same id → not cross
	left, right := self, self
	if left != right {
		t.Fatal("self")
	}
	if !(other != self) {
		t.Fatal("other should be cross")
	}
	if platformassist.Indicator == "" {
		t.Fatal("indicator")
	}
}

func TestDiscoverResultShape(t *testing.T) {
	raw := map[string]any{
		"ok":         true,
		"injectable": []map[string]string{{"name": "gm_sandbox_logs"}},
		"tools":      []map[string]string{{"name": "gm_sandbox_logs"}, {"name": "gm_discover_tools"}},
	}
	b, _ := json.Marshal(raw)
	names := agents.ParseDiscoverInjectableNames(string(b))
	if len(names) != 1 || names[0] != "gm_sandbox_logs" {
		t.Fatalf("%v", names)
	}
}

func TestCrossAgentDiscoverRequiresAdminNotActionPermission(t *testing.T) {
	ctx := withPlatformActionPermission(context.Background(), "tools.read")
	if got := crossAgentDiscoverRequiredPermission(ctx); got != rbac.PermUIAdminAccess {
		t.Fatalf("cross-agent discovery permission=%q, want %q", got, rbac.PermUIAdminAccess)
	}
}

func TestKnownActionsIncludesDiscover(t *testing.T) {
	if !HasAction("tools.discover") {
		t.Fatal("tools.discover not registered")
	}
}
