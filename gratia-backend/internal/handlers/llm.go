package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/llmgateway"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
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
	writeLLMJSON(w, http.StatusOK, llm)
}

func CreateLLM(w http.ResponseWriter, r *http.Request) {
	var req LLMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if strings.EqualFold(strings.TrimSpace(req.Provider), "gratia") && strings.TrimSpace(req.ModelName) == "" {
		req.ModelName = strings.TrimSpace(req.Name)
	}
	if req.Name == "" || req.Provider == "" || req.ModelName == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name, provider and model_name are required")
		return
	}
	req.normalizeForCreate()

	ctx := r.Context()
	queries := db.New(db.Pool)

	extraJSON, err := buildLLMExtraJSON(req, nil)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid extra")
		return
	}
	extraJSON, err = validatePoolLLMWrite(ctx, queries, &req, nil, extraJSON)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !strings.EqualFold(req.Provider, "gratia") {
		if _, err := llmgateway.ResolveLLMAPIKey(ctx, queries, db.GratiaLLM{
			Name:     req.Name,
			Provider: req.Provider,
		}); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, providerCredentialHint(req.Provider))
			return
		}
	}

	params, err := buildCreateLLMParams(req, extraJSON)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	llm, err := queries.CreateLLM(ctx, params)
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

	createAction := "create"
	createSummary := "created LLM via API"
	if llmgateway.IsPoolLLM(llm) {
		createAction = "llm_pool.create"
		createSummary = "created model pool via API"
	}
	audit.Record(ctx, queries, audit.Event{
		Action: createAction, ResourceType: "llm",
		ResourceID: llm.ID.String(), ResourceName: llm.Name,
		Summary: createSummary,
	})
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
	extraJSON, err = validatePoolLLMWrite(ctx, queries, &req, &existing, extraJSON)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	params, err := buildUpdateLLMParams(id, req, extraJSON, existing.TokenQuota)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	llm, err := queries.UpdateLLM(ctx, params)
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

	updAction := "update"
	updSummary := "updated LLM via API"
	if llmgateway.IsPoolLLM(llm) {
		updAction = "llm_pool.update"
		updSummary = "updated model pool via API"
	}
	audit.Record(ctx, queries, audit.Event{
		Action: updAction, ResourceType: "llm",
		ResourceID: llm.ID.String(), ResourceName: llm.Name,
		Summary: updSummary,
	})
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
	poolRefs, err := findPoolsReferencingLLM(ctx, queries, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	if msg := llmInUseMessageWithPools(agentCount, knowledgeCount, int64(len(poolRefs))); msg != "" {
		httpx.WriteError(w, http.StatusConflict, msg)
		return
	}

	llmRow, _ := queries.GetLLMByID(ctx, id)
	if err := queries.DeleteLLM(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/llm", err)
		return
	}
	_ = llmgateway.NewLLMSyncer().AfterDelete(ctx, llmRow)
	delAction := "delete"
	delSummary := "deleted LLM via API"
	if llmgateway.IsPoolLLM(llmRow) {
		delAction = "llm_pool.delete"
		delSummary = "deleted model pool via API"
	}
	audit.Record(ctx, queries, audit.Event{
		Action: delAction, ResourceType: "llm",
		ResourceID: id.String(), ResourceName: llmRow.Name,
		Summary: delSummary,
	})
	w.WriteHeader(http.StatusNoContent)
}

// llmInUseMessage returns a non-empty conflict message when the LLM is
// still referenced by agents or knowledge collections. Pure function so
// the wording is unit-testable without exercising the handler.
func llmInUseMessage(agentCount, knowledgeCount int64) string {
	return llmInUseMessageWithPools(agentCount, knowledgeCount, 0)
}

func llmInUseMessageWithPools(agentCount, knowledgeCount, poolCount int64) string {
	if agentCount == 0 && knowledgeCount == 0 && poolCount == 0 {
		return ""
	}
	parts := make([]string, 0, 3)
	if agentCount > 0 {
		parts = append(parts, fmt.Sprintf("%d agent(s)", agentCount))
	}
	if knowledgeCount > 0 {
		parts = append(parts, fmt.Sprintf("%d knowledge collection(s)", knowledgeCount))
	}
	if poolCount > 0 {
		parts = append(parts, fmt.Sprintf("%d model pool(s)", poolCount))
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

// filterLLMsByType keeps only the rows whose extra envelope type matches.
// Extracted to keep ListLLMs body linear.
func filterLLMsByType(llms []db.GratiaLLM, typeFilter string) []db.GratiaLLM {
	want := normalizeLLMType(typeFilter)
	out := make([]db.GratiaLLM, 0, len(llms))
	for _, llm := range llms {
		if llmTypeFromExtraJSON(llm.Extra) == want {
			out = append(out, llm)
		}
	}
	return out
}
