package agentrun

import (
	"context"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/db"
)

func TestFilterCatalogToolsKeepsSettingsOnShortConfirm(t *testing.T) {
	catalog := []catalogItem{
		{tool: agents.Tool{Name: "gm_health", Description: "health"}},
		{tool: agents.Tool{Name: "gm_get_app_settings", Description: "Get instance app settings display name token quotas"}},
		{tool: agents.Tool{Name: "gm_update_app_settings", Description: "Patch app settings app_display_name confirm"}},
		{tool: agents.Tool{Name: "gm_list_agents", Description: "list agents"}},
		{tool: agents.Tool{Name: "gm_create_user", Description: "create user"}},
	}
	agent := db.GratiaAgent{
		ContextPolicy: []byte(`{
			"tool_retrieval":"semantic",
			"tool_core":["gm_health","gm_get_app_settings","gm_update_app_settings"],
			"tool_top_k":2
		}`),
	}
	out := filterCatalogTools(context.Background(), nil, catalog, agent, "si")
	names := map[string]bool{}
	for _, tool := range out {
		names[tool.Name] = true
	}
	for _, need := range []string{"gm_get_app_settings", "gm_update_app_settings"} {
		if !names[need] {
			t.Fatalf("query %q missing %s; got %v", "si", need, names)
		}
	}
}
