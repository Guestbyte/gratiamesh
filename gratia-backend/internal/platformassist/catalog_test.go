package platformassist

import (
	"encoding/json"
	"strings"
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
	if !seen["gm_discover_datasource_data_products"] {
		t.Fatal("expected gm_discover_datasource_data_products in catalog")
	}
	if !seen["gm_health"] || !seen["gm_list_buckets"] {
		t.Fatalf("expected core gm_* tools in catalog")
	}
	if !seen["gm_get_app_settings"] || !seen["gm_update_app_settings"] {
		t.Fatal("expected gm_get_app_settings and gm_update_app_settings in catalog")
	}
	var getAction, updateAction string
	for _, tool := range c.Tools {
		switch tool.Name {
		case "gm_get_app_settings":
			getAction = tool.Config.Action
		case "gm_update_app_settings":
			updateAction = tool.Config.Action
		}
	}
	if getAction != "settings.get" || updateAction != "settings.update" {
		t.Fatalf("settings actions: get=%q update=%q", getAction, updateAction)
	}
	haveRead, haveWrite := false, false
	for _, g := range c.ToolGroups {
		if g == "gratia-platform-read" {
			haveRead = true
		}
		if g == "gratia-platform-write" {
			haveWrite = true
		}
	}
	if !haveRead || !haveWrite {
		t.Fatalf("assistant tool_groups=%v", c.ToolGroups)
	}
	if !seen["gm_get_sandbox_command"] || !seen["gm_sandbox_runtime_stats"] {
		t.Fatal("expected sandbox command/runtime platform tools in catalog")
	}
	if !seen["gm_create_sandbox_command"] || !seen["gm_test_sandbox_command"] {
		t.Fatal("expected sandbox command write/test tools in catalog")
	}
	if !seen["gm_emit_webhook_event"] || !seen["gm_webhooks_summary"] || !seen["gm_list_webhook_subscriptions"] {
		t.Fatal("expected webhook platform tools in catalog")
	}
	if !seen["gm_list_tool_http_endpoints"] || !seen["gm_get_tool_http"] || !seen["gm_update_tool_http"] {
		t.Fatal("expected tool HTTP platform tools in catalog")
	}
	if !seen["gm_token_quota_status"] || !seen["gm_check_token_quota"] {
		t.Fatal("expected FinOps quota platform tools in catalog")
	}
	if !seen["gm_alerts_status"] || !seen["gm_list_alert_rules"] || !seen["gm_update_alert_rules"] ||
		!seen["gm_list_alert_firings"] || !seen["gm_get_alert_firing"] ||
		!seen["gm_delete_alert_firings"] || !seen["gm_test_alert_channel"] {
		t.Fatal("expected alert gm_* tools in catalog")
	}
	if !seen["gm_list_glossary"] || !seen["gm_get_glossary"] || !seen["gm_create_glossary"] ||
		!seen["gm_update_glossary"] || !seen["gm_publish_glossary"] || !seen["gm_delete_glossary"] {
		t.Fatal("expected glossary gm_* tools in catalog")
	}
	if !seen["gm_list_data_products"] || !seen["gm_get_data_product"] || !seen["gm_certify_data_product"] ||
		!seen["gm_reject_data_product"] || !seen["gm_run_knowledge_di"] ||
		!seen["gm_accept_data_product_pending_field"] || !seen["gm_reject_data_product_pending_field"] ||
		!seen["gm_create_data_product"] || !seen["gm_link_knowledge_data_product"] || !seen["gm_materialize_data_product"] {
		t.Fatal("expected Data Intelligence / data product gm_* tools in catalog")
	}
	if !seen["gm_runtime_snapshot"] || !seen["gm_prometheus_query"] {
		t.Fatal("expected gm_runtime_snapshot and gm_prometheus_query in catalog")
	}
	var runtimeAction, promAction string
	for _, tool := range c.Tools {
		switch tool.Name {
		case "gm_runtime_snapshot":
			runtimeAction = tool.Config.Action
		case "gm_prometheus_query":
			promAction = tool.Config.Action
		}
	}
	if runtimeAction != "metrics.runtime_snapshot" || promAction != "metrics.prometheus_query" {
		t.Fatalf("runtime/prom actions: %q %q", runtimeAction, promAction)
	}
	if !seen["gm_discover_tools"] {
		t.Fatal("expected gm_discover_tools in catalog")
	}
	var discoverAction string
	for _, tool := range c.Tools {
		if tool.Name == "gm_discover_tools" {
			discoverAction = tool.Config.Action
		}
	}
	if discoverAction != "tools.discover" {
		t.Fatalf("discover action=%q", discoverAction)
	}
	if !strings.Contains(c.Agent.SystemPrompt, "gm_get_app_settings") {
		t.Fatal("system_prompt should mention gm_get_app_settings")
	}
	if !strings.Contains(c.Agent.SystemPrompt, "gm_token_quota_status") {
		t.Fatal("system_prompt should mention gm_token_quota_status")
	}
	if !strings.Contains(c.Agent.SystemPrompt, "gm_discover_tools") {
		t.Fatal("system_prompt should mention gm_discover_tools")
	}
	if !strings.Contains(c.Agent.SystemPrompt, "gm_get_sandbox_command") {
		t.Fatal("system_prompt should mention gm_get_sandbox_command")
	}
	if !strings.Contains(c.Agent.SystemPrompt, "gm_emit_webhook_event") {
		t.Fatal("system_prompt should mention gm_emit_webhook_event")
	}
	if !strings.Contains(c.Agent.SystemPrompt, "gm_list_alert_rules") {
		t.Fatal("system_prompt should mention gm_list_alert_rules")
	}
	if !strings.Contains(c.Agent.SystemPrompt, "gm_runtime_snapshot") || !strings.Contains(c.Agent.SystemPrompt, "Diagnóstico de gargalos") {
		t.Fatal("system_prompt should include bottleneck diagnosis playbook (gm_runtime_snapshot)")
	}
	if !strings.Contains(c.Agent.SystemPrompt, "gm_prometheus_query") {
		t.Fatal("system_prompt should mention gm_prometheus_query")
	}
	var policy struct {
		ToolCore []string `json:"tool_core"`
	}
	if err := json.Unmarshal(c.Agent.ContextPolicy, &policy); err != nil {
		t.Fatalf("context_policy: %v", err)
	}
	coreOK := false
	updateCore := false
	discoverCore := false
	runtimeCore := false
	promCore := false
	alertsCore := false
	for _, name := range policy.ToolCore {
		switch name {
		case "gm_get_app_settings":
			coreOK = true
		case "gm_update_app_settings":
			updateCore = true
		case "gm_discover_tools":
			discoverCore = true
		case "gm_runtime_snapshot":
			runtimeCore = true
		case "gm_prometheus_query":
			promCore = true
		case "gm_alerts_status", "gm_list_alert_rules":
			alertsCore = true
		}
	}
	if !coreOK {
		t.Fatalf("tool_core missing gm_get_app_settings: %v", policy.ToolCore)
	}
	if !discoverCore {
		t.Fatalf("tool_core missing gm_discover_tools: %v", policy.ToolCore)
	}
	if !runtimeCore || !promCore {
		t.Fatalf("tool_core missing runtime/prometheus tools: %v", policy.ToolCore)
	}
	if !alertsCore {
		t.Fatalf("tool_core missing alert tools: %v", policy.ToolCore)
	}
	// update_app_settings stays available via alwaysKeep / discover; optional in core
	_ = updateCore
}

func TestSystemCatalogDataProductToolsInCatalog(t *testing.T) {
	c, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"create_data_product":        "catalog.dp.create",
		"extend_data_product":        "catalog.dp.extend",
		"alter_data_product_column":  "catalog.dp.alter_column",
		"delete_data_product_column": "catalog.dp.delete_column",
	}
	got := map[string]string{}
	for _, tool := range c.Tools {
		if _, ok := want[tool.Name]; ok {
			got[tool.Name] = tool.Config.Action
		}
	}
	for name, action := range want {
		if got[name] != action {
			t.Fatalf("catalog tool %s action = %q, want %q", name, got[name], action)
		}
	}
}
