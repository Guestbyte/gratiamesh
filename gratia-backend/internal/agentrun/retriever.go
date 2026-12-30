package agentrun

import (
	"context"
	"errors"
	"os"
	"strings"

	"gratia/internal/azuresearch"
	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/graphsvc"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/resourceacl"
	"gratia/internal/retrieval"

	"github.com/cloudwego/eino/components/retriever"
	"github.com/google/uuid"
)

// ErrEmbedderUnavailable signals that the agent has knowledge bases linked
// but the configured embedding model is not reachable via Bifrost. The
// handler maps this to 503, distinct from a 400 produced when the agent's
// knowledge spec itself is malformed.
var ErrEmbedderUnavailable = errors.New("embedding service unavailable")

// BuildRetriever constructs the hybrid vector + lexical retriever used by
// the default RAG tool, optionally merged with remote Azure AI Search sources.
// Returns (nil, nil) when the agent has no vector or remote knowledge attached
// — including graph-only agents.
//
// extraKnowledgeIDs optionally extends the agent's knowledge scope with
// user-owned collections (Mis Documentos). The caller must derive them from
// the authenticated user (never from the client).
func BuildRetriever(ctx context.Context, queries *db.Queries, agent db.GratiaAgent, extraKnowledgeIDs ...[]uuid.UUID) (retriever.Retriever, error) {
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

	vectorIDs, _, remoteIDs, err := graphsvc.PartitionKnowledgeIDs(ctx, queries, knowledgeIDs)
	if err != nil {
		return nil, err
	}
	if len(vectorIDs) == 0 && len(remoteIDs) == 0 {
		return nil, nil
	}

	var parts []retriever.Retriever

	if len(vectorIDs) > 0 {
		if db.Pool == nil {
			return nil, errors.New("db pool not initialised")
		}
		vectorIDs = filterCompatibleExtraVectorIDs(ctx, queries, agent.KnowledgeIds, vectorIDs)
		spec, err := embedding.ResolveForAgentKnowledge(ctx, queries, vectorIDs)
		if err != nil {
			return nil, err
		}
		emb, err := embedding.NewEmbedderForKnowledge(ctx, queries, vectorIDs[0], spec)
		if err != nil || emb == nil {
			return nil, ErrEmbedderUnavailable
		}
		var ownerID uuid.UUID
		if len(vectorIDs) == 1 && queries != nil {
			if k, kerr := queries.GetKnowledgeByID(ctx, vectorIDs[0]); kerr == nil && k.OwnerUserID.Valid {
				ownerID = k.OwnerUserID.UUID
			}
		}
		docGroups, bypassDocACL, err := resourceacl.DocACLScope(ctx, queries, ownerID)
		if err != nil {
			return nil, err
		}
		vecRepo := vectorrepo.NewVectorRepo(db.Pool)
		opts := retrieval.HybridRetrieverOptions{
			Vectors:         vecRepo,
			Embedder:        emb,
			EmbeddingModel:  spec.StorageKey,
			KnowledgeIDs:    vectorIDs,
			AllowedGroupIDs: docGroups,
			BypassDocACL:    bypassDocACL,
			TopK:            10,
		}
		if strings.TrimSpace(os.Getenv("COHERE_API_KEY")) != "" {
			opts.Reranker = llmgateway.NewCohereRerankerFromEnv()
		}
		hybrid, err := retrieval.NewEinoHybridRetrieverWithOptions(opts)
		if err != nil {
			return nil, err
		}
		parts = append(parts, hybrid)
	}

	if len(remoteIDs) > 0 {
		remoteParts, err := azuresearch.BuildAzureSearchRetrievers(ctx, queries, remoteIDs)
		if err != nil {
			return nil, err
		}
		parts = append(parts, remoteParts...)
	}

	switch len(parts) {
	case 0:
		return nil, nil
	case 1:
		return parts[0], nil
	default:
		return retrieval.NewMultiRetriever(parts, 10)
	}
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

// filterCompatibleExtraVectorIDs drops user-owned extra collections (e.g. Mis Documentos)
// whose embedding model differs from the agent's own vector collections so they never
// break synchronous chat on agents that already use a specific embedding model.
func filterCompatibleExtraVectorIDs(ctx context.Context, q *db.Queries, agentKnowledgeIDs, vectorIDs []uuid.UUID) []uuid.UUID {
	if len(vectorIDs) <= 1 || len(agentKnowledgeIDs) == 0 {
		return vectorIDs
	}
	owned := make(map[uuid.UUID]struct{}, len(agentKnowledgeIDs))
	for _, id := range agentKnowledgeIDs {
		owned[id] = struct{}{}
	}
	var baseKey string
	for _, id := range vectorIDs {
		if _, ok := owned[id]; !ok {
			continue
		}
		if spec, err := embedding.ResolveForKnowledgeID(ctx, q, id); err == nil {
			baseKey = spec.StorageKey
			break
		}
	}
	if baseKey == "" {
		return vectorIDs
	}
	out := make([]uuid.UUID, 0, len(vectorIDs))
	for _, id := range vectorIDs {
		if _, ok := owned[id]; ok {
			out = append(out, id)
			continue
		}
		if spec, err := embedding.ResolveForKnowledgeID(ctx, q, id); err == nil && spec.StorageKey == baseKey {
			out = append(out, id)
		}
	}
	return out
}
