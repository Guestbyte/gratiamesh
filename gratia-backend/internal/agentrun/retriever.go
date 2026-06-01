package agentrun

import (
	"context"
	"errors"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/retrieval"
)

// ErrEmbedderUnavailable signals that the agent has knowledge bases linked
// but the configured embedding model is not reachable via Bifrost. The
// handler maps this to 503, distinct from a 400 produced when the agent's
// knowledge spec itself is malformed.
var ErrEmbedderUnavailable = errors.New("embedding service unavailable")

// BuildRetriever constructs the hybrid vector + lexical retriever used by
// the default RAG tool. Returns (nil, nil) when the agent has no
// knowledge attached — that's a normal "this agent doesn't do RAG" case.
//
// Any non-nil error is a user-actionable misconfiguration (wrong embedding
// model id) or a transient gateway failure (Bifrost unreachable).
func BuildRetriever(ctx context.Context, queries *db.Queries, agent db.GratiaAgent) (*retrieval.EinoHybridRetriever, error) {
	if len(agent.KnowledgeIds) == 0 {
		return nil, nil
	}
	if db.Pool == nil {
		return nil, errors.New("db pool not initialised")
	}

	spec, err := embedding.ResolveForAgentKnowledge(ctx, queries, agent.KnowledgeIds)
	if err != nil {
		return nil, err
	}
	emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
	if emb == nil {
		return nil, ErrEmbedderUnavailable
	}

	vecRepo := vectorrepo.NewVectorRepo(db.Pool)
	return retrieval.NewEinoHybridRetriever(vecRepo, emb, spec.StorageKey, agent.KnowledgeIds)
}
