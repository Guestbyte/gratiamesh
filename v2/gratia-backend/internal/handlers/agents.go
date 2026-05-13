package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CreateAgentRequest struct {
	Indicator       string   `json:"indicator"`
	Name            string   `json:"name"`
	AgentType       string   `json:"agent_type"`
	LlmID           string   `json:"llm_id,omitempty"`
	SystemPrompt    string   `json:"system_prompt,omitempty"`
	Enabled         bool     `json:"enabled"`
	KnowledgeIDs    []string `json:"knowledge_ids,omitempty"`
	ChatMemoryLimit int32    `json:"chat_memory_limit"`
}

type UpdateAgentRequest struct {
	Name            string   `json:"name"`
	AgentType       string   `json:"agent_type"`
	LlmID           string   `json:"llm_id,omitempty"`
	SystemPrompt    string   `json:"system_prompt,omitempty"`
	Enabled         bool     `json:"enabled"`
	KnowledgeIDs    []string `json:"knowledge_ids,omitempty"`
	ChatMemoryLimit int32    `json:"chat_memory_limit"`
}

func CreateAgent(w http.ResponseWriter, r *http.Request) {
	var req CreateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	var llmID uuid.NullUUID
	if req.LlmID != "" {
		id, err := uuid.Parse(req.LlmID)
		if err != nil {
			http.Error(w, `{"error":"invalid llm_id"}`, http.StatusBadRequest)
			return
		}
		llmID = uuid.NullUUID{UUID: id, Valid: true}
	}

	knowledgeIDs := make([]uuid.UUID, 0, len(req.KnowledgeIDs))
	for _, k := range req.KnowledgeIDs {
		id, err := uuid.Parse(k)
		if err != nil {
			http.Error(w, `{"error":"invalid knowledge_id"}`, http.StatusBadRequest)
			return
		}
		knowledgeIDs = append(knowledgeIDs, id)
	}

	agent, err := queries.CreateAgent(ctx, db.CreateAgentParams{
		Indicator:       req.Indicator,
		Name:            req.Name,
		AgentType:       req.AgentType,
		LlmID:           llmID,
		SystemPrompt:    pgtype.Text{String: req.SystemPrompt, Valid: req.SystemPrompt != ""},
		Enabled:         req.Enabled,
		KnowledgeIds:    knowledgeIDs,
		ChatMemoryLimit: req.ChatMemoryLimit,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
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
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	agent, err := queries.GetAgentByID(ctx, id)
	if err != nil {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(agent)
}

func UpdateAgent(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	var req UpdateAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	var llmID uuid.NullUUID
	if req.LlmID != "" {
		pid, err := uuid.Parse(req.LlmID)
		if err != nil {
			http.Error(w, `{"error":"invalid llm_id"}`, http.StatusBadRequest)
			return
		}
		llmID = uuid.NullUUID{UUID: pid, Valid: true}
	}

	knowledgeIDs := make([]uuid.UUID, 0, len(req.KnowledgeIDs))
	for _, k := range req.KnowledgeIDs {
		kid, err := uuid.Parse(k)
		if err != nil {
			http.Error(w, `{"error":"invalid knowledge_id"}`, http.StatusBadRequest)
			return
		}
		knowledgeIDs = append(knowledgeIDs, kid)
	}

	agent, err := queries.UpdateAgent(ctx, db.UpdateAgentParams{
		ID:              id,
		Name:            req.Name,
		AgentType:       req.AgentType,
		LlmID:           llmID,
		SystemPrompt:    pgtype.Text{String: req.SystemPrompt, Valid: req.SystemPrompt != ""},
		Enabled:         req.Enabled,
		KnowledgeIds:    knowledgeIDs,
		ChatMemoryLimit: req.ChatMemoryLimit,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(agent)
}

func DeleteAgent(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.DeleteAgent(ctx, id); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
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
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(agents)
}
