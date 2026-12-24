package vectorrepo

import (
	"context"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

type VectorRepo struct {
	pool *pgxpool.Pool
}

func NewVectorRepo(pool *pgxpool.Pool) *VectorRepo {
	return &VectorRepo{pool: pool}
}

type Chunk struct {
	ID          uuid.UUID
	KnowledgeID uuid.UUID
	Content     string
	Score       float64 // RRF fused score
	VectorScore float64 // cosine similarity from dense retrieval (0 when trigram-only)
	DocumentID  uuid.NullUUID
	FileName    string
	SourceURI   string
}

func (r *VectorRepo) SearchHybridChunks(ctx context.Context, embedding pgvector.Vector, embeddingModel string, knowledgeIDs []uuid.UUID, query string, k int) ([]Chunk, error) {
	return r.SearchHybridChunksWithDocACL(ctx, embedding, embeddingModel, knowledgeIDs, query, k, nil, false)
}

// SearchHybridChunksWithDocACL runs hybrid search with document-level allowed_groups pre-filtering
// applied before each branch's LIMIT (unless bypassDocACL is true).
func (r *VectorRepo) SearchHybridChunksWithDocACL(ctx context.Context, embedding pgvector.Vector, embeddingModel string, knowledgeIDs []uuid.UUID, query string, k int, allowedGroupIDs []uuid.UUID, bypassDocACL bool) ([]Chunk, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	configured := 40
	var fromSettings int32
	if err := tx.QueryRow(ctx, `SELECT hnsw_ef_search FROM gratia.app_settings LIMIT 1`).Scan(&fromSettings); err == nil && fromSettings > 0 {
		configured = int(fromSettings)
	}
	// set_config is local to this transaction, so the HNSW scan and the
	// setting share a connection. A missing GUC must not fail the search.
	_, _ = tx.Exec(ctx, `SELECT set_config('hnsw.ef_search', $1, true)`, strconv.Itoa(EfSearch(configured, k)))
	_, _ = tx.Exec(ctx, `SELECT set_config('hnsw.iterative_scan', 'relaxed_order', true)`)

	// One knowledge: equality so the planner can use the per-collection partial HNSW.
	kcFilter := `($3::uuid[] IS NULL OR kc.knowledge_id = ANY($3))`
	ceFilter := `($3::uuid[] IS NULL OR ce.knowledge_id = ANY($3))`
	args := []any{embedding, embeddingModel, knowledgeIDs, k, query}
	if len(knowledgeIDs) == 1 {
		// Equality lets the planner pick the per-collection partial HNSW.
		// $3 stays in the query so its uuid[] type is known.
		kcFilter = `kc.knowledge_id = $6 AND ($3::uuid[] IS NULL OR kc.knowledge_id = ANY($3))`
		ceFilter = `ce.knowledge_id = $6 AND ($3::uuid[] IS NULL OR ce.knowledge_id = ANY($3))`
		args = append(args, knowledgeIDs[0])
	}
	if !bypassDocACL {
		if allowedGroupIDs == nil {
			allowedGroupIDs = []uuid.UUID{}
		}
		args = append(args, allowedGroupIDs)
		docClause := fmt.Sprintf(" AND (kc.document_id IS NULL OR EXISTS (SELECT 1 FROM gratia.knowledge_documents d WHERE d.id = kc.document_id AND (cardinality(d.allowed_groups) = 0 OR d.allowed_groups && $%d::uuid[])))", len(args))
		kcFilter += docClause
		ceFilter += docClause
	}

	rows, err := tx.Query(ctx, fmt.Sprintf(`
		WITH vector_results AS (
			SELECT kc.id, kc.knowledge_id, kc.content, 1 - (ce.embedding <=> $1) AS score,
				ROW_NUMBER() OVER (ORDER BY ce.embedding <=> $1) AS rank
			FROM gratia.chunk_embeddings ce
			JOIN gratia.knowledge_chunks kc ON kc.id = ce.chunk_id
			WHERE ce.embedding_model = $2
			  AND %s
			ORDER BY ce.embedding <=> $1
			LIMIT $4 * 2
		),
		trigram_results AS (
			SELECT kc.id, kc.knowledge_id, kc.content,
				similarity(kc.content, $5) AS score,
				ROW_NUMBER() OVER (ORDER BY similarity(kc.content, $5) DESC) AS rank
			FROM gratia.knowledge_chunks kc
			WHERE %s
			  AND kc.content %% $5
			ORDER BY similarity(kc.content, $5) DESC
			LIMIT $4 * 2
		),
		fts_results AS (
			SELECT kc.id, kc.knowledge_id, kc.content,
				ts_rank_cd(kc.search_vector, plainto_tsquery('simple', $5)) AS score,
				ROW_NUMBER() OVER (
					ORDER BY ts_rank_cd(kc.search_vector, plainto_tsquery('simple', $5)) DESC
				) AS rank
			FROM gratia.knowledge_chunks kc
			WHERE %s
			  AND kc.search_vector @@ plainto_tsquery('simple', $5)
			ORDER BY score DESC
			LIMIT $4 * 2
		),
		combined AS (
			SELECT id, knowledge_id, content,
				COALESCE(1.0 / (60 + vr.rank), 0) +
				COALESCE(1.0 / (60 + tr.rank), 0) +
				COALESCE(1.0 / (60 + fr.rank), 0) AS rrf_score,
				COALESCE(vr.score, 0) AS vector_score
			FROM vector_results vr
			FULL OUTER JOIN trigram_results tr USING (id, knowledge_id, content)
			FULL OUTER JOIN fts_results fr USING (id, knowledge_id, content)
		)
		SELECT c.id, c.knowledge_id, c.content, c.rrf_score, c.vector_score,
			kc.document_id, COALESCE(kd.file_name, ''), COALESCE(kd.source_uri, '')
		FROM combined c
		JOIN gratia.knowledge_chunks kc ON kc.id = c.id
		LEFT JOIN gratia.knowledge_documents kd ON kd.id = kc.document_id
		ORDER BY c.rrf_score DESC
		LIMIT $4
	`, ceFilter, kcFilter, kcFilter), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chunks []Chunk
	for rows.Next() {
		var c Chunk
		if err := rows.Scan(&c.ID, &c.KnowledgeID, &c.Content, &c.Score, &c.VectorScore, &c.DocumentID, &c.FileName, &c.SourceURI); err != nil {
			return nil, err
		}
		chunks = append(chunks, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return chunks, nil
}

func (r *VectorRepo) BulkUpsertEmbeddings(ctx context.Context, knowledgeID uuid.UUID, chunkIDs []uuid.UUID, embeddingModel string, embeddings []pgvector.Vector) error {
	if len(chunkIDs) == 0 {
		return nil
	}
	if knowledgeID == uuid.Nil {
		return fmt.Errorf("bulk upsert: knowledge id is required")
	}
	if len(chunkIDs) != len(embeddings) {
		return fmt.Errorf("bulk upsert: %d chunk ids vs %d embeddings", len(chunkIDs), len(embeddings))
	}
	batch := &pgx.Batch{}
	const q = `
		INSERT INTO gratia.chunk_embeddings (chunk_id, knowledge_id, embedding_model, embedding_dim, embedding)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (chunk_id, embedding_model) DO UPDATE SET
			knowledge_id = EXCLUDED.knowledge_id,
			embedding_dim = EXCLUDED.embedding_dim,
			embedding = EXCLUDED.embedding,
			created_at = now()`
	for i := range chunkIDs {
		batch.Queue(q, chunkIDs[i], knowledgeID, embeddingModel, len(embeddings[i].Slice()), embeddings[i])
	}
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range chunkIDs {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}
