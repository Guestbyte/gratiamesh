package agentrun

import (
	"context"
	"fmt"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/db"
)

func TestFilterCatalogToolsSoftSemanticWhenOffAndLarge(t *testing.T) {
	catalog := make([]catalogItem, largeCatalogNoRAG+5)
	for i := range catalog {
		catalog[i] = catalogItem{
			tool: agents.Tool{
				Name:        fmt.Sprintf("gm_tool_%d", i),
				Description: "generic platform tool",
			},
		}
	}
	catalog[3].tool = agents.Tool{Name: "gm_list_buckets", Description: "List object storage buckets seaweed s3"}
	agent := db.GratiaAgent{
		ContextPolicy: []byte(`{"tool_retrieval":"off","tool_top_k":5}`),
	}
	out := filterCatalogTools(context.Background(), nil, catalog, agent, "lista buckets de storage seaweed")
	if len(out) >= len(catalog) {
		t.Fatalf("expected soft semantic filter, got all %d tools", len(out))
	}
	have := false
	for _, tool := range out {
		if tool.Name == "gm_list_buckets" {
			have = true
			break
		}
	}
	if !have {
		t.Fatalf("expected gm_list_buckets in filtered set (%d tools)", len(out))
	}
}

func TestMaxActiveToolsForGrowsWithCore(t *testing.T) {
	tools := make([]agents.Tool, 40)
	n := maxActiveToolsFor(tools, nil)
	if n < 40+8 {
		t.Fatalf("expected headroom above initial set, got %d", n)
	}
}
