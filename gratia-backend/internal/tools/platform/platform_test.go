package platform

import (
	"context"
	"encoding/json"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestParseConfig(t *testing.T) {
	cfg, err := parseConfig([]byte(`{"action":"agents.list","input_schema":{"type":"object"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Action != "agents.list" {
		t.Fatalf("action=%q", cfg.Action)
	}
	if cfg.InputSchema["type"] != "object" {
		t.Fatalf("schema=%v", cfg.InputSchema)
	}
}

func TestParseConfigMissingAction(t *testing.T) {
	_, err := parseConfig([]byte(`{"input_schema":{}}`))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPlatformToolUnknownAction(t *testing.T) {
	_, err := PlatformTool(context.Background(), nil, db.GratiaTool{
		ID:       uuid.New(),
		Name:     "gm_broken",
		ToolType: "platform",
		Config:   []byte(`{"action":"no.such.action"}`),
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPlatformToolBuildsEvalList(t *testing.T) {
	tool, err := PlatformTool(context.Background(), nil, db.GratiaTool{
		ID:          uuid.New(),
		Name:        "gm_list_eval_runs",
		ToolType:    "platform",
		Description: pgtype.Text{String: "List eval runs", Valid: true},
		Config:      []byte(`{"action":"eval.runs.list","input_schema":{"type":"object"}}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if tool.Name != "gm_list_eval_runs" || tool.Run == nil {
		t.Fatalf("tool=%+v", tool)
	}
}

func TestPlatformToolDeniesUnauthenticatedInvocation(t *testing.T) {
	tool, err := PlatformTool(context.Background(), nil, db.GratiaTool{
		ID:       uuid.New(),
		Name:     "gm_get_mcp_server",
		ToolType: "platform",
		Config:   []byte(`{"action":"mcp.get"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := tool.Run(context.Background(), json.RawMessage(`{"name":"external"}`))
	if err == nil {
		t.Fatalf("unauthenticated tool call succeeded: %s", out)
	}
}

func TestMCPSummaryDoesNotExposeConfig(t *testing.T) {
	summary := mcpSummary(db.GratiaMCPServer{Config: []byte(`{"headers":{"Authorization":"sensitive"}}`)})
	if _, ok := summary["config"]; ok {
		t.Fatal("MCP config must not be returned to an LLM/tool invocation")
	}
}

func TestClampLimit(t *testing.T) {
	if clampLimit(0) != defaultListLimit {
		t.Fatalf("default: %d", clampLimit(0))
	}
	if clampLimit(3) != 3 {
		t.Fatalf("3: %d", clampLimit(3))
	}
	if clampLimit(999) != maxListLimit {
		t.Fatalf("max: %d", clampLimit(999))
	}
}

func TestKnownActionsIncludesMetricsAndOps(t *testing.T) {
	need := []string{
		"dashboard.stats",
		"metrics.overview",
		"metrics.runtime_snapshot",
		"metrics.prometheus_query",
		"usage.by_llm",
		"usage.by_user",
		"usage.by_agent",
		"usage.timeseries",
		"tool_invocations.error_rate",
		"knowledge.reindex",
		"knowledge.create",
		"knowledge.update",
		"knowledge.delete",
		"knowledge.sync",
		"knowledge.documents",
		"jobs.retry",
		"jobs.cancel",
		"audit.search",
		"tool_groups.list",
		"tool_groups.create",
		"tags.list",
		"tools.set_tags",
		"mcp.create",
		"mcp.update",
		"mcp.delete",
		"sandboxes.create",
		"sandboxes.publish",
		"sandboxes.deploy",
		"sandboxes.stop",
		"sandboxes.restart",
		"sandboxes.commands.get",
		"sandboxes.commands.create",
		"sandboxes.commands.update",
		"sandboxes.commands.delete",
		"sandboxes.commands.validate",
		"sandboxes.commands.test",
		"sandboxes.runtime_stats",
		"storage.list_buckets",
		"storage.list_objects",
		"storage.bucket_stats",
		"agents.create",
		"agents.update",
		"agents.delete",
		"llms.create",
		"llms.update",
		"llms.delete",
		"llms.catalog",
		"llms.catalog.get",
		"llms.analyze",
		"llms.recommendations",
		"llms.sync_status",
		"llms.reconcile",
		"llms.providers.list",
		"llms.providers.get",
		"llms.providers.create",
		"llms.providers.update",
		"llms.providers.delete",
		"users.get",
		"users.create",
		"users.update",
		"users.delete",
		"datasources.get",
		"datasources.create",
		"datasources.update",
		"datasources.delete",
		"datasources.probe",
		"datasources.discover_dp",
		"data_retrievers.list",
		"data_retrievers.get",
		"data_retrievers.create",
		"data_retrievers.update",
		"data_retrievers.delete",
		"data_retrievers.sync",
		"settings.get",
		"settings.update",
		"sessions.compact",
		"quotas.status",
		"quotas.check",
		"tools.discover",
		"eval.datasets.list",
		"eval.datasets.get",
		"eval.datasets.rows.list",
		"eval.suites.list",
		"eval.suites.get",
		"eval.runs.list",
		"eval.runs.get",
		"eval.runs.results.list",
	}
	have := map[string]bool{}
	for _, a := range KnownActions() {
		have[a] = true
	}
	for _, a := range need {
		if !have[a] {
			t.Fatalf("missing platform action %q", a)
		}
	}
}

func TestClampDays(t *testing.T) {
	if clampDays(0, 14) != 14 {
		t.Fatalf("default: %d", clampDays(0, 14))
	}
	if clampDays(7, 14) != 7 {
		t.Fatalf("7: %d", clampDays(7, 14))
	}
	if clampDays(999, 14) != 90 {
		t.Fatalf("max: %d", clampDays(999, 14))
	}
}

func TestEncodeJSON(t *testing.T) {
	s, err := encodeJSON(map[string]int{"n": 1})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]int
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatal(err)
	}
	if out["n"] != 1 {
		t.Fatalf("%v", out)
	}
}
