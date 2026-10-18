package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestEstimateAgentCostUsesAppSettingsPriceTable(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	queries := db.New(db.Pool)
	modelName := "cost-test/" + uuid.NewString()
	llm, err := queries.CreateLLM(ctx, db.CreateLLMParams{Name: "cost-test-" + uuid.NewString(), Provider: "test", ModelName: modelName, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = queries.DeleteLLM(ctx, llm.ID) })
	var previous []byte
	if err := db.Pool.QueryRow(ctx, `SELECT model_prices FROM gratia.app_settings LIMIT 1`).Scan(&previous); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, `UPDATE gratia.app_settings SET model_prices=$1::jsonb`, previous) })
	prices := map[string]any{modelName: map[string]float64{"input_usd_per_million_tokens": 2, "output_usd_per_million_tokens": 10}}
	encoded, _ := json.Marshal(prices)
	if _, err := db.Pool.Exec(ctx, `UPDATE gratia.app_settings SET model_prices=$1::jsonb`, encoded); err != nil {
		t.Fatal(err)
	}

	body := `{"llm_id":"` + llm.ID.String() + `","system_prompt":"abcd","run_budget":{"max_tokens_per_run":10}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agents/estimate-cost", strings.NewReader(body))
	res := httptest.NewRecorder()
	EstimateAgentCost(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["pricing_available"] != true {
		t.Fatalf("estimate unavailable: %s", res.Body.String())
	}
	if got["estimated_output_tokens"] != float64(9) {
		t.Fatalf("unexpected estimate: %s", res.Body.String())
	}
}

func TestEstimateAgentCostReturnsUnknownWithoutConfiguredRate(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	queries := db.New(db.Pool)
	modelName := "cost-unpriced/" + uuid.NewString()
	llm, err := queries.CreateLLM(ctx, db.CreateLLMParams{Name: "cost-unpriced-" + uuid.NewString(), Provider: "test", ModelName: modelName, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = queries.DeleteLLM(ctx, llm.ID) })
	body := `{"llm_id":"` + llm.ID.String() + `","run_budget":{"max_tokens_per_run":10}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agents/estimate-cost", strings.NewReader(body))
	res := httptest.NewRecorder()
	EstimateAgentCost(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["pricing_available"] != false || got["estimated_cost_usd"] != float64(0) {
		t.Fatalf("unknown model returned cost: %s", res.Body.String())
	}
	if got["pricing_message"] == "" {
		t.Fatalf("missing explanation: %s", res.Body.String())
	}
}
