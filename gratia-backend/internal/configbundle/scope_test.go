package configbundle

import (
	"strings"
	"testing"
)

func sampleInventory() Inventory {
	return Inventory{
		AppSettings: &AppSettingsDef{LogLevel: "info", BrandingName: "Acme"},
		LLMs: []LLMDef{
			{Name: "flash", Provider: "openrouter", ModelName: "gemini", APIKey: "sk-or-v1-ABCDEFGHIJKLMNOPQRSTUV", Enabled: true},
			{Name: "embed", Provider: "openrouter", ModelName: "embed", Enabled: true},
		},
		Agents: []AgentDef{
			{
				Indicator:  "helpdesk",
				Name:       "Helpdesk",
				AgentType:  "leaf",
				LLMName:    "flash",
				Knowledge:  []string{"faq"},
				Tools:      []string{"search_docs"},
				ToolGroups: []string{"support"},
				Enabled:    true,
			},
			{Indicator: "other", Name: "Other", AgentType: "leaf", LLMName: "flash", Enabled: true},
		},
		Tools: []ToolDef{
			{Name: "search_docs", ToolType: "custom", Group: "support", Enabled: true},
			{Name: "gm_health", ToolType: "platform", Enabled: true},
			{Name: "calc", ToolType: "custom", Group: "support", Enabled: true},
		},
		ToolGroups: []ToolGroupDef{
			{Name: "Support", Slug: "support"},
			{Name: "Ungrouped", Slug: "ungrouped", IsSystem: true},
			{Name: "Platform Read", Slug: "gratia-platform-read", IsSystem: true},
		},
		MCPServers: []MCPServerDef{{Name: "poc", URL: "http://mcp.local/mcp", Enabled: true}},
		Sandboxes: []SandboxDef{
			{Name: "poc-python", RuntimeLanguage: "python", MCPServerName: "poc", Commands: []SandboxCommandDef{
				{Name: "add", SourceCode: "def execute(i): return i", Enabled: true},
			}},
		},
		Knowledge: []KnowledgeDef{
			{Name: "faq", SourceType: "files", EmbeddingLLM: "embed"},
			{Name: "other-kb", SourceType: "files"},
		},
		Datasources: []DatasourceDef{
			{Name: "pg-main", Kind: "postgres", Config: map[string]interface{}{
				"host": "db.internal", "password": "s3cret",
			}},
		},
	}
}

