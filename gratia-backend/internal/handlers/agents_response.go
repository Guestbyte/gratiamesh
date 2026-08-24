package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"gratia/internal/agents"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// agentOrchestrationJSON is the API shape for supervisor/chain topology.
type agentOrchestrationJSON struct {
	Children []string `json:"children,omitempty"`
	Steps    []string `json:"steps,omitempty"`
}

// agentResponse serializes agents with orchestration_config as JSON object (not base64 []byte).
type agentResponse struct {
	ID                  uuid.UUID              `json:"id"`
	Indicator           string                 `json:"indicator"`
	Name                string                 `json:"name"`
	AgentType           string                 `json:"agentType"`
	LLMProviderID       uuid.NullUUID          `json:"llmProviderId"`
	SystemPrompt        pgtype.Text            `json:"systemPrompt"`
	Enabled             bool                   `json:"enabled"`
	AvatarURL           pgtype.Text            `json:"avatarUrl"`
	KnowledgeIds        []uuid.UUID            `json:"knowledgeIds"`
	DataProductIds      []uuid.UUID            `json:"dataProductIds"`
	GlossaryIds         []uuid.UUID            `json:"glossaryIds"`
	ChatMemoryLimit     int32                  `json:"chatMemoryLimit"`
	CreatedAt           pgtype.Timestamptz     `json:"createdAt"`
	UpdatedAt           pgtype.Timestamptz     `json:"updatedAt"`
	LLMID               uuid.NullUUID          `json:"llmId"`
	Description         pgtype.Text            `json:"description"`
	Temperature         pgtype.Float8          `json:"temperature"`
	AvatarStorageKey    pgtype.Text            `json:"avatarStorageKey"`
	OrchestrationConfig agentOrchestrationJSON `json:"orchestrationConfig"`
	TokenQuota          any                    `json:"tokenQuota,omitempty"`
	RunBudget           any                    `json:"runBudget,omitempty"`
	RequireRAGCitation  bool                   `json:"requireRagCitation"`
	ToolIDs             []uuid.UUID            `json:"toolIds,omitempty"`
}

func orchestrationConfigForAPI(raw []byte) agentOrchestrationJSON {
	cfg := agents.ParseOrchestrationConfig(raw)
	out := agentOrchestrationJSON{}
	for _, id := range cfg.Children {
		out.Children = append(out.Children, id.String())
	}
	for _, id := range cfg.Steps {
		out.Steps = append(out.Steps, id.String())
	}
	return out
}

func newAgentResponse(a db.GratiaAgent, toolIDs []uuid.UUID) agentResponse {
	return agentResponse{
		ID:                  a.ID,
		Indicator:           a.Indicator,
		Name:                a.Name,
		AgentType:           a.AgentType,
		LLMProviderID:       a.LLMProviderID,
		SystemPrompt:        a.SystemPrompt,
		Enabled:             a.Enabled,
		AvatarURL:           a.AvatarURL,
		KnowledgeIds:        a.KnowledgeIds,
		DataProductIds:      a.DataProductIds,
		GlossaryIds:         a.GlossaryIds,
		ChatMemoryLimit:     a.ChatMemoryLimit,
		CreatedAt:           a.CreatedAt,
		UpdatedAt:           a.UpdatedAt,
		LLMID:               a.LLMID,
		Description:         a.Description,
		Temperature:         a.Temperature,
		AvatarStorageKey:    a.AvatarStorageKey,
		OrchestrationConfig: orchestrationConfigForAPI(a.OrchestrationConfig),
		TokenQuota:          tokenQuotaAPI(a.TokenQuota),
		RunBudget:           tokenQuotaAPI(a.RunBudget),
		RequireRAGCitation:  a.RequireRagCitation,
		ToolIDs:             toolIDs,
	}
}

// toolIDsForAgent returns the enabled tool UUIDs bound to an agent.
func toolIDsForAgent(ctx context.Context, agentID uuid.UUID) []uuid.UUID {
	tools, err := db.New(db.Pool).ListToolsForAgent(ctx, agentID)
	if err != nil {
		return nil
	}
	out := make([]uuid.UUID, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.ID)
	}
	return out
}

func writeAgentJSON(w http.ResponseWriter, status int, ctx context.Context, agent db.GratiaAgent) {
	ids := toolIDsForAgent(ctx, agent.ID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newAgentResponse(agent, ids))
}

func writeAgentsJSON(w http.ResponseWriter, ctx context.Context, agents []db.GratiaAgent) {
	out := make([]agentResponse, 0, len(agents))
	for _, a := range agents {
		ids := toolIDsForAgent(ctx, a.ID)
		out = append(out, newAgentResponse(a, ids))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
