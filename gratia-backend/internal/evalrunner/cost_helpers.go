package evalrunner

import (
	"context"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/llmgateway"
)

func resolveAgentModelName(ctx context.Context, q *db.Queries, agent db.GratiaAgent) (string, string) {
	if agent.LLMID.Valid {
		if llm, err := q.GetLLMByID(ctx, agent.LLMID.UUID); err == nil {
			return llmgateway.EffectiveModelName(llm.ModelName, llm.Name), llm.Provider
		}
	}
	return agent.Name, ""
}

func caseCostUSD(prices eval.PriceTable, provider, modelName string, acc *llmgateway.UsageAccumulator) (float64, bool) {
	if acc == nil {
		return 0, false
	}
	total := int64(acc.PromptTokens + acc.CompletionTokens)
	if usd, ok := eval.UsageCostUSD(provider, modelName, prices, int64(acc.PromptTokens), int64(acc.CompletionTokens)); ok {
		return usd, true
	}
	return eval.FallbackTokenCost(total, USDPerToken), false
}
