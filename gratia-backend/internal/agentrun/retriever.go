package agentrun

import (
	"context"
	"errors"
	"os"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/graphsvc"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/retrieval"
)

// ErrEmbedderUnavailable signals that the agent has knowledge bases linked
// but the configured embedding model is not reachable via Bifrost. The
// handler maps this to 503, distinct from a 400 produced when the agent's
// knowledge spec itself is malformed.
var ErrEmbedderUnavailable = errors.New("embedding service unavailable")

// BuildRetriever constructs the hybrid vector + lexical retriever used by
// the default RAG tool. Returns (nil, nil) when the agent has no vector
// knowledge attached — including graph-only agents.
func BuildRetriever(ctx context.Context, queries *db.Queries, agent db.GratiaAgent) (*retrieval.EinoHybridRetriever, error) {
	if len(agent.KnowledgeIds) == 0 {
		return nil, nil
	}
	if db.Pool == nil {
		return nil, errors.New("db pool not initialised")
	}

	vectorIDs, _, err := graphsvc.PartitionKnowledgeIDs(ctx, queries, agent.KnowledgeIds)
	if err != nil {
		return nil, err
	}
	if len(vectorIDs) == 0 {
		return nil, nil
	}

	spec, err := embedding.ResolveForAgentKnowledge(ctx, queries, vectorIDs)
	if err != nil {
		return nil, err
	}
	emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
	if emb == nil {
		return nil, ErrEmbedderUnavailable
	}

	vecRepo := vectorrepo.NewVectorRepo(db.Pool)
	opts := retrieval.HybridRetrieverOptions{
		Vectors:        vecRepo,
		Embedder:       emb,
		EmbeddingModel: spec.StorageKey,
		KnowledgeIDs:   vectorIDs,
		TopK:           10,
	}
	// V1 global rerank: only widen the candidate pool when Cohere is configured.
	if strings.TrimSpace(os.Getenv("COHERE_API_KEY")) != "" {
		opts.Reranker = llmgateway.NewCohereRerankerFromEnv()
	}
	return retrieval.NewEinoHybridRetrieverWithOptions(opts)
}
