package handlers

import (
	"encoding/json"
	"errors"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Payload <-> sqlc parameter conversion for the agents CRUD endpoints.
// Lives next to handlers/agents.go but is pure (no http.ResponseWriter),
// so it can be unit tested without spinning up a router.

// OrchestrationConfigRequest is the JSON topology for chain/supervisor agents.
type OrchestrationConfigRequest struct {
	Children []string `json:"children,omitempty"`
	Steps    []string `json:"steps,omitempty"`
}

// CreateAgentRequest is the JSON body for POST /api/v1/agents.
type CreateAgentRequest struct {
	CostCenter           string                      `json:"cost_center,omitempty"`
	Indicator            string                      `json:"indicator,omitempty"`
	Name                 string                      `json:"name"`
	AgentType            string                      `json:"agent_type"`
	LLMID                string                      `json:"llm_id,omitempty"`
	Description          string                      `json:"description,omitempty"`
	SystemPrompt         string                      `json:"system_prompt,omitempty"`
	Temperature          *float64                    `json:"temperature,omitempty"`
	ReasoningEffort      *string                     `json:"reasoning_effort,omitempty"`
	Enabled              bool                        `json:"enabled"`
	KnowledgeIDs         []string                    `json:"knowledge_ids,omitempty"`
	ToolIDs              []string                    `json:"tool_ids,omitempty"`
	ToolGroupIDs         []string                    `json:"tool_group_ids,omitempty"`
	DataProductIDs       *[]string                   `json:"data_product_ids,omitempty"`
	GlossaryIDs          *[]string                   `json:"glossary_ids,omitempty"`
	ChatMemoryLimit      int32                       `json:"chat_memory_limit"`
	OrchestrationConfig  *OrchestrationConfigRequest `json:"orchestration_config,omitempty"`
	TokenQuota           OptionalQuota               `json:"token_quota"`
	RunBudget            OptionalRunBudget           `json:"run_budget"`
	ContextPolicy        OptionalRunBudget           `json:"context_policy"`
	RequireRAGCitation   OptionalBool                `json:"require_rag_citation"`
	RequireCitation      OptionalBool                `json:"require_citation"` // preferred alias of require_rag_citation
	RequireLiteralQuotes OptionalBool                `json:"require_literal_quotes"`
	StreamResponses      OptionalBool                `json:"stream_responses"`
	ShowExecutionSteps   OptionalBool                `json:"show_execution_steps"`
	OutputSchema         OptionalRunBudget           `json:"output_schema"`
	SponsorID            string                      `json:"sponsor_id,omitempty"`
	SandboxConfig        json.RawMessage             `json:"sandbox_config,omitempty"`
}

// UpdateAgentRequest is the JSON body for PATCH /api/v1/agents/{id}.
// Identical to CreateAgentRequest minus Indicator (which is immutable
// once the agent exists).
type UpdateAgentRequest struct {
	CostCenter           *string                     `json:"cost_center,omitempty"`
	Name                 string                      `json:"name"`
	AgentType            string                      `json:"agent_type"`
	LLMID                string                      `json:"llm_id,omitempty"`
	Description          string                      `json:"description,omitempty"`
	SystemPrompt         string                      `json:"system_prompt,omitempty"`
	Temperature          *float64                    `json:"temperature,omitempty"`
	ReasoningEffort      *string                     `json:"reasoning_effort,omitempty"`
	Enabled              bool                        `json:"enabled"`
	KnowledgeIDs         []string                    `json:"knowledge_ids,omitempty"`
	ToolIDs              []string                    `json:"tool_ids,omitempty"`
	ToolGroupIDs         []string                    `json:"tool_group_ids,omitempty"`
	DataProductIDs       *[]string                   `json:"data_product_ids,omitempty"`
	GlossaryIDs          *[]string                   `json:"glossary_ids,omitempty"`
	ChatMemoryLimit      int32                       `json:"chat_memory_limit"`
	OrchestrationConfig  *OrchestrationConfigRequest `json:"orchestration_config,omitempty"`
	TokenQuota           OptionalQuota               `json:"token_quota"`
	RunBudget            OptionalRunBudget           `json:"run_budget"`
	ContextPolicy        OptionalRunBudget           `json:"context_policy"`
	RequireRAGCitation   OptionalBool                `json:"require_rag_citation"`
	RequireCitation      OptionalBool                `json:"require_citation"` // preferred alias of require_rag_citation
	RequireLiteralQuotes OptionalBool                `json:"require_literal_quotes"`
	StreamResponses      OptionalBool                `json:"stream_responses"`
	ShowExecutionSteps   OptionalBool                `json:"show_execution_steps"`
	OutputSchema         OptionalRunBudget           `json:"output_schema"`
	ToolHITLMutating     *bool                       `json:"tool_hitl_mutating,omitempty"`
	ToolHITL             json.RawMessage             `json:"tool_hitl,omitempty"` // full policy replace when set
	PIIPolicy            *string                     `json:"pii_policy,omitempty"`
	ToolPolicyAllow      *[]string                   `json:"tool_policy_allow,omitempty"`
	ToolPolicyDeny       *[]string                   `json:"tool_policy_deny,omitempty"`
	SandboxConfig        json.RawMessage             `json:"sandbox_config,omitempty"`
}

// ErrInvalidLLMID and ErrInvalidKnowledgeID are returned by the
// parse helpers so the caller can map them to the right 400 message.
var (
	ErrInvalidLLMID           = errors.New("invalid llm_id")
	ErrInvalidKnowledgeID     = errors.New("invalid knowledge_id")
	ErrInvalidToolID          = errors.New("invalid tool_id")
	ErrInvalidToolGroupID     = errors.New("invalid tool_group_id")
	ErrInvalidAgentName       = errors.New("name is required")
	ErrInvalidReasoningEffort = errors.New("invalid reasoning_effort")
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

func parseToolIDs(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	for _, k := range raw {
		id, err := uuid.Parse(k)
		if err != nil {
			return nil, ErrInvalidToolID
		}
		out = append(out, id)
	}
	return out, nil
}

func parseToolGroupIDs(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	for _, k := range raw {
		id, err := uuid.Parse(k)
		if err != nil {
			return nil, ErrInvalidToolGroupID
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

func parseOrchestrationConfig(req *OrchestrationConfigRequest, agentType string) ([]byte, error) {
	if req == nil {
		return []byte("{}"), nil
	}
	mode := agents.NormalizeAgentType(agentType)
	cfg := agents.OrchestrationConfig{}
	switch mode {
	case agents.TypeSupervisor:
		ids, err := parseKnowledgeIDs(req.Children)
		if err != nil {
			return nil, err
		}
		cfg.Children = ids
	case agents.TypeChain:
		ids, err := parseKnowledgeIDs(req.Steps)
		if err != nil {
			return nil, err
		}
		cfg.Steps = ids
	}
	return agents.MarshalOrchestrationConfig(cfg)
}

// buildCreateAgentParams converts a validated CreateAgentRequest into the
// sqlc params shape. indicator must already be resolved to a unique value.
func buildCreateAgentParams(indicator string, req CreateAgentRequest) (db.CreateAgentParams, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return db.CreateAgentParams{}, ErrInvalidAgentName
	}
	agentType, err := agents.ValidateAgentType(req.AgentType)
	if err != nil {
		return db.CreateAgentParams{}, err
	}
	llmID, err := parseAgentLLMID(req.LLMID)
	if err != nil {
		return db.CreateAgentParams{}, err
	}
	knowledgeIDs, err := parseKnowledgeIDs(req.KnowledgeIDs)
	if err != nil {
		return db.CreateAgentParams{}, err
	}
	orchJSON, err := parseOrchestrationConfig(req.OrchestrationConfig, agentType)
	if err != nil {
		return db.CreateAgentParams{}, err
	}
	limit := req.ChatMemoryLimit
	if limit <= 0 {
		limit = 20
	}
	var tq []byte
	if req.TokenQuota.Set {
		tq, err = encodeTokenQuotaForStore(req.TokenQuota.Raw, "UTC")
		if err != nil {
			return db.CreateAgentParams{}, err
		}
	}
	var rb []byte
	if req.RunBudget.Set {
		rb, err = encodeRunBudgetForStore(req.RunBudget.Raw)
		if err != nil {
			return db.CreateAgentParams{}, err
		}
	}
	var cp []byte
	if req.ContextPolicy.Set {
		cp, err = encodeContextPolicyForStore(req.ContextPolicy.Raw)
		if err != nil {
			return db.CreateAgentParams{}, err
		}
	}
	cite := resolveRequireCitation(req.RequireCitation, req.RequireRAGCitation, false)
	var stream pgtype.Bool
	if req.StreamResponses.Set {
		stream = pgtype.Bool{Bool: req.StreamResponses.Value, Valid: true}
	}
	var steps pgtype.Bool
	if req.ShowExecutionSteps.Set {
		steps = pgtype.Bool{Bool: req.ShowExecutionSteps.Value, Valid: true}
	}
	effort, ok := llmgateway.ReasoningEffortField(req.ReasoningEffort)
	if !ok {
		return db.CreateAgentParams{}, ErrInvalidReasoningEffort
	}
	return db.CreateAgentParams{
		Indicator:           indicator,
		Name:                name,
		AgentType:           agentType,
		LLMID:               llmID,
		Description:         agentDescriptionField(req.Description),
		SystemPrompt:        pgtype.Text{String: req.SystemPrompt, Valid: req.SystemPrompt != ""},
		Temperature:         agentTemperatureField(req.Temperature),
		Enabled:             req.Enabled,
		KnowledgeIds:        knowledgeIDs,
		ChatMemoryLimit:     limit,
		OrchestrationConfig: orchJSON,
		TokenQuota:          tq,
		RunBudget:           rb,
		RequireRagCitation:  cite,
		ReasoningEffort:     effort,
		ContextPolicy:       cp,
		StreamResponses:     stream,
		ShowExecutionSteps:  steps,
	}, nil
}

// buildUpdateAgentParams converts a validated UpdateAgentRequest into
// the sqlc params shape. id is parsed by the caller from the URL.
// existingQuota / existingBudget / existingCite / existingPolicy are used when fields are omitted.
func buildUpdateAgentParams(id uuid.UUID, req UpdateAgentRequest, existingQuota, existingBudget, existingPolicy []byte, existingCite, existingStream, existingSteps bool) (db.UpdateAgentParams, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return db.UpdateAgentParams{}, ErrInvalidAgentName
	}
	agentType, err := agents.ValidateAgentType(req.AgentType)
	if err != nil {
		return db.UpdateAgentParams{}, err
	}
	llmID, err := parseAgentLLMID(req.LLMID)
	if err != nil {
		return db.UpdateAgentParams{}, err
	}
	knowledgeIDs, err := parseKnowledgeIDs(req.KnowledgeIDs)
	if err != nil {
		return db.UpdateAgentParams{}, err
	}
	var orchJSON []byte
	if req.OrchestrationConfig != nil {
		orchJSON, err = parseOrchestrationConfig(req.OrchestrationConfig, agentType)
		if err != nil {
			return db.UpdateAgentParams{}, err
		}
	}
	limit := req.ChatMemoryLimit
	if limit <= 0 {
		limit = 20
	}
	tq := existingQuota
	if req.TokenQuota.Set {
		tq, err = encodeTokenQuotaForStore(req.TokenQuota.Raw, "UTC")
		if err != nil {
			return db.UpdateAgentParams{}, err
		}
	}
	rb := existingBudget
	if req.RunBudget.Set {
		rb, err = encodeRunBudgetForStore(req.RunBudget.Raw)
		if err != nil {
			return db.UpdateAgentParams{}, err
		}
	}
	cp := existingPolicy
	if req.ContextPolicy.Set {
		cp, err = encodeContextPolicyForStore(req.ContextPolicy.Raw)
		if err != nil {
			return db.UpdateAgentParams{}, err
		}
	}
	cite := pgtype.Bool{Bool: resolveRequireCitation(req.RequireCitation, req.RequireRAGCitation, existingCite), Valid: true}
	stream := pgtype.Bool{Bool: existingStream, Valid: true}
	if req.StreamResponses.Set {
		stream = pgtype.Bool{Bool: req.StreamResponses.Value, Valid: true}
	}
	steps := pgtype.Bool{Bool: existingSteps, Valid: true}
	if req.ShowExecutionSteps.Set {
		steps = pgtype.Bool{Bool: req.ShowExecutionSteps.Value, Valid: true}
	}
	effort, ok := llmgateway.ReasoningEffortField(req.ReasoningEffort)
	if !ok {
		return db.UpdateAgentParams{}, ErrInvalidReasoningEffort
	}
	return db.UpdateAgentParams{
		ID:                  id,
		Name:                name,
		AgentType:           agentType,
		LLMID:               llmID,
		Description:         agentDescriptionField(req.Description),
		SystemPrompt:        pgtype.Text{String: req.SystemPrompt, Valid: req.SystemPrompt != ""},
		Temperature:         agentTemperatureField(req.Temperature),
		Enabled:             req.Enabled,
		KnowledgeIds:        knowledgeIDs,
		ChatMemoryLimit:     limit,
		OrchestrationConfig: orchJSON,
		TokenQuota:          tq,
		RunBudget:           rb,
		RequireRagCitation:  cite,
		ReasoningEffort:     effort,
		ContextPolicy:       cp,
		StreamResponses:     stream,
		ShowExecutionSteps:  steps,
	}, nil
}

// resolveRequireCitation prefers require_citation over require_rag_citation alias.
func resolveRequireCitation(preferred, alias OptionalBool, existing bool) bool {
	if preferred.Set {
		return preferred.Value
	}
	if alias.Set {
		return alias.Value
	}
	return existing
}
