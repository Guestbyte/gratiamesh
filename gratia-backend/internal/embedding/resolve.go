package embedding

import (
	"context"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/llmutil"

	"strings"

	"github.com/google/uuid"
)

// ModelSpec is the Bifrost model id and storage key used in chunk_embeddings.
type ModelSpec struct {
	BifrostModel string // provider/model for API
	StorageKey   string // key in chunk_embeddings.embedding_model (may include /dim suffix)
}

// UpstreamModelFromLLM builds the model id sent on chat/embedding requests.
func UpstreamModelFromLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (string, error) {
	return llmgateway.UpstreamChatModelID(ctx, q, llm)
}

// BifrostModelFromLLM builds the provider/model id Bifrost expects (legacy name).
func BifrostModelFromLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (string, error) {
	if !llm.Enabled {
		return "", fmt.Errorf("embedding LLM %q is disabled", llm.Name)
	}
	if !llmutil.IsEmbedding(llm.Extra) {
		return "", fmt.Errorf("LLM %q is not an embedding model (set type=embeddings)", llm.Name)
	}
	id, err := UpstreamModelFromLLM(ctx, q, llm)
	if err != nil {
		return "", err
	}
	return llmgateway.NormalizeBifrostEmbeddingModel(id), nil
}

// ResolveForKnowledge returns embedding models for a knowledge collection.
func ResolveForKnowledge(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (ModelSpec, error) {
	if k.EmbeddingLLMID.Valid {
		llm, err := q.GetLLMByID(ctx, k.EmbeddingLLMID.UUID)
		if err != nil {
			return ModelSpec{}, fmt.Errorf("embedding llm: %w", err)
		}
		bifrost, err := BifrostModelFromLLM(ctx, q, llm)
		if err != nil {
			return ModelSpec{}, err
		}
		return ModelSpec{
			BifrostModel: bifrost,
			StorageKey:   storageKeyForLLM(ctx, q, llm),
		}, nil
	}
	// Legacy rows: app_settings default (must be explicitly configured)
	storageKey := DefaultEmbeddingModel(ctx, q)
	if storageKey == "" {
		return ModelSpec{}, fmt.Errorf("no embedding model configured")
	}
	return ModelSpec{
		BifrostModel: llmgateway.NormalizeBifrostEmbeddingModel(storageKey),
		StorageKey:   storageKey,
	}, nil
}

// ResolveForKnowledgeID loads knowledge and resolves its embedding model.
func ResolveForKnowledgeID(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (ModelSpec, error) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return ModelSpec{}, err
	}
	return ResolveForKnowledge(ctx, q, k)
}

// ResolveForAgentKnowledge picks one embedding model for RAG across linked collections.
// All linked knowledges must use the same embedding_llm_id (or unset with same default).
func ResolveForAgentKnowledge(ctx context.Context, q *db.Queries, knowledgeIDs []uuid.UUID) (ModelSpec, error) {
	if len(knowledgeIDs) == 0 {
		return ModelSpec{}, fmt.Errorf("no knowledge collections")
	}
	first, err := ResolveForKnowledgeID(ctx, q, knowledgeIDs[0])
	if err != nil {
		return ModelSpec{}, err
	}
	for _, kid := range knowledgeIDs[1:] {
		spec, err := ResolveForKnowledgeID(ctx, q, kid)
		if err != nil {
			return ModelSpec{}, err
		}
		if spec.StorageKey != first.StorageKey {
			return ModelSpec{}, fmt.Errorf("all linked knowledge collections must use the same embedding model")
		}
	}
	return first, nil
}

// ValidateEmbeddingLLMID ensures the LLM exists and is an enabled embedding model.
func ValidateEmbeddingLLMID(ctx context.Context, q *db.Queries, llmID uuid.UUID) error {
	llm, err := q.GetLLMByID(ctx, llmID)
	if err != nil {
		return fmt.Errorf("embedding llm not found")
	}
	_, err = BifrostModelFromLLM(ctx, q, llm)
	return err
}

// ResolveForToolRAG picks an embedding model for tool-retrieval (Tool RAG).
// Prefers an enabled LLM registered with type=embeddings (same model used by
// knowledge collections); falls back to the app-settings default. Tool RAG
// must not fail hard when no embedder is reachable — the caller degrades to
// the keyword ranking.
func ResolveForToolRAG(ctx context.Context, q *db.Queries) (ModelSpec, bool) {
	rows, err := q.ListLLMs(ctx)
	if err == nil {
		for _, llm := range rows {
			if !llm.Enabled {
				continue
			}
			bifrost, berr := BifrostModelFromLLM(ctx, q, llm)
			if berr != nil {
				continue
			}
			return ModelSpec{
				BifrostModel: bifrost,
				StorageKey:   storageKeyForLLM(ctx, q, llm),
			}, true
		}
	}
	// Legacy fallback: app-settings default (may not match a configured
	// Bifrost provider; caller treats failure as "semantic ranking off").
	storageKey := DefaultEmbeddingModel(ctx, q)
	return ModelSpec{
		BifrostModel: llmgateway.NormalizeBifrostEmbeddingModel(storageKey),
		StorageKey:   storageKey,
	}, false
}

// StorageKey is the value stored in chunk_embeddings.embedding_model.
func StorageKey(ctx context.Context, q *db.Queries, llm db.GratiaLLM) string {
	return storageKeyForLLM(ctx, q, llm)
}

func storageKeyForLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM) string {
	bifrost, err := BifrostModelFromLLM(ctx, q, llm)
	if err != nil {
		return ""
	}
	mn := strings.TrimSpace(llm.ModelName)
	if strings.Contains(mn, "/") {
		return llmgateway.BifrostModelID(llm.Provider, mn)
	}
	return bifrost
}

// DefaultLLMID returns the enabled embedding LLM matching the platform default
// setting. If that legacy setting no longer matches a registered model, it uses
// the first enabled embedding LLM, as ResolveForToolRAG does.
func DefaultLLMID(ctx context.Context, q *db.Queries) (uuid.NullUUID, error) {
	rows, err := q.ListLLMs(ctx)
	if err != nil {
		return uuid.NullUUID{}, fmt.Errorf("list embedding models: %w", err)
	}
	normalized := llmgateway.NormalizeBifrostEmbeddingModel(DefaultEmbeddingModel(ctx, q))
	var fallback uuid.NullUUID
	for _, llm := range rows {
		if !llm.Enabled || !llmutil.IsEmbedding(llm.Extra) {
			continue
		}
		model, err := BifrostModelFromLLM(ctx, q, llm)
		if err != nil {
			continue
		}
		id := uuid.NullUUID{UUID: llm.ID, Valid: true}
		if model == normalized || llmgateway.BifrostModelID(llm.Provider, llm.ModelName) == normalized {
			return id, nil
		}
		if !fallback.Valid {
			fallback = id
		}
	}
	return fallback, nil
}
