package jobs

import (
	"context"

	"gratia/internal/db"
	"gratia/internal/textgraphsvc"
)

// ResolveEntityExtractionModelForProbe exposes model resolution for DI probe handlers.
func ResolveEntityExtractionModelForProbe(ctx context.Context, q *db.Queries, collectionLLMID string) string {
	return resolveEntityExtractionModel(ctx, q, collectionLLMID)
}

// DefaultExtractLLMClientForProbe exposes the Bifrost chat client for DI probes.
func DefaultExtractLLMClientForProbe() textgraphsvc.LLMClient {
	return defaultExtractLLMClient()
}
