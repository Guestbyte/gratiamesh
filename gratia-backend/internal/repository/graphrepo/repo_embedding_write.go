package graphrepo

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// UpsertNodeEmbedding stores or replaces the embedding vector for a graph node.
func (r *Repo) UpsertNodeEmbedding(
	ctx context.Context,
	knowledgeID, nodeID uuid.UUID,
	embedding []float64,
	model string,
	dim int,
) error {
	if r == nil || r.pool == nil {
		return fmt.Errorf("graph repo not configured")
	}
	if len(embedding) == 0 || dim <= 0 {
		return fmt.Errorf("empty embedding")
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO gratia.knowledge_graph_node_embeddings
			(knowledge_id, node_id, embedding, model, dim)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (knowledge_id, node_id) DO UPDATE SET
			embedding = EXCLUDED.embedding,
			model = EXCLUDED.model,
			dim = EXCLUDED.dim,
			embedded_at = now()
	`, knowledgeID, nodeID, embedding, model, dim)
	if err != nil {
		return fmt.Errorf("upsert node embedding: %w", err)
	}
	return nil
}
