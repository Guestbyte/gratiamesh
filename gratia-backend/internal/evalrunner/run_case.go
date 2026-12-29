package evalrunner

import (
	"context"
	"encoding/json"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/agents/memory"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type caseOutcome struct {
	Tokens         int
	CostUSD        float64
	CostFromPrices bool
	LatencyMs      int
	Passed         bool
	InfraError     bool
	JudgeScores    []eval.JudgeScore
}

func runOneCaseAgent(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	agent db.GratiaAgent,
	judges []eval.JudgeSpec,
	judgeModel *llmgateway.BifrostChatModel,
	thresholds eval.ThresholdsSpec,
	row db.GratiaEvalDatasetRow,
	prices eval.PriceTable,
) caseOutcome {
	start := time.Now()
	query := extractQuery(row.Input)
	expectedAnswer, expectedBehavior := extractExpected(row.Expected)
	out := caseOutcome{}

	if query == "" {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, 0, 0, 0, "empty query")
		out.InfraError = true
		return out
	}

	store := memory.NewSliceMessageStore([]*schema.Message{
		{Role: schema.User, Content: query},
	})
	ctx, usageAcc := llmgateway.WithUsageAccumulator(ctx)
	result, err := agentrun.Run(ctx, q, agent, agentrun.Options{
		SessionID: uuid.Nil,
		RunID:     uuid.New(),
		Store:     store,
	})
	latency := int(time.Since(start).Milliseconds())
	tokens := 0
	if usageAcc != nil {
		tokens = int(usageAcc.PromptTokens + usageAcc.CompletionTokens)
	}
	modelName, provider := resolveAgentModelName(ctx, q, agent)
	cost, priced := caseCostUSD(prices, provider, modelName, usageAcc)
	out.Tokens = tokens
	out.CostUSD = cost
	out.CostFromPrices = priced

	if run.CreatedBy.Valid && tokens > 0 {
		recordEvalUsage(ctx, q, run, agent, usageAcc, latency)
	}

	if err != nil {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, latency, tokens, cost, err.Error())
		out.InfraError = true
		return out
	}

	responseText := ""
	if result.Message != nil {
		responseText = result.Message.Content
	}
	trace := eval.BuildExecutionTrace(result.ToolExecutions, result.ToolRounds, result.GuardrailKind)
	respMap := map[string]any{
		"content": responseText,
		"agent":   agent.Name,
		"trace":   trace,
	}
	if ev, err := agentrun.EvidenceJSON(result); err == nil && len(ev) > 0 {
		respMap["evidence"] = json.RawMessage(ev)
	}
	respJSON, _ := json.Marshal(respMap)
	return finishCaseJudges(ctx, q, run, row, query, expectedAnswer, expectedBehavior, responseText, trace, respJSON, judges, judgeModel, thresholds, latency, tokens, cost, out)
}

func runOneCaseLLM(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	model *llmgateway.BifrostChatModel,
	llm db.GratiaLLM,
	overrides eval.TargetOverridesSpec,
	judges []eval.JudgeSpec,
	judgeModel *llmgateway.BifrostChatModel,
	thresholds eval.ThresholdsSpec,
	row db.GratiaEvalDatasetRow,
	prices eval.PriceTable,
) caseOutcome {
	start := time.Now()
	query := extractQuery(row.Input)
	expectedAnswer, expectedBehavior := extractExpected(row.Expected)
	out := caseOutcome{}

	if query == "" {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, 0, 0, 0, "empty query")
		out.InfraError = true
		return out
	}
	if model == nil {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, 0, 0, 0, "target llm unavailable")
		out.InfraError = true
		return out
	}

	msgs := make([]*schema.Message, 0, 2)
	if sys := eval.EffectiveSystemPrompt(overrides); sys != "" {
		msgs = append(msgs, &schema.Message{Role: schema.System, Content: sys})
	}
	msgs = append(msgs, &schema.Message{Role: schema.User, Content: query})

	ctx, usageAcc := llmgateway.WithUsageAccumulator(ctx)
	result, err := model.Generate(ctx, msgs)
	latency := int(time.Since(start).Milliseconds())
	tokens := 0
	if usageAcc != nil {
		tokens = int(usageAcc.PromptTokens + usageAcc.CompletionTokens)
	}
	modelName := llmgateway.EffectiveModelName(llm.ModelName, llm.Name)
	cost, priced := caseCostUSD(prices, llm.Provider, modelName, usageAcc)
	out.Tokens = tokens
	out.CostUSD = cost
	out.CostFromPrices = priced

	if run.CreatedBy.Valid && tokens > 0 {
		recordEvalUsageLLM(ctx, q, run, llm, usageAcc, latency)
	}

	if err != nil {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, latency, tokens, cost, err.Error())
		out.InfraError = true
		return out
	}

	responseText := ""
	if result != nil {
		responseText = result.Content
	}
	respJSON, _ := json.Marshal(map[string]any{
		"content": responseText,
		"llm":     llm.Name,
		"model":   llm.ModelName,
	})
	return finishCaseJudges(ctx, q, run, row, query, expectedAnswer, expectedBehavior, responseText, nil, respJSON, judges, judgeModel, thresholds, latency, tokens, cost, out)
}
