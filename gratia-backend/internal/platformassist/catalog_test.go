package platformassist

import (
	"testing"
)

func TestLoadCatalog(t *testing.T) {
	c, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if c.Agent.Indicator != Indicator {
		t.Fatalf("indicator: got %q", c.Agent.Indicator)
	}
	if len(c.Tools) < 50 {
		t.Fatalf("expected many platform tools, got %d", len(c.Tools))
	}
	if c.Agent.SystemPrompt == "" {
		t.Fatal("missing system_prompt")
	}
	seen := map[string]bool{}
	for _, tool := range c.Tools {
		if tool.Name == "" || tool.Config.Action == "" {
			t.Fatalf("invalid tool entry: %+v", tool)
		}
		if seen[tool.Name] {
			t.Fatalf("duplicate tool %s", tool.Name)
		}
		seen[tool.Name] = true
	}
	if !seen["gm_health"] || !seen["gm_list_buckets"] {
		t.Fatalf("expected core gm_* tools in catalog")
	}
}
