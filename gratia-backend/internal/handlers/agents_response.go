package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/eval"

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
	CostCenter           string                 `json:"cost_center"`
	ID                   uuid.UUID              `json:"id"`
	Indicator            string                 `json:"indicator"`
	Name                 string                 `json:"name"`
	AgentType            string                 `json:"agentType"`
	LLMProviderID        uuid.NullUUID          `json:"llmProviderId"`
	SystemPrompt         pgtype.Text            `json:"systemPrompt"`
	Enabled              bool                   `json:"enabled"`
	AvatarURL            pgtype.Text            `json:"avatarUrl"`
	KnowledgeIds         []uuid.UUID            `json:"knowledgeIds"`
	DataProductIds       []uuid.UUID            `json:"dataProductIds"`
	GlossaryIds          []uuid.UUID            `json:"glossaryIds"`
	ChatMemoryLimit      int32                  `json:"chatMemoryLimit"`
	CreatedAt            pgtype.Timestamptz     `json:"createdAt"`
	UpdatedAt            pgtype.Timestamptz     `json:"updatedAt"`
	LLMID                uuid.NullUUID          `json:"llmId"`
	LlmDisplayName       string                 `json:"llmDisplayName,omitempty"`
	Description          pgtype.Text            `json:"description"`
	Temperature          pgtype.Float8          `json:"temperature"`
	ReasoningEffort      pgtype.Text            `json:"reasoningEffort"`
	AvatarStorageKey     pgtype.Text            `json:"avatarStorageKey"`
	OrchestrationConfig  agentOrchestrationJSON `json:"orchestrationConfig"`
	TokenQuota           any                    `json:"tokenQuota,omitempty"`
	RunBudget            any                    `json:"runBudget,omitempty"`
	ContextPolicy        any                    `json:"contextPolicy,omitempty"`
	RequireRAGCitation   bool                   `json:"requireRagCitation"`
	RequireCitation      bool                   `json:"requireCitation"` // same DB flag; preferred API name
	RequireLiteralQuotes bool                   `json:"requireLiteralQuotes"`
	StreamResponses      bool                   `json:"streamResponses"`
	ShowExecutionSteps   bool                   `json:"showExecutionSteps"`
	OutputSchema         any                    `json:"outputSchema,omitempty"`
	ToolHITL             any                    `json:"toolHitl,omitempty"`
	ToolPolicy           any                    `json:"toolPolicy,omitempty"`
	SandboxConfig        any                    `json:"sandbox_config,omitempty"`
	PIIPolicy            string                 `json:"piiPolicy"`
	SponsorID            uuid.UUID              `json:"sponsorId"`
	SponsorInferred      bool                   `json:"sponsorInferred"`
	SponsorOrphaned      bool                   `json:"sponsorOrphaned"`
	EvalSuiteID          uuid.NullUUID          `json:"evalSuiteId"`
	EvalWarning          *eval.EvalWarning      `json:"evalWarning,omitempty"`
	DataContractWarning  string                 `json:"dataContractWarning,omitempty"`
	ToolIDs              []uuid.UUID            `json:"toolIds,omitempty"`
	ToolGroupIDs         []uuid.UUID            `json:"toolGroupIds,omitempty"`
	EffectiveToolIDs     []uuid.UUID            `json:"effectiveToolIds,omitempty"`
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

func newAgentResponse(a db.GratiaAgent, toolIDs, toolGroupIDs, effectiveToolIDs []uuid.UUID) agentResponse {
	return agentResponse{
		ID:                   a.ID,
		Indicator:            a.Indicator,
		Name:                 a.Name,
		AgentType:            a.AgentType,
		LLMProviderID:        a.LLMProviderID,
		SystemPrompt:         a.SystemPrompt,
		Enabled:              a.Enabled,
		AvatarURL:            a.AvatarURL,
		KnowledgeIds:         a.KnowledgeIds,
		DataProductIds:       a.DataProductIds,
		GlossaryIds:          a.GlossaryIds,
		ChatMemoryLimit:      a.ChatMemoryLimit,
		CreatedAt:            a.CreatedAt,
		UpdatedAt:            a.UpdatedAt,
		LLMID:                a.LLMID,
		Description:          a.Description,
		CostCenter:           a.CostCenter,
		Temperature:          a.Temperature,
		ReasoningEffort:      a.ReasoningEffort,
		AvatarStorageKey:     a.AvatarStorageKey,
		OrchestrationConfig:  orchestrationConfigForAPI(a.OrchestrationConfig),
		TokenQuota:           tokenQuotaAPI(a.TokenQuota),
		RunBudget:            tokenQuotaAPI(a.RunBudget),
		ContextPolicy:        tokenQuotaAPI(a.ContextPolicy),
		RequireRAGCitation:   a.RequireRagCitation,
		RequireCitation:      a.RequireRagCitation,
		RequireLiteralQuotes: a.RequireLiteralQuotes && a.RequireRagCitation,
		StreamResponses:      a.StreamResponses,
		ShowExecutionSteps:   a.ShowExecutionSteps,
		OutputSchema:         tokenQuotaAPI(a.OutputSchema),
		ToolHITL:             tokenQuotaAPI(a.ToolHitl),
		ToolPolicy:           tokenQuotaAPI(a.ToolPolicy),
		SandboxConfig:        tokenQuotaAPI(a.SandboxConfig),
		PIIPolicy:            a.PiiPolicy,
		SponsorID:            a.SponsorID,
		SponsorInferred:      a.SponsorInferred,
		SponsorOrphaned:      a.SponsorOrphaned,
		EvalSuiteID:          a.EvalSuiteID,
		ToolIDs:              toolIDs,
		ToolGroupIDs:         toolGroupIDs,
		EffectiveToolIDs:     effectiveToolIDs,
	}
}

