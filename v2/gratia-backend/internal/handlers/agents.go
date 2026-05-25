package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CreateAgentRequest struct {
	Indicator       string   `json:"indicator"`
	Name            string   `json:"name"`
	AgentType       string   `json:"agent_type"`
	LLMID           string   `json:"llm_id,omitempty"`
	Description     string   `json:"description,omitempty"`
	SystemPrompt    string   `json:"system_prompt,omitempty"`
	Temperature     *float64 `json:"temperature,omitempty"`
	Enabled         bool     `json:"enabled"`
	KnowledgeIDs    []string `json:"knowledge_ids,omitempty"`
	ChatMemoryLimit int32    `json:"chat_memory_limit"`
}

type UpdateAgentRequest struct {
	Name            string   `json:"name"`
	AgentType       string   `json:"agent_type"`
	LLMID           string   `json:"llm_id,omitempty"`
	Description     string   `json:"description,omitempty"`
	SystemPrompt    string   `json:"system_prompt,omitempty"`
	Temperature     *float64 `json:"temperature,omitempty"`
	Enabled         bool     `json:"enabled"`
	KnowledgeIDs    []string `json:"knowledge_ids,omitempty"`
	ChatMemoryLimit int32    `json:"chat_memory_limit"`
}

func agentDescriptionField(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

func agentTemperatureField(t *float64) pgtype.Float8 {
	if t == nil {
		return pgtype.Float8{Valid: false}
	}
	v := *t
	if v < 0 {
		v = 0
	}
	if v > 2 {
		v = 2
	}
	return pgtype.Float8{Float64: v, Valid: true}
}

func CreateAgent(w http.ResponseWriter, r *http.Request) {
	var req CreateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	var llmID uuid.NullUUID
	if req.LLMID != "" {
		id, err := uuid.Parse(req.LLMID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid llm_id")
			return
		}
		llmID = uuid.NullUUID{UUID: id, Valid: true}
	}

	knowledgeIDs := make([]uuid.UUID, 0, len(req.KnowledgeIDs))
	for _, k := range req.KnowledgeIDs {
		id, err := uuid.Parse(k)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge_id")
			return
		}
		knowledgeIDs = append(knowledgeIDs, id)
	}

	agent, err := queries.CreateAgent(ctx, db.CreateAgentParams{
		Indicator:       req.Indicator,
		Name:            req.Name,
		AgentType:       req.AgentType,
		LLMID:           llmID,
		Description:     agentDescriptionField(req.Description),
		SystemPrompt:    pgtype.Text{String: req.SystemPrompt, Valid: req.SystemPrompt != ""},
		Temperature:     agentTemperatureField(req.Temperature),
		Enabled:         req.Enabled,
		KnowledgeIds:    knowledgeIDs,
		ChatMemoryLimit: req.ChatMemoryLimit,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(agent)
}

func GetAgent(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	agent, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(agent)
}

func UpdateAgent(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req UpdateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	var llmID uuid.NullUUID
	if req.LLMID != "" {
		pid, err := uuid.Parse(req.LLMID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid llm_id")
			return
		}
		llmID = uuid.NullUUID{UUID: pid, Valid: true}
	}

	knowledgeIDs := make([]uuid.UUID, 0, len(req.KnowledgeIDs))
	for _, k := range req.KnowledgeIDs {
		kid, err := uuid.Parse(k)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge_id")
			return
		}
		knowledgeIDs = append(knowledgeIDs, kid)
	}

	agent, err := queries.UpdateAgent(ctx, db.UpdateAgentParams{
		ID:              id,
		Name:            req.Name,
		AgentType:       req.AgentType,
		LLMID:           llmID,
		Description:     agentDescriptionField(req.Description),
		SystemPrompt:    pgtype.Text{String: req.SystemPrompt, Valid: req.SystemPrompt != ""},
		Temperature:     agentTemperatureField(req.Temperature),
		Enabled:         req.Enabled,
		KnowledgeIds:    knowledgeIDs,
		ChatMemoryLimit: req.ChatMemoryLimit,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(agent)
}

func DeleteAgent(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.DeleteAgent(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func ListAgents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	agents, err := queries.ListAgents(ctx, db.ListAgentsParams{
		Limit:  100,
		Offset: 0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agents", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(agents)
}
