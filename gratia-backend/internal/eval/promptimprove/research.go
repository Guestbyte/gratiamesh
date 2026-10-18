package promptimprove

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

const researcherSystem = `You improve agent system prompts for evaluation quality.
Return ONLY compact JSON:
{"strategy":"<id>","hypothesis":"<short>","proposed_system_prompt":"<full replacement prompt>","risks":["…"]}
Rules:
- proposed_system_prompt must be a complete system prompt (not a diff).
- Prefer surgical changes aligned to the given strategy.
- Use failed_cases (query, expected_answer/behavior, actual response, judge_reason) to reinforce weak spots.
- Do not invent tools or knowledge the agent does not have.
- Keep the prompt in the same language as the baseline when possible.
- Never weaken evaluation by suggesting dataset changes.`

// ResearchContext is packed for the researcher LLM.
type ResearchContext struct {
	StrategyHint     string
	BaselinePrompt   string
	CurrentBest      string
	AgentName        string
	AgentDescription string
	Tools            []string
	KnowledgeIDs     []string
	FailedCases      []FailedCase
	TriedStrategies  []string
}

// FailedCase is a compact fail sample for the researcher.
type FailedCase struct {
	Query            string `json:"query"`
	ExpectedAnswer   string `json:"expected_answer,omitempty"`
	ExpectedBehavior string `json:"expected_behavior,omitempty"`
	Response         string `json:"response,omitempty"`
	JudgeReason      string `json:"judge_reason,omitempty"`
}

// Research proposes a new system prompt via LLM, or a deterministic fallback.
func Research(ctx context.Context, model *llmgateway.BifrostChatModel, in ResearchContext) (ResearchProposal, error) {
	strategy := strings.TrimSpace(in.StrategyHint)
	if strategy == "" {
		strategy = StrategyFormatContract
	}
	if model == nil {
		return FallbackProposal(in, strategy), nil
	}
	user, _ := json.Marshal(map[string]any{
		"strategy_hint":     strategy,
		"baseline_prompt":   in.BaselinePrompt,
		"current_best":      in.CurrentBest,
		"agent_name":        in.AgentName,
		"agent_description": in.AgentDescription,
		"tools":             in.Tools,
		"knowledge_ids":     in.KnowledgeIDs,
		"failed_cases":      in.FailedCases,
		"tried_strategies":  in.TriedStrategies,
		"strategy_catalog":  Strategies(),
	})
	msg, err := model.WithTemperature(0.2).Generate(ctx, []*schema.Message{
		{Role: schema.System, Content: researcherSystem},
		{Role: schema.User, Content: string(user)},
	})
	if err != nil {
		return FallbackProposal(in, strategy), nil
	}
	prop, perr := ParseResearchJSON(msg.Content)
	if perr != nil || strings.TrimSpace(prop.ProposedSystemPrompt) == "" {
		return FallbackProposal(in, strategy), nil
	}
	if prop.Strategy == "" {
		prop.Strategy = strategy
	}
	return prop, nil
}

// ParseResearchJSON extracts a ResearchProposal from model output.
func ParseResearchJSON(content string) (ResearchProposal, error) {
	content = strings.TrimSpace(content)
	if i := strings.Index(content, "{"); i >= 0 {
		if j := strings.LastIndex(content, "}"); j > i {
			content = content[i : j+1]
		}
	}
	var p ResearchProposal
	if err := json.Unmarshal([]byte(content), &p); err != nil {
		return ResearchProposal{}, err
	}
	p.ProposedSystemPrompt = strings.TrimSpace(p.ProposedSystemPrompt)
	p.Strategy = strings.TrimSpace(p.Strategy)
	p.Hypothesis = strings.TrimSpace(p.Hypothesis)
	return p, nil
}

// FallbackProposal appends a strategy directive to the best prompt (deterministic).
func FallbackProposal(in ResearchContext, strategy string) ResearchProposal {
	base := strings.TrimSpace(in.CurrentBest)
	if base == "" {
		base = strings.TrimSpace(in.BaselinePrompt)
	}
	directive := strategyDirective(strategy)
	prompt := base
	if !strings.Contains(base, directive) {
		if prompt != "" {
			prompt += "\n\n"
		}
		prompt += "## Auto-improve directive (" + strategy + ")\n" + directive
	}
	return ResearchProposal{
		Strategy:             strategy,
		Hypothesis:           "deterministic fallback: append strategy directive",
		ProposedSystemPrompt: prompt,
		Risks:                []string{"fallback without LLM researcher"},
	}
}

