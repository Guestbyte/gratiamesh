package handlers

import (
	"errors"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Payload <-> sqlc parameter conversion for the agents CRUD endpoints.
// Lives next to handlers/agents.go but is pure (no http.ResponseWriter),
// so it can be unit tested without spinning up a router.

// CreateAgentRequest is the JSON body for POST /api/v1/agents.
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

// UpdateAgentRequest is the JSON body for PATCH /api/v1/agents/{id}.
// Identical to CreateAgentRequest minus Indicator (which is immutable
// once the agent exists).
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

// ErrInvalidLLMID and ErrInvalidKnowledgeID are returned by the
// parse helpers so the caller can map them to the right 400 message.
var (
	ErrInvalidLLMID       = errors.New("invalid llm_id")
	ErrInvalidKnowledgeID = errors.New("invalid knowledge_id")
)

// parseAgentLLMID accepts an empty string (no LLM linked) and returns
// an invalid uuid.NullUUID in that case. Used by both Create and Update.
func parseAgentLLMID(raw string) (uuid.NullUUID, error) {
	if raw == "" {
		return uuid.NullUUID{}, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.NullUUID{}, ErrInvalidLLMID
	}
	return uuid.NullUUID{UUID: id, Valid: true}, nil
}

func parseKnowledgeIDs(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	for _, k := range raw {
		id, err := uuid.Parse(k)
		if err != nil {
			return nil, ErrInvalidKnowledgeID
		}
		out = append(out, id)
	}
	return out, nil
}

// agentDescriptionField wraps the optional description as pgtype.Text
// (Valid only when the string is non-empty).
func agentDescriptionField(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

// agentTemperatureField turns the *float64 payload into pgtype.Float8,
// clamping to [0,2] to enforce the OpenAI-compatible range at the API
// edge (the DB has a CHECK constraint too).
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

// buildCreateAgentParams converts a validated CreateAgentRequest into the
// sqlc params shape. Callers are responsible for validating uniqueness
// (indicator/name) at the DB level.
func buildCreateAgentParams(req CreateAgentRequest) (db.CreateAgentParams, error) {
	llmID, err := parseAgentLLMID(req.LLMID)
	if err != nil {
		return db.CreateAgentParams{}, err
	}
	knowledgeIDs, err := parseKnowledgeIDs(req.KnowledgeIDs)
	if err != nil {
		return db.CreateAgentParams{}, err
	}
	return db.CreateAgentParams{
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
	}, nil
}

// buildUpdateAgentParams converts a validated UpdateAgentRequest into
// the sqlc params shape. id is parsed by the caller from the URL.
func buildUpdateAgentParams(id uuid.UUID, req UpdateAgentRequest) (db.UpdateAgentParams, error) {
	llmID, err := parseAgentLLMID(req.LLMID)
	if err != nil {
		return db.UpdateAgentParams{}, err
	}
	knowledgeIDs, err := parseKnowledgeIDs(req.KnowledgeIDs)
	if err != nil {
		return db.UpdateAgentParams{}, err
	}
	return db.UpdateAgentParams{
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
	}, nil
}
