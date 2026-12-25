package platform

import (
	"context"
	"testing"
)

func TestPermissionForNestedAdminCheckUsesActionPermission(t *testing.T) {
	ctx := withPlatformActionPermission(context.Background(), "sandboxes.invoke")
	if got := permissionForNestedAdminCheck(ctx); got != "sandboxes.invoke" {
		t.Fatalf("got %q, want action permission", got)
	}
}

func TestPermissionForNestedAdminCheckDefaultsToAdmin(t *testing.T) {
	if got := permissionForNestedAdminCheck(context.Background()); got != "ui.admin_access" {
		t.Fatalf("got %q, want ui.admin_access", got)
	}
}

func TestActionRequiredPerm(t *testing.T) {
	cases := map[string]string{
		"agents.list":                  "agents.read",
		"agents.create":                "agents.create",
		"agents.delete":                "agents.delete",
		"knowledge.list":               "knowledge.read",
		"knowledge.reindex":            "knowledge.reindex",
		"users.list":                   "users.read",
		"users.create":                 "users.manage",
		"secrets.list":                 "secrets.read",
		"secrets.get":                  "secrets.read",
		"secrets.bind":                 "secrets.own",
		"secrets.unbind":               "secrets.own",
		"secrets.disable":              "secrets.manage",
		"secrets.enable":               "secrets.manage",
		"secrets.delete":               "secrets.manage",
		"settings.get":                 "settings.read",
		"settings.update":              "settings.manage",
		"eval.datasets.list":           "eval.read",
		"eval.suites.run":              "eval.manage",
		"glossary.list":                  "knowledge.read",
		"glossary.get":                   "knowledge.read",
		"glossary.create":                "knowledge.findings_manage",
		"glossary.update":                "knowledge.findings_manage",
		"glossary.publish":               "knowledge.findings_manage",
		"glossary.delete":                "knowledge.findings_manage",
		"data_products.list":             "knowledge.read",
		"data_products.get":              "knowledge.read",
		"data_products.pii.get":           "knowledge.read",
		"data_products.rls.get":           "knowledge.read",
		"data_products.pii.set":           "knowledge.update",
		"data_products.rls.set":           "knowledge.update",
		"data_products.certify":          "knowledge.findings_manage",
		"data_products.reject":           "knowledge.findings_manage",
		"data_products.pending.accept":   "data_products.records_write",
		"data_products.records.list":     "data_products.records_read",
		"data_products.records.upsert":   "data_products.records_write",
		"knowledge.di.run":               "knowledge.discovery_scan",
		"datasources.create":           "datasources.create",
		"datasources.delete":           "datasources.delete",
		"data_retrievers.list":         "data_retrievers.read",
		"data_retrievers.create":       "data_retrievers.create",
		"data_retrievers.sync":         "data_retrievers.sync",
		"data_retrievers.delete":       "data_retrievers.delete",
		"tools.create":                 "tools.create",
		"tools.delete":                 "tools.delete",
		"tools.http.get":               "tools.http_expose",
		"tools.http.list":              "tools.read",
		"mcp.create":                   "tools.create",
		"mcp.delete":                   "tools.delete",
		"sandboxes.commands":           "sandboxes.read",
		"sandboxes.commands.get":       "sandboxes.read",
		"sandboxes.commands.test":      "sandboxes.invoke",
		"sandboxes.logs":               "sandboxes.logs",
		"sandboxes.publish":            "sandboxes.publish",
		"sandboxes.restart":            "sandboxes.runtime",
		"sandboxes.runtime_stats":      "sandboxes.read",
		"sandboxes.stop":               "sandboxes.runtime",
		"alerts.status":                "settings.read",
		"alerts.rules.list":            "settings.read",
		"alerts.firings.list":          "settings.read",
		"alerts.firings.get":           "settings.read",
		"alerts.rules.update":          "settings.manage",
		"alerts.firings.bulk_delete":   "settings.manage",
		"alerts.test":                  "settings.manage",
		"platform.actions":             "platform_assistant.use",
		"system.health":                "metrics.view",
		"storage.list_objects":         "knowledge.read",
		"quotas.status":                "users.manage",
		"sessions.compact":             "users.manage",
		"unknown.thing":                "",
	}
	for action, want := range cases {
		if got := actionRequiredPerm(action); got != want {
			t.Errorf("%s: got %q want %q", action, got, want)
		}
	}
}

func TestEveryRegisteredActionHasNonShellPermission(t *testing.T) {
	for action := range registry {
		permission := actionRequiredPerm(action)
		if permission == "" {
			t.Errorf("registered action %q has no permission policy", action)
		}
		if permission == "ui.admin_access" {
			t.Errorf("registered action %q uses shell access as authorization", action)
		}
	}
}

func TestUnknownActionHasNoPermission(t *testing.T) {
	if got := actionRequiredPerm("unmapped.action"); got != "" {
		t.Fatalf("unmapped action permission=%q; want deny-by-default", got)
	}
}
