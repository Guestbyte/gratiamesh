package contextpolicy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Spanish queries used to flood tool_top_k with gm_delete_* via substring "de".
func TestFilterToolsSpanishStorageNotDeleteNoise(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	raw, err := os.ReadFile(filepath.Join(root, "internal/platformassist/catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cat struct {
		Tools []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"tools"`
		Agent struct {
			ContextPolicy json.RawMessage `json:"context_policy"`
		} `json:"agent"`
	}
	if err := json.Unmarshal(raw, &cat); err != nil {
		t.Fatal(err)
	}
	pol, err := Parse(cat.Agent.ContextPolicy)
	if err != nil {
		t.Fatal(err)
	}
	metas := make([]ToolMeta, len(cat.Tools))
	for i, tool := range cat.Tools {
		metas[i] = ToolMeta{Name: tool.Name, Description: tool.Description}
	}
	always := map[string]struct{}{"gm_discover_tools": {}}
	idxs := FilterTools(metas, "lista los buckets de storage seaweed", pol, always)
	core := map[string]struct{}{}
	for _, n := range pol.ToolCore {
		core[n] = struct{}{}
	}
	var extras []string
	var hasBuckets bool
	deleteExtras := 0
	for _, i := range idxs {
		n := metas[i].Name
		if n == "gm_list_buckets" {
			hasBuckets = true
		}
		if _, ok := core[n]; ok {
			continue
		}
		if n == "gm_discover_tools" {
			continue
		}
		extras = append(extras, n)
		if len(n) >= 10 && n[:10] == "gm_delete_" {
			deleteExtras++
		}
	}
	if !hasBuckets {
		t.Fatalf("expected gm_list_buckets in active set; extras=%v", extras)
	}
	if deleteExtras > 2 {
		t.Fatalf("Spanish stopwords failed: too many gm_delete_* in top-k extras (%d): %v", deleteExtras, extras)
	}
}
