package contextpolicy

import (
	"strings"
	"testing"
)

func TestFilterToolsLargeCatalog(t *testing.T) {
	const n = 60
	metas := make([]ToolMeta, n)
	for i := 0; i < n; i++ {
		metas[i] = ToolMeta{
			Name:        "gm_tool_" + strings.Repeat("x", i%5),
			Description: "generic tool",
		}
	}
	metas[0] = ToolMeta{Name: "gm_health", Description: "health check"}
	metas[1] = ToolMeta{Name: "gm_discover_tools", Description: "discover tools by query"}
	metas[10] = ToolMeta{Name: "gm_sandbox_logs", Description: "fetch sandbox container logs tail"}
	metas[11] = ToolMeta{Name: "gm_list_jobs", Description: "list background jobs failed retry"}
	pol := &Policy{
		ToolRetrieval: ToolRetrievalSemantic,
		ToolCore:      []string{"gm_health"},
		ToolTopK:      5,
	}
	always := map[string]struct{}{"gm_discover_tools": {}}
	idxs := FilterTools(metas, "sandbox logs failed jobs", pol, always)
	if len(idxs) == 0 {
		t.Fatal("expected matches")
	}
	names := map[string]bool{}
	for _, i := range idxs {
		names[metas[i].Name] = true
	}
	for _, need := range []string{"gm_health", "gm_discover_tools", "gm_sandbox_logs"} {
		if !names[need] {
			t.Fatalf("missing %s in %v", need, names)
		}
	}
	if len(idxs) > pol.ToolTopK+len(pol.ToolCore)+len(always)+2 {
		t.Fatalf("too many tools selected: %d", len(idxs))
	}
}