func strategyDirective(strategy string) string {
	switch strategy {
	case StrategyClarifyToolUse:
		return "Call tools only when needed; prefer one focused tool call; never spam tools."
	case StrategyTightenRAGCite:
		return "Ground answers in retrieved knowledge; if retrieval is empty, say you lack sources instead of inventing."
	case StrategyReduceHallucination:
		return "Do not invent facts, policies, or IDs. Ask a clarifying question when uncertain."
	case StrategyFormatContract:
		return "Match the expected answer shape and expected behavior from the evaluation rubric."
	case StrategyRoleScope:
		return "Stay in role; decline or redirect out-of-scope requests briefly."
	case StrategyRecoverFromRegression:
		return "Make a minimal surgical edit vs the previous rejected prompt; preserve what already worked."
	default:
		return "Improve clarity and adherence to expected behavior without changing tools."
	}
}

// ResolveResearcherModel picks an explicit LLM or falls back to suite judge / app default.
func ResolveResearcherModel(ctx context.Context, q *db.Queries, researcherLLMID uuid.NullUUID, suiteJudgeLLMID uuid.NullUUID) *llmgateway.BifrostChatModel {
	if researcherLLMID.Valid {
		llm, err := q.GetLLMByID(ctx, researcherLLMID.UUID)
		if err == nil && llm.Enabled {
			mid := llmgateway.BifrostModelID(llm.Provider, llmgateway.EffectiveModelName(llm.ModelName, llm.Name))
			if mid != "" {
				return llmgateway.NewBifrostChatModel(llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase()), mid)
			}
		}
	}
	// Reuse judge resolver path via temporary NullUUID dance — call judge helper from eval.
	return resolveViaJudgePath(ctx, q, suiteJudgeLLMID)
}

func resolveViaJudgePath(ctx context.Context, q *db.Queries, suiteJudgeLLMID uuid.NullUUID) *llmgateway.BifrostChatModel {
	var llmID uuid.UUID
	if suiteJudgeLLMID.Valid {
		llmID = suiteJudgeLLMID.UUID
	} else {
		settings, err := q.GetAppSettings(ctx)
		if err != nil || !settings.DefaultEvalJudgeLLMID.Valid {
			return nil
		}
		llmID = settings.DefaultEvalJudgeLLMID.UUID
	}
	llm, err := q.GetLLMByID(ctx, llmID)
	if err != nil || !llm.Enabled {
		return nil
	}
	mid := llmgateway.BifrostModelID(llm.Provider, llmgateway.EffectiveModelName(llm.ModelName, llm.Name))
	if mid == "" {
		return nil
	}
	return llmgateway.NewBifrostChatModel(llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase()), mid)
}

// BaselinePromptForSuite extracts the effective system prompt without mutating DB.
func BaselinePromptForSuite(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite) (string, error) {
	ov := ParseOverrides(suite.TargetOverrides)
	if ov != "" {
		return ov, nil
	}
	switch suite.TargetKind {
	case "llm":
		return "", nil
	case "agent":
		if !suite.TargetAgentID.Valid {
			return "", fmt.Errorf("suite missing target_agent_id")
		}
		agent, err := q.GetAgentByID(ctx, suite.TargetAgentID.UUID)
		if err != nil {
			return "", err
		}
		if agent.SystemPrompt.Valid {
			return agent.SystemPrompt.String, nil
		}
		return "", nil
	default:
		return "", fmt.Errorf("unsupported target_kind %s", suite.TargetKind)
	}
}

// ParseOverrides returns system_prompt from suite target_overrides if set.
func ParseOverrides(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var m struct {
		SystemPrompt *string `json:"system_prompt"`
	}
	if err := json.Unmarshal(raw, &m); err != nil || m.SystemPrompt == nil {
		return ""
	}
	return strings.TrimSpace(*m.SystemPrompt)
}
