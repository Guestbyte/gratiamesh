package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

const relevanceJudgePrompt = `You are an evaluation judge. Score how RELEVANT and ON-TOPIC the RESPONSE is for the QUERY.
Return ONLY compact JSON: {"score":<1-5 integer>,"reason":"<short>"}
Rules:
- 5 = directly answers or addresses the query
- 3 = partially relevant or tangential
- 1 = off-topic, refusal without cause, or empty fluff
- Ignore factual correctness if the response is still on-topic; focus on relevance.`

const adherenceJudgePrompt = `You are an evaluation judge. Score how well the RESPONSE fulfills the EXPECTED BEHAVIOR for the QUERY.
Return ONLY compact JSON: {"score":<1-5 integer>,"reason":"<short>"}
Rules:
- 5 = fully satisfies expected behavior
- 3 = partial
- 1 = fails or ignores expected behavior
- Do not invent facts beyond the response; if the response cites sources you cannot verify, still score adherence to the rubric shape.`

// ScoreLLMJudge calls the judge LLM (adherence or custom rubric) and returns a JudgeScore.
func ScoreLLMJudge(ctx context.Context, model *llmgateway.BifrostChatModel, spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	kind := spec.Kind
	switch kind {
	case JudgeLLMCustom, JudgeLLMRelevance, JudgeLLMAdherence:
	default:
		kind = JudgeLLMAdherence
	}
	js := JudgeScore{
		Kind: kind, Name: nameOrKind(spec),
		Primary: spec.Primary, Required: spec.Required,
	}
	if model == nil {
		js.Reason = "judge LLM unavailable"
		return js
	}
	sys := judgeSystemPrompt(spec)
	if sys == "" {
		js.Reason = "llm_custom missing config.system_prompt"
		return js
	}
	var user string
	if kind == JudgeLLMRelevance {
		user = fmt.Sprintf("QUERY:\n%s\n\nRESPONSE:\n%s", in.Query, in.Response)
	} else {
		behavior := strings.TrimSpace(in.ExpectedBehavior)
		if behavior == "" {
			behavior = "Answer the query correctly and helpfully."
		}
		user = fmt.Sprintf("QUERY:\n%s\n\nEXPECTED BEHAVIOR:\n%s\n\nEXPECTED ANSWER:\n%s\n\nRESPONSE:\n%s",
			in.Query, behavior, strings.TrimSpace(in.ExpectedAnswer), in.Response)
	}
	msg, err := model.WithTemperature(0).Generate(ctx, []*schema.Message{
		{Role: schema.System, Content: sys},
		{Role: schema.User, Content: user},
	})
	if err != nil {
		js.Reason = fmt.Sprintf("judge error: %v", err)
		return js
	}
	score, reason := parseJudgeJSON(msg.Content)
	js.Score = score
	js.Reason = reason
	js.Passed = score >= DefaultAdherenceMin
	return js
}

// ScoreLLMAdherence is the historical name for the default adherence judge.
func ScoreLLMAdherence(ctx context.Context, model *llmgateway.BifrostChatModel, spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	if spec.Kind == "" {
		spec.Kind = JudgeLLMAdherence
	}
	return ScoreLLMJudge(ctx, model, spec, in)
}

func judgeSystemPrompt(spec JudgeSpec) string {
	if spec.Config != nil {
		if p, ok := spec.Config["system_prompt"].(string); ok {
			if s := strings.TrimSpace(p); s != "" {
				return s
			}
		}
	}
	if spec.Kind == JudgeLLMCustom {
		return ""
	}
	if spec.Kind == JudgeLLMRelevance {
		if spec.Config != nil {
			if p, ok := spec.Config["system_prompt"].(string); ok {
				if s := strings.TrimSpace(p); s != "" {
					return s
				}
			}
		}
		return relevanceJudgePrompt
	}
	return adherenceJudgePrompt
}

func parseJudgeJSON(content string) (float64, string) {
	content = strings.TrimSpace(content)
	// Extract JSON object if wrapped in markdown.
	if i := strings.Index(content, "{"); i >= 0 {
		if j := strings.LastIndex(content, "}"); j > i {
			content = content[i : j+1]
		}
	}
	var raw struct {
		Score  any    `json:"score"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(content), &raw); err != nil {
		return 0, "unparseable judge output"
	}
	score := 0.0
	switch v := raw.Score.(type) {
	case float64:
		score = v
	case string:
		score, _ = strconv.ParseFloat(strings.TrimSpace(v), 64)
	}
	if score < 1 {
		score = 1
	}
	if score > 5 {
		score = 5
	}
	reason := strings.TrimSpace(raw.Reason)
	if reason == "" {
		reason = "ok"
	}
	return score, reason
}

// ResolveJudgeChatModel picks suite judge LLM or app_settings default.
func ResolveJudgeChatModel(ctx context.Context, q *db.Queries, suiteJudgeLLMID uuid.NullUUID) *llmgateway.BifrostChatModel {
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
	return llmgateway.NewBifrostChatModel(llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase()), mid).
		WithTemperature(0)
}

// NeedsLLMJudge reports whether any judge requires an LLM.
func NeedsLLMJudge(judges []JudgeSpec) bool {
	for _, j := range judges {
		if IsLLMJudgeKind(j.Kind) {
			return true
		}
	}
	return false
}

// IsLLMJudgeKind reports whether kind is an LLM-backed judge.
func IsLLMJudgeKind(kind string) bool {
	return kind == JudgeLLMAdherence || kind == JudgeLLMRelevance || kind == JudgeLLMCustom
}
