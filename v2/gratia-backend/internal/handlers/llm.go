package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/llmgateway"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// LLMRequest — payload para crear/actualizar LLM
type LLMRequest struct {
	Name            string                 `json:"name"`
	Provider        string                 `json:"provider"`
	ModelName       string                 `json:"model_name"`
	Type            string                 `json:"type,omitempty"` // llm | embeddings
	BaseURL         string                 `json:"base_url,omitempty"`
	APIKey          string                 `json:"api_key,omitempty"`
	Enabled         bool                   `json:"enabled"`
	MaxInputTokens  int32                  `json:"max_input_tokens,omitempty"`
	MaxOutputTokens int32                  `json:"max_output_tokens,omitempty"`
	Temperature     float64                `json:"temperature,omitempty"`
	Extra           map[string]interface{} `json:"extra,omitempty"`
}

func redactLLMAPIKeys(llms []db.GratiaLLM) {
	for i := range llms {
		llms[i].APIKey = pgtype.Text{}
	}
}

func ListLLMs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	llms, err := queries.ListLLMs(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	typeFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	if typeFilter != "" {
		filtered := make([]db.GratiaLLM, 0, len(llms))
		for _, llm := range llms {
			got := llmTypeFromExtraJSON(llm.Extra)
			if got == typeFilter {
				filtered = append(filtered, llm)
			}
		}
		llms = filtered
	}
	redactLLMAPIKeys(llms)
	writeLLMsJSON(w, llms)
}

func GetLLM(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	writeLLMJSON(w, http.StatusOK, llm)
}

func CreateLLM(w http.ResponseWriter, r *http.Request) {
	var req LLMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Name == "" || req.Provider == "" || req.ModelName == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name, provider and model_name are required")
		return
	}
	req.Provider = llmgateway.BifrostProviderName(req.Provider)
	if strings.TrimSpace(req.APIKey) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "api_key is required (stored in DB and synced to Bifrost)")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	extraJSON, err := buildLLMExtraJSON(req, nil)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid extra")
		return
	}

	llm, err := queries.CreateLLM(ctx, db.CreateLLMParams{
		Name:            req.Name,
		Provider:        req.Provider,
		ModelName:       req.ModelName,
		BaseURL:         pgtype.Text{String: req.BaseURL, Valid: req.BaseURL != ""},
		APIKey:          pgtype.Text{String: req.APIKey, Valid: req.APIKey != ""},
		Enabled:         req.Enabled,
		MaxInputTokens:  pgtype.Int4{Int32: req.MaxInputTokens, Valid: req.MaxInputTokens > 0},
		MaxOutputTokens: pgtype.Int4{Int32: req.MaxOutputTokens, Valid: req.MaxOutputTokens > 0},
		Temperature:     pgtype.Float8{Float64: req.Temperature, Valid: req.Temperature != 0},
		Extra:           extraJSON,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("an LLM named %q already exists; edit the existing row or choose another name", req.Name))
			return
		}
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	if err := llmgateway.NewLLMSyncer().AfterCreate(ctx, queries, llm); err != nil {
		_ = llmgateway.NewLLMSyncer().AfterDelete(ctx, llm)
		_ = queries.DeleteLLM(ctx, llm.ID)
		log.Printf("[handlers/llm] bifrost sync failed: %v", err)
		httpx.WriteError(w, http.StatusBadGateway, "bifrost sync failed")
		return
	}

	writeLLMJSON(w, http.StatusCreated, llm)
}

func UpdateLLM(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req LLMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	existing, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if req.Provider != "" {
		req.Provider = llmgateway.BifrostProviderName(req.Provider)
	}

	if strings.TrimSpace(req.APIKey) == "" {
		if existing.APIKey.Valid && strings.TrimSpace(existing.APIKey.String) != "" {
			req.APIKey = existing.APIKey.String
		}
	}

	extraJSON, err := buildLLMExtraJSON(req, existing.Extra)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid extra")
		return
	}

	llm, err := queries.UpdateLLM(ctx, db.UpdateLLMParams{
		ID:              id,
		Name:            req.Name,
		Provider:        req.Provider,
		ModelName:       req.ModelName,
		BaseURL:         pgtype.Text{String: req.BaseURL, Valid: req.BaseURL != ""},
		APIKey:          pgtype.Text{String: req.APIKey, Valid: strings.TrimSpace(req.APIKey) != ""},
		Enabled:         req.Enabled,
		MaxInputTokens:  pgtype.Int4{Int32: req.MaxInputTokens, Valid: req.MaxInputTokens > 0},
		MaxOutputTokens: pgtype.Int4{Int32: req.MaxOutputTokens, Valid: req.MaxOutputTokens > 0},
		Temperature:     pgtype.Float8{Float64: req.Temperature, Valid: req.Temperature != 0},
		Extra:           extraJSON,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("an LLM named %q already exists", req.Name))
			return
		}
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	if err := llmgateway.NewLLMSyncer().AfterUpdate(ctx, queries, llm); err != nil {
		log.Printf("[handlers/llm] bifrost sync failed: %v", err)
		httpx.WriteError(w, http.StatusBadGateway, "bifrost sync failed")
		return
	}

	writeLLMJSON(w, http.StatusOK, llm)
}

func DeleteLLM(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)

	// Check if any agent uses this LLM
	count, err := queries.CountAgentsUsingLLM(ctx, uuid.NullUUID{UUID: id, Valid: true})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	if count > 0 {
		httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("cannot delete: %d agent(s) use this LLM", count))
		return
	}

	llmRow, _ := queries.GetLLMByID(ctx, id)
	if err := queries.DeleteLLM(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	_ = llmgateway.NewLLMSyncer().AfterDelete(ctx, llmRow)
	w.WriteHeader(http.StatusNoContent)
}

func SetLLMEnabled(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.SetLLMEnabled(ctx, db.SetLLMEnabledParams{
		ID:      id,
		Enabled: req.Enabled,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	if err := llmgateway.NewLLMSyncer().AfterUpdate(ctx, queries, llm); err != nil {
		log.Printf("[handlers/llm] bifrost sync failed: %v", err)
		httpx.WriteError(w, http.StatusBadGateway, "bifrost sync failed")
		return
	}

	writeLLMJSON(w, http.StatusOK, llm)
}
