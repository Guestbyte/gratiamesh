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

// LLM CRUD handlers. Payload conversion lives in llm_params.go; response
// shaping (redaction, JSON envelope) lives in llm_response.go; the Extra
// merge logic lives in llm_extra.go. This file is HTTP plumbing only.

func ListLLMs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	llms, err := queries.ListLLMs(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	if typeFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type"))); typeFilter != "" {
		llms = filterLLMsByType(llms, typeFilter)
	}
	redactLLMAPIKeys(llms)
	agentCounts, knowledgeCounts, err := loadLLMReferenceCounts(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	writeLLMsJSONWithRefs(w, llms, agentCounts, knowledgeCounts)
}

func GetLLM(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	llm.APIKey = pgtype.Text{}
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
	req.normalizeForCreate()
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

	llm, err := queries.CreateLLM(ctx, buildCreateLLMParams(req, extraJSON))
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
	id, ok := parseLLMID(w, r)
	if !ok {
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
	req.normalizeForUpdate(existing)

	extraJSON, err := buildLLMExtraJSON(req, existing.Extra)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid extra")
		return
	}

	llm, err := queries.UpdateLLM(ctx, buildUpdateLLMParams(id, req, extraJSON))
	if err != nil {
		if db.IsUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("an LLM named %q already exists", req.Name))
			return
		}
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	if err := llmgateway.NewLLMSyncer().AfterUpdate(ctx, queries, llm, existing.Provider); err != nil {
		log.Printf("[handlers/llm] bifrost sync failed: %v", err)
		httpx.WriteError(w, http.StatusBadGateway, "bifrost sync failed: "+err.Error())
		return
	}

	writeLLMJSON(w, http.StatusOK, llm)
}

func DeleteLLM(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)

	llmRef := uuid.NullUUID{UUID: id, Valid: true}

	agentCount, err := queries.CountAgentsUsingLLM(ctx, llmRef)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	knowledgeCount, err := queries.CountKnowledgeUsingLLM(ctx, llmRef)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	if msg := llmInUseMessage(agentCount, knowledgeCount); msg != "" {
		httpx.WriteError(w, http.StatusConflict, msg)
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

// llmInUseMessage returns a non-empty conflict message when the LLM is
// still referenced by agents or knowledge collections. Pure function so
// the wording is unit-testable without exercising the handler.
func llmInUseMessage(agentCount, knowledgeCount int64) string {
	if agentCount == 0 && knowledgeCount == 0 {
		return ""
	}
	parts := make([]string, 0, 2)
	if agentCount > 0 {
		parts = append(parts, fmt.Sprintf("%d agent(s)", agentCount))
	}
	if knowledgeCount > 0 {
		parts = append(parts, fmt.Sprintf("%d knowledge collection(s)", knowledgeCount))
	}
	return "cannot delete: " + strings.Join(parts, " and ") + " still use this LLM"
}

func SetLLMEnabled(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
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
	if err := llmgateway.NewLLMSyncer().AfterUpdate(ctx, queries, llm, llm.Provider); err != nil {
		log.Printf("[handlers/llm] bifrost sync failed: %v", err)
		httpx.WriteError(w, http.StatusBadGateway, "bifrost sync failed: "+err.Error())
		return
	}

	writeLLMJSON(w, http.StatusOK, llm)
}

// parseLLMID extracts the {id} URL parameter. Local to llm.go to keep
// the handler bodies free of repetition; the agents handler has its own
// twin (parseAgentID) so each domain owns its own URL parsing.
func parseLLMID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

// redactLLMAPIKeys clears the api_key field before list responses. The
// pgtype.Text zero value renders as JSON null.
func redactLLMAPIKeys(llms []db.GratiaLLM) {
	for i := range llms {
		llms[i].APIKey = pgtype.Text{}
	}
}

// filterLLMsByType keeps only the rows whose Extra.sofia.type matches.
// Extracted to keep ListLLMs body linear.
func filterLLMsByType(llms []db.GratiaLLM, typeFilter string) []db.GratiaLLM {
	out := make([]db.GratiaLLM, 0, len(llms))
	for _, llm := range llms {
		if llmTypeFromExtraJSON(llm.Extra) == typeFilter {
			out = append(out, llm)
		}
	}
	return out
}
