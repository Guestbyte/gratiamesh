package jobs

import (
	"context"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
)

// resolveEntityExtractionModel picks the explicitly configured Bifrost chat model id
// for graph entity extraction and data-product materialize. Precedence:
//  1. per-collection graph_config.extraction_llm_id (UUID string)
//  2. app_settings.entity_extraction_llm_id
// Returns "" when neither is configured (never falls back to an unconfigured model).
func resolveEntityExtractionModel(ctx context.Context, q *db.Queries, collectionLLMID string) string {
	if q == nil {
		return ""
	}
	if mid := bifrostIDFromLLMUUID(ctx, q, collectionLLMID); mid != "" {
		return mid
	}
	settings, err := q.GetAppSettings(ctx)
	if err == nil && settings.EntityExtractionLLMID.Valid {
		if mid := bifrostIDFromLLMUUID(ctx, q, settings.EntityExtractionLLMID.UUID.String()); mid != "" {
			return mid
		}
	}
	return ""
}

func bifrostIDFromLLMUUID(ctx context.Context, q *db.Queries, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return ""
	}
	llm, err := q.GetLLMByID(ctx, id)
	if err != nil || !llm.Enabled {
		return ""
	}
	if llmgateway.IsPoolLLM(llm) {
		cfg, ok, perr := llmgateway.ParsePoolRouteConfig(llm.Extra)
		if perr != nil || !ok {
			return ""
		}
		eligible, _, prices, eerr := llmgateway.EvaluatePoolMembers(ctx, q, llm, cfg, llmgateway.PoolRequestRequirements{}, llmgateway.DefaultModelHealth, time.Now())
		if eerr != nil || len(eligible) == 0 {
			return ""
		}
		ordered := llmgateway.OrderPoolCandidates(eligible, cfg, llmgateway.DefaultModelHealth, prices, "")
		llm = ordered[0].LLM
	}
	mn := llmgateway.EffectiveModelName(llm.ModelName, llm.Name)
	// Always Bifrost-shaped provider/model. Do NOT use UpstreamChatModelID here:
	// when llm_providers.upstream=direct that returns OpenRouter-native ids
	// (e.g. "openai/gpt-6-luna") which Bifrost misroutes as provider=openai.
	return llmgateway.BifrostModelID(llm.Provider, mn)
}
