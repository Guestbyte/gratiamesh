package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func seedContractDP(t *testing.T, q *db.Queries, validation, policy string) db.GratiaDataProduct {
	t.Helper()
	ctx := context.Background()
	dp, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name: "dpc_" + uuid.NewString()[:8], DisplayName: "Contract DP", Version: "1.0.0",
		Status: "production", Kind: "entity", SourceType: "knowledge",
		SourceConfig: []byte("{}"), QualityRules: []byte("[]"),
	})
	if err != nil {
		t.Fatalf("insert dp: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id=$1`, dp.ID) })
	dp, err = q.UpdateDataProductQuality(ctx, db.UpdateDataProductQualityParams{
		ID: dp.ID, ValidationStatus: pgtype.Text{String: validation, Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	dp, err = q.UpdateDataProductContractOps(ctx, db.UpdateDataProductContractOpsParams{
		ID: dp.ID, ConsumptionPolicy: pgtype.Text{String: policy, Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return dp
}

func TestValidateDataProductBindingsPolicyAndGate(t *testing.T) {
	initDB(t)
	q := db.New(db.Pool)
	ctx := context.Background()
	refuse := seedContractDP(t, q, "failed", "refuse")
	warn := seedContractDP(t, q, "failed", "warn")
	ok := seedContractDP(t, q, "passed", "refuse")

	if err, _ := validateDataProductBindings(ctx, q, []uuid.UUID{refuse.ID}); err == nil || !strings.Contains(err.Error(), "refuse") {
		t.Fatalf("refuse+failed must hard-fail, got %v", err)
	}
	if err, w := validateDataProductBindings(ctx, q, []uuid.UUID{warn.ID, ok.ID}); err != nil || w == "" {
		t.Fatalf("warn+failed must soft-warn: err=%v warn=%q", err, w)
	}

	var prev bool
	if err := db.Pool.QueryRow(ctx, `SELECT data_product_bind_requires_passed FROM gratia.app_settings LIMIT 1`).Scan(&prev); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `UPDATE gratia.app_settings SET data_product_bind_requires_passed=$1`, prev)
	})
	if _, err := db.Pool.Exec(ctx, `UPDATE gratia.app_settings SET data_product_bind_requires_passed=true`); err != nil {
		t.Fatal(err)
	}
	if err, _ := validateDataProductBindings(ctx, q, []uuid.UUID{warn.ID}); err == nil {
		t.Fatal("gate on: failed DP must be rejected even with warn policy")
	}
	if err, _ := validateDataProductBindings(ctx, q, []uuid.UUID{ok.ID}); err != nil {
		t.Fatalf("gate on: passed DP must bind: %v", err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE gratia.app_settings SET data_product_bind_requires_passed=false`); err != nil {
		t.Fatal(err)
	}
	if err, _ := validateDataProductBindings(ctx, q, []uuid.UUID{warn.ID}); err != nil {
		t.Fatalf("gate off: warn+failed must stay soft: %v", err)
	}
}

func TestAgentBindingHealthAndContractPatch(t *testing.T) {
	initDB(t)
	q := db.New(db.Pool)
	ctx := context.Background()
	llm, err := q.CreateLLM(ctx, db.CreateLLMParams{
		Name: "bh-llm-" + uuid.NewString()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanupLLM(t, q, llm.ID)
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Indicator: "bh-agent-" + uuid.NewString()[:8], Name: "BH", AgentType: "leaf",
		LLMID: uuid.NullUUID{UUID: llm.ID, Valid: true}, Enabled: true, ChatMemoryLimit: 5,
		OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanupAgent(t, q, agent.ID)
	dp := seedContractDP(t, q, "failed", "warn")
	if _, err := q.UpdateAgentCatalogBindings(ctx, db.UpdateAgentCatalogBindingsParams{
		ID: agent.ID, DataProductIds: []uuid.UUID{dp.ID},
	}); err != nil {
		t.Fatal(err)
	}
	tool, err := q.CreateTool(ctx, db.CreateToolParams{
		Name: "bh-tool-" + uuid.NewString()[:8], ToolType: "mcp", Config: []byte(`{"mcp_server_name":"s"}`),
		Enabled: false, GroupID: uuid.MustParse("a0000000-0000-4000-8000-000000000001"), Tags: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteTool(context.Background(), tool.ID) })
	if err := q.AddAgentTool(ctx, db.AddAgentToolParams{AgentID: agent.ID, ToolID: tool.ID}); err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	r.Get("/agents/{id}/binding-health", GetAgentBindingHealth)
	r.Patch("/products/{pid}/consumption", PatchDataProductContractOps)
	r.Patch("/agents/{id}/enabled", SetAgentEnabledHandler)
	health := func() map[string]any {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/agents/"+agent.ID.String()+"/binding-health", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("health %d: %s", w.Code, w.Body.String())
		}
		var m map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return m
	}
	m := health()
	if m["healthy"] != false || len(m["dead_tools"].([]any)) != 1 || m["blocked_data_products"] != float64(0) {
		t.Fatalf("warn policy: %v", m)
	}

	patch := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/products/"+dp.ID.String()+"/consumption", bytes.NewBufferString(body)))
		return w
	}
	if w := patch(`{"consumption_policy":"fail"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid policy: %d", w.Code)
	}
	if w := patch(`{"consumption_policy":"refuse","fail_closed":true}`); w.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", w.Code, w.Body.String())
	}
	got, _ := q.GetDataProductByID(ctx, dp.ID)
	if got.ConsumptionPolicy != "refuse" || !got.FailClosed {
		t.Fatalf("not persisted: %+v", got)
	}
	m = health()
	if m["blocked_data_products"] != float64(1) {
		t.Fatalf("refuse policy must block: %v", m)
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/agents/"+agent.ID.String()+"/enabled", bytes.NewBufferString(`{"enabled":false}`)))
	if w.Code != http.StatusOK {
		t.Fatalf("halt: %d %s", w.Code, w.Body.String())
	}
	if m = health(); m["enabled"] != false {
		t.Fatalf("agent must be halted: %v", m)
	}
	var n int
	_ = db.Pool.QueryRow(ctx, `SELECT count(*) FROM gratia.audit_events WHERE action='halt' AND resource_id=$1`, agent.ID.String()).Scan(&n)
	if n != 1 {
		t.Fatalf("halt audit events=%d", n)
	}
}
