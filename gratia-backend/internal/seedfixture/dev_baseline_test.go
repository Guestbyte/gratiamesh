package seedfixture

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// DevBaselinePath resolves fixtures/seed/dev-baseline.json from any test cwd under gratia-backend.
func DevBaselinePath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	p := filepath.Join(root, "fixtures", "seed", "dev-baseline.json")
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("seed fixture: %v", err)
	}
	return p
}

// TestDevBaseline_Phase0PoC validates the seed contract for Fase 0 closure (no live cluster).
func TestDevBaseline_Phase0PoC(t *testing.T) {
	raw, err := os.ReadFile(DevBaselinePath(t))
	if err != nil {
		t.Fatal(err)
	}
	var seed struct {
		Sandboxes []struct {
			Name     string `json:"name"`
			Commands []struct {
				Name       string `json:"name"`
				SourceCode string `json:"source_code"`
			} `json:"commands"`
		} `json:"sandboxes"`
		MCPServers []struct {
			Name string `json:"name"`
		} `json:"mcp_servers"`
		Tools []struct {
			Name     string `json:"name"`
			ToolType string `json:"tool_type"`
			Config   struct {
				MCPServerName string `json:"mcp_server_name"`
				MCPToolName   string `json:"mcp_tool_name"`
			} `json:"config"`
		} `json:"tools"`
		Agents []struct {
			Indicator string `json:"indicator"`
		} `json:"agents"`
		AgentTools []struct {
			AgentIndicator string   `json:"agent_indicator"`
			Tools          []string `json:"tools"`
			ToolGroups     []string `json:"tool_groups"`
		} `json:"agent_tools"`
	}
	if err := json.Unmarshal(raw, &seed); err != nil {
		t.Fatalf("decode seed: %v", err)
	}

	var pocCommands []struct {
		Name       string
		SourceCode string
	}
	for _, sb := range seed.Sandboxes {
		if sb.Name == "poc-python" {
			for _, c := range sb.Commands {
				pocCommands = append(pocCommands, struct {
					Name       string
					SourceCode string
				}{c.Name, c.SourceCode})
			}
			break
		}
	}
	if len(pocCommands) == 0 {
		t.Fatal("missing sandboxes[].name poc-python (runner snapshot API needs this row)")
	}
	cmdNames := map[string]bool{}
	for _, c := range pocCommands {
		cmdNames[c.Name] = true
		if c.SourceCode == "" {
			t.Fatalf("command %q missing source_code", c.Name)
		}
	}
	for _, want := range []string{"add", "fetch_post"} {
		if !cmdNames[want] {
			t.Fatalf("poc-python missing command %q", want)
		}
	}

	hasMCP := false
	for _, m := range seed.MCPServers {
		if m.Name == "poc-python" {
			hasMCP = true
		}
	}
	if !hasMCP {
		t.Fatal("missing mcp_servers[].name poc-python")
	}

	toolNames := map[string]bool{}
	pocToolNames := map[string]bool{}
	for _, tool := range seed.Tools {
		if tool.ToolType != "mcp" {
			continue
		}
		toolNames[tool.Name] = true
		if tool.Config.MCPServerName == "poc-python" {
			pocToolNames[tool.Name] = true
		}
	}
	for _, want := range []string{"add", "fetch_post"} {
		if !pocToolNames[want] {
			t.Fatalf("missing poc-python tools[].name %q", want)
		}
	}

	hasPocEcho := false
	for _, a := range seed.Agents {
		if a.Indicator == "poc-echo" {
			hasPocEcho = true
		}
	}
	if !hasPocEcho {
		t.Fatal("missing agents[].indicator poc-echo")
	}

	var binding []string
	for _, b := range seed.AgentTools {
		if b.AgentIndicator == "poc-echo" {
			binding = b.Tools
		}
	}
	if len(binding) != 2 {
		t.Fatalf("poc-echo agent_tools=%v want [add fetch_post]", binding)
	}

	for _, wantSB := range []string{"poc-nodejs", "poc-go"} {
		found := false
		for _, sb := range seed.Sandboxes {
			if sb.Name != wantSB {
				continue
			}
			found = true
			names := map[string]bool{}
			for _, c := range sb.Commands {
				names[c.Name] = true
				if c.SourceCode == "" {
					t.Fatalf("%s command %q missing source_code", wantSB, c.Name)
				}
			}
			for _, want := range []string{"add", "sum", "fetch_post"} {
				if !names[want] {
					t.Fatalf("%s missing command %q", wantSB, want)
				}
			}
		}
		if !found {
			t.Fatalf("missing sandboxes[].name %s", wantSB)
		}
	}
	for _, wantTool := range []string{"add_nodejs", "sum_nodejs", "fetch_post_nodejs", "add_go", "sum_go", "fetch_post_go"} {
		if !toolNames[wantTool] {
			t.Fatalf("missing tools[].name %q", wantTool)
		}
	}
	for _, wantAgent := range []string{"poc-echo-nodejs", "poc-echo-go"} {
		ok := false
		for _, a := range seed.Agents {
			if a.Indicator == wantAgent {
				ok = true
			}
		}
		if !ok {
			t.Fatalf("missing agents[].indicator %s", wantAgent)
		}
	}
}
