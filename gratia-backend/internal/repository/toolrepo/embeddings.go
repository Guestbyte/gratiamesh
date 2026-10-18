package toolrepo

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

// ToolRepo stores tool embedding vectors for semantic Tool RAG.
type ToolRepo struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *ToolRepo {
	return &ToolRepo{pool: pool}
}

// ToolEmbedInput is the text source for a tool embedding row.
type ToolEmbedInput struct {
	ID          uuid.UUID
	Name        string
	Description string
}

// UpsertToolEmbedding stores or replaces one tool vector.
func (r *ToolRepo) UpsertToolEmbedding(ctx context.Context, toolID uuid.UUID, embeddingModel string, vec pgvector.Vector) error {
	const q = `
		INSERT INTO gratia.tool_embeddings (tool_id, embedding_model, embedding_dim, embedding)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (tool_id, embedding_model) DO UPDATE SET
			embedding_dim = EXCLUDED.embedding_dim,
			embedding = EXCLUDED.embedding,
			updated_at = now()`
	_, err := r.pool.Exec(ctx, q, toolID, embeddingModel, len(vec.Slice()), vec)
	return err
}

// MissingToolIDs returns tool IDs without an embedding for the given model.
func (r *ToolRepo) MissingToolIDs(ctx context.Context, embeddingModel string, toolIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(toolIDs) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT t.id
		FROM unnest($1::uuid[]) AS t(id)
		WHERE NOT EXISTS (
			SELECT 1 FROM gratia.tool_embeddings te
			WHERE te.tool_id = t.id AND te.embedding_model = $2
		)`, toolIDs, embeddingModel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var missing []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		missing = append(missing, id)
	}
	return missing, rows.Err()
}

// RankToolsByQuery returns tool indices ordered by cosine similarity (best first).
func (r *ToolRepo) RankToolsByQuery(ctx context.Context, embeddingModel string, queryVec pgvector.Vector, toolIDs []uuid.UUID, limit int) ([]uuid.UUID, error) {
	if len(toolIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = len(toolIDs)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT te.tool_id
		FROM gratia.tool_embeddings te
		WHERE te.embedding_model = $1
		  AND te.tool_id = ANY($2)
		ORDER BY te.embedding <=> $3
		LIMIT $4`, embeddingModel, toolIDs, queryVec, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]uuid.UUID, 0, limit)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// BulkUpsertToolEmbeddings upserts many tool vectors in one batch.
func (r *ToolRepo) BulkUpsertToolEmbeddings(ctx context.Context, embeddingModel string, items []ToolEmbedInput, vectors []pgvector.Vector) error {
	if len(items) == 0 {
		return nil
	}
	if len(items) != len(vectors) {
		return fmt.Errorf("bulk upsert: %d tools vs %d vectors", len(items), len(vectors))
	}
	batch := &pgx.Batch{}
	const q = `
		INSERT INTO gratia.tool_embeddings (tool_id, embedding_model, embedding_dim, embedding)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (tool_id, embedding_model) DO UPDATE SET
			embedding_dim = EXCLUDED.embedding_dim,
			embedding = EXCLUDED.embedding,
			updated_at = now()`
	for i, item := range items {
		batch.Queue(q, item.ID, embeddingModel, len(vectors[i].Slice()), vectors[i])
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range items {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// ToolEmbedText builds the canonical embedding input for a tool.
func ToolEmbedText(name, description string) string {
	return strings.TrimSpace(name + "\n" + description)
}
