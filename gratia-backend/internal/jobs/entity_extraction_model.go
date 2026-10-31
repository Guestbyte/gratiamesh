package jobs

import (
	"context"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
)

// resolveEntityExtractionModel picks the Bifrost chat model id for graph
// entity extraction. Precedence:
//  1. per-collection graph_config.extraction_llm_id (UUID string)
//  2. app_settings.entity_extraction_llm_id
//  3. textgraphsvc.DefaultEntityExtractionModel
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
	return textgraphsvc.DefaultEntityExtractionModel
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
	mn := llmgateway.EffectiveModelName(llm.ModelName, llm.Name)
	mid, err := llmgateway.UpstreamChatModelID(ctx, q, llm)
	if err != nil || mid == "" {
		return llmgateway.BifrostModelID(llm.Provider, mn)
	}
	return mid
}