func TestNormalizeScope(t *testing.T) {
	_, err := NormalizeScope(Scope{})
	if err == nil {
		t.Fatal("expected error on empty scope")
	}
	types, err := NormalizeScope(Scope{Exclude: []ResourceType{TypeLLMs, TypeAppSettings}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range types {
		if tp == TypeLLMs || tp == TypeAppSettings {
			t.Fatalf("excluded type still present: %s", tp)
		}
	}
	types, err = NormalizeScope(Scope{Include: []ResourceType{TypeAgents, TypeTools}})
	if err != nil {
		t.Fatal(err)
	}
	if len(types) != 2 {
		t.Fatalf("want 2 types, got %v", types)
	}
}

func TestResolveSelection_ExcludeLLMsNoDeps(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{
		Exclude:             []ResourceType{TypeLLMs, TypeAppSettings},
		IncludeDependencies: false,
	}
	sel, err := ResolveSelection(inv, scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.LLMs) != 0 {
		t.Fatalf("expected no llms, got %v", sel.LLMs)
	}
	if !sel.Agents["helpdesk"] {
		t.Fatal("expected helpdesk agent")
	}
}

func TestResolveSelection_DepsPullLLM(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{
		Include:             []ResourceType{TypeAgents},
		Filters:             map[string][]string{string(TypeAgents): {"helpdesk"}},
		IncludeDependencies: true,
	}
	sel, err := ResolveSelection(inv, scope)
	if err != nil {
		t.Fatal(err)
	}
	if !sel.LLMs["flash"] {
		t.Fatal("deps should pull llm flash")
	}
	if !sel.Knowledge["faq"] {
		t.Fatal("deps should pull knowledge faq")
	}
	if !sel.Tools["search_docs"] {
		t.Fatal("deps should pull tool")
	}
	if sel.Agents["other"] {
		t.Fatal("filter should exclude other agent")
	}
}

func TestResolveSelection_ToolsPack(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{
		Include:             []ResourceType{TypeTools, TypeToolGroups},
		Filters:             map[string][]string{string(TypeToolGroups): {"support"}},
		IncludeDependencies: true,
	}
	sel, err := ResolveSelection(inv, scope)
	if err != nil {
		t.Fatal(err)
	}
	if !sel.ToolGroups["support"] {
		t.Fatal("want support group")
	}
	if sel.Tools["gm_health"] {
		t.Fatal("gm_* should be excluded by default")
	}
	// tools filter empty → all non-platform tools; deps from selected tools pull groups
	filtered := ApplySelection(inv, sel)
	if len(filtered.ToolGroups) != 1 || filtered.ToolGroups[0].Slug != "support" {
		t.Fatalf("tool groups: %+v", filtered.ToolGroups)
	}
}

func TestModeA_NoSecretsInPack(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{Exclude: []ResourceType{TypeAppSettings}}
	b, data, err := SelectAndPack(inv, scope, SecretsOmit, "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	if b.Manifest.SecretsMode != SecretsOmit {
		t.Fatalf("mode=%s", b.Manifest.SecretsMode)
	}
	if strings.Contains(string(data), "s3cret") || strings.Contains(string(data), "sk-or-v1-ABCDEFGHIJKLMNOPQRSTUV") {
		t.Fatal("secret leaked into packed archive")
	}
	files, err := Unpack(data)
	if err != nil {
		t.Fatal(err)
	}
	foundLLM := false
	for p, body := range files {
		if strings.Contains(p, "/llms/") {
			foundLLM = true
			if strings.Contains(string(body), "api_key:") && strings.Contains(string(body), "sk-") {
				t.Fatalf("api_key still present in %s:\n%s", p, body)
			}
		}
		if strings.Contains(p, "/datasources/") && strings.Contains(string(body), "password:") {
			t.Fatalf("password in %s:\n%s", p, body)
		}
	}
	if !foundLLM {
		t.Fatal("expected llm yaml in pack")
	}
}

func TestPackRoundtrip(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{Include: []ResourceType{TypeAgents, TypeTools, TypeToolGroups, TypeLLMs, TypeKnowledge}}
	scope.Filters = map[string][]string{string(TypeAgents): {"helpdesk"}}
	scope.IncludeDependencies = true
	_, data, err := SelectAndPack(inv, scope, SecretsOmit, "2.0.0-dev", "")
	if err != nil {
		t.Fatal(err)
	}
	files, err := Unpack(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files[BundleRoot+"/manifest.yaml"]; !ok {
		t.Fatal("missing manifest")
	}
	if _, ok := files[BundleRoot+"/agents/helpdesk.yaml"]; !ok {
		t.Fatalf("missing agent file; got %v", keys(files))
	}
	if _, ok := files[BundleRoot+"/llms/flash.yaml"]; !ok {
		t.Fatal("missing dep llm")
	}
	// second pack of same inventory+scope should be stable path set
	_, data2, err := SelectAndPack(inv, scope, SecretsOmit, "2.0.0-dev", "")
	if err != nil {
		t.Fatal(err)
	}
	files2, err := Unpack(data2)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(files2) {
		t.Fatalf("file count drift %d vs %d", len(files), len(files2))
	}
}

func TestLintSecretLeaks(t *testing.T) {
	err := LintSecretLeaks(map[string][]byte{
		"x.yaml": []byte("api_key: sk-abcdefghijklmnopqrstuvwxyz1234\n"),
	})
	if err == nil {
		t.Fatal("expected leak error")
	}
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
