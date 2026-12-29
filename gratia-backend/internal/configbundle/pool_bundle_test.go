package configbundle

import (
	"testing"

	"github.com/google/uuid"
)

func TestExportPoolExtraAndDependencyExpansion(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	idToName := map[uuid.UUID]string{
		id1: "azure-gpt5",
		id2: "openai-gpt5",
	}
	extra := map[string]interface{}{
		"gm": map[string]interface{}{
			"type": "llm",
			"route": map[string]interface{}{
				"strategy": "priority",
				"members": []map[string]interface{}{
					{"llm_id": id1.String(), "enabled": true, "reasoning_effort": "none"},
					{"llm_id": id1.String(), "enabled": true, "reasoning_effort": "high"},
					{"llm_id": id2.String(), "enabled": true, "weight": 2},
				},
				"pinned_llm_id": id1.String(),
			},
		},
	}
	exported := exportPoolExtra(extra, idToName)
	def := LLMDef{Name: "pool-prod", Provider: "gratia", ModelName: "pool-prod", Enabled: true, Extra: exported}
	names := poolMemberNamesFromDef(def)
	if len(names) != 3 || names[0] != "azure-gpt5" || names[2] != "openai-gpt5" {
		t.Fatalf("unexpected exported member names: %v", names)
	}

	// Dependency expansion when pool is selected must include its member LLMs.
	inv := Inventory{
		LLMs: []LLMDef{
			{Name: "azure-gpt5", Provider: "azure", ModelName: "gpt-5", Enabled: true},
			{Name: "openai-gpt5", Provider: "openai", ModelName: "gpt-5", Enabled: true},
			def,
		},
	}
	sel, err := ResolveSelection(inv, Scope{
		Include:             []ResourceType{TypeLLMs},
		Filters:             map[string][]string{string(TypeLLMs): {"pool-prod"}},
		IncludeDependencies: true,
	})
	if err != nil {
		t.Fatalf("ResolveScope: %v", err)
	}
	if !sel.LLMs["azure-gpt5"] || !sel.LLMs["openai-gpt5"] {
		t.Fatalf("expected pool members in expanded selection, got: %v", sel.LLMs)
	}
}

func TestExportPoolExtra_AutoStrategyIncludesSelectorAndDescriptions(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	selID := uuid.New()
	idToName := map[uuid.UUID]string{
		id1:   "fast-mini",
		id2:   "strong-pro",
		selID: "tiny-router",
	}
	extra := map[string]interface{}{
		"gm": map[string]interface{}{
			"type": "llm",
			"route": map[string]interface{}{
				"strategy":            "auto",
				"selector_llm_id":     selID.String(),
				"selector_timeout_ms": 600,
				"members": []map[string]interface{}{
					{"llm_id": id1.String(), "enabled": true, "description": "Simple FAQ and summaries"},
					{"llm_id": id2.String(), "enabled": true, "description": "Complex SQL and coding"},
				},
			},
		},
	}
	exported := exportPoolExtra(extra, idToName)
	gm := exported["gm"].(map[string]interface{})
	route := gm["route"].(map[string]interface{})
	if route["selector_llm"] != "tiny-router" {
		t.Fatalf("expected selector_llm=tiny-router, got %v", route["selector_llm"])
	}
	if route["selector_timeout_ms"] != 600 {
		t.Fatalf("expected selector_timeout_ms=600, got %v", route["selector_timeout_ms"])
	}
	members := route["members"].([]map[string]any)
	if members[0]["description"] != "Simple FAQ and summaries" || members[1]["description"] != "Complex SQL and coding" {
		t.Fatalf("expected member descriptions preserved, got %+v", members)
	}

	def := LLMDef{Name: "pool-auto", Provider: "gratia", ModelName: "pool-auto", Enabled: true, Extra: exported}
	inv := Inventory{
		LLMs: []LLMDef{
			{Name: "fast-mini", Provider: "azure", ModelName: "gpt-5-mini", Enabled: true},
			{Name: "strong-pro", Provider: "azure", ModelName: "gpt-5", Enabled: true},
			{Name: "tiny-router", Provider: "azure", ModelName: "gpt-5-nano", Enabled: true},
			def,
		},
	}
	sel, err := ResolveSelection(inv, Scope{
		Include:             []ResourceType{TypeLLMs},
		Filters:             map[string][]string{string(TypeLLMs): {"pool-auto"}},
		IncludeDependencies: true,
	})
	if err != nil {
		t.Fatalf("ResolveSelection: %v", err)
	}
	if !sel.LLMs["fast-mini"] || !sel.LLMs["strong-pro"] || !sel.LLMs["tiny-router"] {
		t.Fatalf("expected members and selector_llm in expanded dependencies, got %v", sel.LLMs)
	}
}
