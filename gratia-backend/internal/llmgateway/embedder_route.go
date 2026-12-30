package llmgateway

import (
	"context"
	"fmt"

	"gratia/internal/db"
)

// NewEmbedderForLLM builds an embedder using the provider upstream route.
func NewEmbedderForLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM, modelID string) (*BifrostEmbedder, error) {
	if IsPoolLLM(llm) {
		return nil, fmt.Errorf("%w: embeddings", ErrPoolUnsupportedUse)
	}
	route, err := ResolveLLMUpstreamRoute(ctx, q, llm)
	if err != nil {
		return nil, err
	}
	client, ok := unwrapBifrostClient(route.Gateway)
	if !ok || client == nil {
		return nil, fmt.Errorf("embedder client unavailable")
	}
	id := NormalizeBifrostEmbeddingModel(modelID)
	if route.Direct {
		id = NormalizeBifrostEmbeddingModel(route.ModelID)
	}
	emb := NewBifrostEmbedder(client, id)
	if emb == nil {
		return nil, fmt.Errorf("embedder not configured")
	}
	emb.compliance = route.Compliance
	return emb, nil
}
