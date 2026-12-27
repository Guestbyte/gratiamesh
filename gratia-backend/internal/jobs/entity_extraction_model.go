package jobs

import (
	"context"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
)

// resolveEntityExtractionModel picks the Bifrost chat model id for graph
// entity extraction and data-product materialize. Precedence:
//  1. per-collection graph_config.extraction_llm_id (UUID string)
//  2. app_settings.entity_extraction_llm_id
//  3. first enabled non-embedding LLM in catalog
//  4. textgraphsvc.DefaultEntityExtractionModel
func resolveEntityExtractionModel(ctx context.Context, q *db.Queries, collectionLLMID string) string {
	if q == nil {
		return textgraphsvc.DefaultEntityExtractionModel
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
	if mid := firstEnabledChatBifrostID(ctx, q); mid != "" {
		return mid
	}
	return textgraphsvc.DefaultEntityExtractionModel
}

func firstEnabledChatBifrostID(ctx context.Context, q *db.Queries) string {
	llms, err := q.ListLLMs(ctx)
	if err != nil {
		return ""
	}
	for _, llm := range llms {
		if !llm.Enabled || llmgateway.IsPoolLLM(llm) {
			continue
		}
		mn := strings.ToLower(llm.ModelName + " " + llm.Name)
		if strings.Contains(mn, "embed") {
			continue
		}
		extra := strings.ToLower(string(llm.Extra))
		if strings.Contains(extra, `"type":"embeddings"`) || strings.Contains(extra, `"type": "embeddings"`) {
			continue
		}
		if mid := bifrostIDFromLLMUUID(ctx, q, llm.ID.String()); mid != "" {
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
