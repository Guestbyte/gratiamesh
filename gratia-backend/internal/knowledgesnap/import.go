package knowledgesnap

import (
	"context"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/slugutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	StatusReady    = "ready"
	StatusNeedsLLM = "needs_embedding_llm"
)

// ImportResult is a new collection built from a snapshot bundle.
// StatusNeedsLLM means vectors were copied and no embedding LLM with that
// storage key exists yet, so the partial HNSW index was not built.
type ImportResult struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	Status      string    `json:"status"`
	RowCount    int       `json:"row_count"`
}

// Import creates a knowledge with new ids and the snapshot's vectors.
// It does not call an embedding provider.
func Import(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, name string, man Manifest, rows []EmbeddingRow) (ImportResult, error) {
	if err := checkRows(man, rows); err != nil {
		return ImportResult{}, err
	}
	if name == "" {
		name = "Imported knowledge"
	}
	llmID, bound, err := findLLM(ctx, q, man.EmbeddingModel)
	if err != nil {
		return ImportResult{}, err
	}
	status := StatusReady
	dbStatus := "ready"
	if !bound {
		status = StatusNeedsLLM
		dbStatus = "pending"
	}
	slug := slugutil.FromName(name, "import") + "-" + uuid.New().String()[:8]
	meta := []byte(`{"snapshot_import":"` + status + `"}`)
	var kid uuid.UUID
	err = pool.QueryRow(ctx, `
		INSERT INTO gratia.knowledge (name, slug, description, source_type, status, embedding_llm_id, metadata)
		VALUES ($1, $2, $3, 'files', $4, $5, $6::jsonb)
		RETURNING id`,
		name, slug, "Imported from embedding snapshot", dbStatus, llmID, meta).Scan(&kid)
	if err != nil {
		return ImportResult{}, fmt.Errorf("create knowledge: %w", err)
	}
	if err := writeRows(ctx, pool, kid, man.EmbeddingModel, rows, false, bound); err != nil {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, kid)
		return ImportResult{}, err
	}
	return ImportResult{KnowledgeID: kid, Status: status, RowCount: len(rows)}, nil
}

func findLLM(ctx context.Context, q *db.Queries, storageKey string) (any, bool, error) {
	rows, err := q.ListLLMs(ctx)
	if err != nil {
		return nil, false, err
	}
	for _, llm := range rows {
		if llm.Enabled && embedding.StorageKey(ctx, q, llm) == storageKey {
			return llm.ID, true, nil
		}
	}
	return nil, false, nil
}