// toolIDsForAgent returns direct tool bindings only.
func toolIDsForAgent(ctx context.Context, agentID uuid.UUID) []uuid.UUID {
	tools, err := db.New(db.Pool).ListDirectToolsForAgent(ctx, agentID)
	if err != nil {
		return nil
	}
	out := make([]uuid.UUID, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.ID)
	}
	return out
}

func toolGroupIDsForAgent(ctx context.Context, agentID uuid.UUID) []uuid.UUID {
	groups, err := db.New(db.Pool).ListAgentToolGroups(ctx, agentID)
	if err != nil {
		return nil
	}
	out := make([]uuid.UUID, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.ID)
	}
	return out
}

func effectiveToolIDsForAgent(ctx context.Context, agentID uuid.UUID) []uuid.UUID {
	tools, err := db.New(db.Pool).ListEffectiveToolsForAgent(ctx, agentID)
	if err != nil {
		return nil
	}
	out := make([]uuid.UUID, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.ID)
	}
	return out
}

// 30s snapshot. Cleared on agent tool bind; other tool edits wait for TTL.
const agentToolSnapTTL = 30 * time.Second

type agentToolSnap struct {
	direct, groups, effective []uuid.UUID
	exp                       time.Time
}

var agentToolSnaps sync.Map

func invalidateAgentToolSnap(agentID uuid.UUID) {
	agentToolSnaps.Delete(agentID)
}

// InvalidateAllAgentToolSnaps clears tool/LLM list caches (tool or group CRUD).
func InvalidateAllAgentToolSnaps() {
	agentToolSnaps.Range(func(k, _ any) bool {
		agentToolSnaps.Delete(k)
		return true
	})
	llmNameSnaps.Range(func(k, _ any) bool {
		llmNameSnaps.Delete(k)
		return true
	})
}

func toolSnapForAgent(ctx context.Context, agentID uuid.UUID) (direct, groups, effective []uuid.UUID) {
	if v, ok := agentToolSnaps.Load(agentID); ok {
		s := v.(agentToolSnap)
		if time.Now().Before(s.exp) {
			return s.direct, s.groups, s.effective
		}
	}
	direct = toolIDsForAgent(ctx, agentID)
	groups = toolGroupIDsForAgent(ctx, agentID)
	effective = effectiveToolIDsForAgent(ctx, agentID)
	agentToolSnaps.Store(agentID, agentToolSnap{
		direct: direct, groups: groups, effective: effective,
		exp: time.Now().Add(agentToolSnapTTL),
	})
	return direct, groups, effective
}

type llmNameSnap struct {
	name string
	exp  time.Time
}

var llmNameSnaps sync.Map

func llmDisplayName(ctx context.Context, queries *db.Queries, id uuid.UUID) string {
	if v, ok := llmNameSnaps.Load(id); ok {
		s := v.(llmNameSnap)
		if time.Now().Before(s.exp) {
			return s.name
		}
	}
	name := ""
	if llm, err := queries.GetLLMByID(ctx, id); err == nil {
		name = llm.ModelName
		if name == "" {
			name = llm.Name
		}
	}
	llmNameSnaps.Store(id, llmNameSnap{name: name, exp: time.Now().Add(agentToolSnapTTL)})
	return name
}

func writeAgentJSON(w http.ResponseWriter, status int, ctx context.Context, agent db.GratiaAgent) {
	writeAgentJSONWithWarn(w, status, ctx, agent, "")
}

// writeAgentJSONWithWarn also attaches an optional data-contract soft warning
// (populated when the agent binds to data products with a failed contract).
func writeAgentJSONWithWarn(w http.ResponseWriter, status int, ctx context.Context, agent db.GratiaAgent, warn string) {
	direct, groups, effective := toolSnapForAgent(ctx, agent.ID)
	resp := newAgentResponse(agent, direct, groups, effective)
	resp.EvalWarning = evalSoftGateForAgent(ctx, agent)
	if warn != "" {
		resp.DataContractWarning = warn
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func evalSoftGateForAgent(ctx context.Context, agent db.GratiaAgent) *eval.EvalWarning {
	if !agent.EvalSuiteID.Valid {
		return nil
	}
	q := db.New(db.Pool)
	suite, err := q.GetEvalSuiteByID(ctx, agent.EvalSuiteID.UUID)
	if err != nil {
		return nil
	}
	run, err := q.GetLatestCompletedEvalRunForSuite(ctx, suite.ID)
	if err != nil {
		return nil
	}
	return eval.SoftGateFromRun(suite.Name, suite.Thresholds, run.Summary, run.Comparison, suite.ID.String(), run.ID.String())
}

func writeAgentsJSON(w http.ResponseWriter, ctx context.Context, agents []db.GratiaAgent) {
	queries := db.New(db.Pool)
	out := make([]agentResponse, 0, len(agents))
	for _, a := range agents {
		direct, groups, effective := toolSnapForAgent(ctx, a.ID)
		resp := newAgentResponse(a, direct, groups, effective)
		resp.EvalWarning = evalSoftGateForAgent(ctx, a)
		if a.LLMID.Valid {
			resp.LlmDisplayName = llmDisplayName(ctx, queries, a.LLMID.UUID)
		}
		out = append(out, resp)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
