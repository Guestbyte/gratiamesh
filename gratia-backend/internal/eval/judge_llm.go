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

const adherenceJudgePrompt = `You are an evaluation judge. Score how well the RESPONSE fulfills the EXPECTED BEHAVIOR for the QUERY.
Return ONLY compact JSON: {"score":<1-5 integer>,"reason":"<short>"}
Rules:
- 5 = fully satisfies expected behavior
- 3 = partial
- 1 = fails or ignores expected behavior
- Do not invent facts beyond the response; if the response cites sources you cannot verify, still score adherence to the rubric shape.`

// ScoreLLMAdherence calls judge LLM and returns a JudgeScore.
func ScoreLLMAdherence(ctx context.Context, model *llmgateway.BifrostChatModel, spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	js := JudgeScore{
		Kind: JudgeLLMAdherence, Name: nameOrKind(spec),
		Primary: spec.Primary, Required: spec.Required,
	}
	if model == nil {
		js.Reason = "judge LLM unavailable"
		return js
	}
	behavior := strings.TrimSpace(in.ExpectedBehavior)
	if behavior == "" {
		behavior = "Answer the query correctly and helpfully."
	}
	user := fmt.Sprintf("QUERY:\n%s\n\nEXPECTED BEHAVIOR:\n%s\n\nRESPONSE:\n%s",
		in.Query, behavior, in.Response)
	msg, err := model.WithTemperature(0).Generate(ctx, []*schema.Message{
		{Role: schema.System, Content: adherenceJudgePrompt},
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
