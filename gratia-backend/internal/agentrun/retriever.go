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
	"gratia/internal/resourceacl"
	"gratia/internal/retrieval"

	"github.com/google/uuid"
)

// ErrEmbedderUnavailable signals that the agent has knowledge bases linked
// but the configured embedding model is not reachable via Bifrost. The
// handler maps this to 503, distinct from a 400 produced when the agent's
// knowledge spec itself is malformed.
var ErrEmbedderUnavailable = errors.New("embedding service unavailable")

// BuildRetriever constructs the hybrid vector + lexical retriever used by
// the default RAG tool. Returns (nil, nil) when the agent has no vector
// knowledge attached — including graph-only agents.
//
// extraKnowledgeIDs optionally extends the agent's knowledge scope with
// user-owned collections (Mis Documentos). The caller must derive them from
// the authenticated user (never from the client).
func BuildRetriever(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, extraKnowledgeIDs ...[]uuid.UUID) (*retrieval.EinoHybridRetriever, error) {
	knowledgeIDs := agent.KnowledgeIds
	for _, extra := range extraKnowledgeIDs {
		knowledgeIDs = unionUUIDs(knowledgeIDs, extra)
	}
	if queries != nil {
		filtered, err := resourceacl.FilterKnowledgeIDs(ctx, queries, knowledgeIDs)
		if err != nil {
			return nil, err
		}
		knowledgeIDs = filtered
	}
	if len(knowledgeIDs) == 0 {
		return nil, nil
	}
	if db.Pool == nil {
		return nil, errors.New("db pool not initialised")
	}

	vectorIDs, _, err := graphsvc.PartitionKnowledgeIDs(ctx, queries, knowledgeIDs)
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
	// Same route as reindex (direct OpenRouter when configured) — not Bifrost-only.
	emb, err := embedding.NewEmbedderForKnowledge(ctx, queries, vectorIDs[0], spec)
	if err != nil || emb == nil {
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

// unionUUIDs returns the union of a and b preserving order and dropping
// duplicates. b is appended only when its ids are not already present.
func unionUUIDs(a, b []uuid.UUID) []uuid.UUID {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	seen := make(map[uuid.UUID]struct{}, len(a)+len(b))
	out := make([]uuid.UUID, 0, len(a)+len(b))
	for _, id := range a {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, id := range b {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
