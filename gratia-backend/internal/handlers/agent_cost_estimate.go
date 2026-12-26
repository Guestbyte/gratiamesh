package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gratia/internal/costestimate"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type estimateAgentCostRequest struct {
	LLMID        string `json:"llm_id"`
	SystemPrompt string `json:"system_prompt"`
	Description  string `json:"description"`
	RunBudget    struct {
		MaxTokensPerRun int64 `json:"max_tokens_per_run"`
	} `json:"run_budget"`
	TokenQuota struct {
		LimitTokens int64 `json:"limit_tokens"`
	} `json:"token_quota"`
}

// EstimateAgentCost projects one run using the model's configured USD-per-token
// rates and the agent's token cap. It never falls back to an invented rate.
func EstimateAgentCost(w http.ResponseWriter, r *http.Request) {
	var req estimateAgentCostRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.RunBudget.MaxTokensPerRun < 0 || req.TokenQuota.LimitTokens < 0 {
		httpx.WriteError(w, http.StatusBadRequest, "token caps must be non-negative")
		return
	}
	llmID, err := uuid.Parse(strings.TrimSpace(req.LLMID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid llm_id")
		return
	}
	var modelName, provider string
	var pricesJSON []byte
	err = db.Pool.QueryRow(r.Context(), `
		SELECT l.model_name, l.provider, s.model_prices
		FROM gratia.llms l CROSS JOIN gratia.app_settings s
		WHERE l.id = $1
		LIMIT 1`, llmID).Scan(&modelName, &provider, &pricesJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, http.StatusNotFound, "llm not found")
		return
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_cost_estimate", err)
		return
	}
	prices := map[string]costestimate.ModelPrice{}
	if err := json.Unmarshal(pricesJSON, &prices); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_cost_estimate", err)
		return
	}
	result, err := costestimate.Estimate(costestimate.Input{
		ModelName:       modelName,
		Provider:        provider,
		SystemPrompt:    req.SystemPrompt,
		Description:     req.Description,
		MaxTokensPerRun: req.RunBudget.MaxTokensPerRun,
		TokenQuota:      req.TokenQuota.LimitTokens,
		ModelPrices:     prices,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "configured model prices are invalid")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// GetModelPrices returns the administrator-maintained model price table.
func GetModelPrices(w http.ResponseWriter, r *http.Request) {
	var pricesJSON []byte
	if err := db.Pool.QueryRow(r.Context(), `SELECT model_prices FROM gratia.app_settings LIMIT 1`).Scan(&pricesJSON); err != nil {
		httpx.WriteInternalError(w, "handlers/model_prices", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(pricesJSON)
}

// PutModelPrices replaces the full configured price table. Rates are USD per
// million tokens; values are explicitly maintained by an administrator.
func PutModelPrices(w http.ResponseWriter, r *http.Request) {
	var prices map[string]costestimate.ModelPrice
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&prices); err != nil || prices == nil {
		httpx.WriteError(w, http.StatusBadRequest, "model prices must be a JSON object")
		return
	}
	if err := costestimate.ValidatePrices(prices); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	encoded, err := json.Marshal(prices)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid model prices")
		return
	}
	if _, err := db.Pool.Exec(r.Context(), `UPDATE gratia.app_settings SET model_prices=$1::jsonb, updated_at=now()`, encoded); err != nil {
		httpx.WriteInternalError(w, "handlers/model_prices", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(encoded)
}
