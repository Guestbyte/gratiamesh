package vectorrepo

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EmbeddingTarget is one HNSW index to build.
// KnowledgeID nil means the shared index for that model and dimension.
type EmbeddingTarget struct {
	Model       string
	Dim         int
	KnowledgeID *uuid.UUID
	Rows        int
}

// EnsureHNSWIndexes creates missing partial HNSW indexes. Each statement runs
// on one session, outside a transaction, with maintenance_work_mem raised
// only for that session. Existing indexes are left in place: changing m or
// ef_construction requires dropping the index first (the rebuild worker does).
func EnsureHNSWIndexes(ctx context.Context, pool *pgxpool.Pool, targets []EmbeddingTarget, m, efConstruction int, rebuild bool) error {
	if pool == nil {
		return fmt.Errorf("hnsw: pool is nil")
	}
	for _, target := range targets {
		if err := ensureOne(ctx, pool, target, m, efConstruction, rebuild); err != nil {
			return err
		}
	}
	return nil
}

func ensureOne(ctx context.Context, pool *pgxpool.Pool, target EmbeddingTarget, m, efConstruction int, rebuild bool) error {
	var name string
	var err error
	if target.KnowledgeID != nil {
		name, err = KnowledgeIndexName(*target.KnowledgeID, target.Model, target.Dim)
	} else {
		name, err = IndexName(target.Model, target.Dim)
	}
	if err != nil {
		return err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("hnsw: acquire: %w", err)
	}
	defer conn.Release()

	if rebuild {
		if _, err := conn.Exec(ctx, `DROP INDEX CONCURRENTLY IF EXISTS gratia.`+name); err != nil {
			return fmt.Errorf("hnsw: drop %s: %w", name, err)
		}
	} else {
		var exists bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM pg_indexes WHERE schemaname = 'gratia' AND indexname = $1
		)`, name).Scan(&exists); err != nil {
			return fmt.Errorf("hnsw: lookup %s: %w", name, err)
		}
		if exists {
			return nil
		}
	}

	var stmt string
	if target.KnowledgeID != nil {
		stmt, err = CreateKnowledgeIndexSQL(*target.KnowledgeID, target.Model, target.Dim, m, efConstruction)
	} else {
		stmt, err = CreateIndexSQL(target.Model, target.Dim, m, efConstruction)
	}
	if err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, `SET maintenance_work_mem = '256MB'`); err != nil {
		return fmt.Errorf("hnsw: maintenance_work_mem: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `RESET maintenance_work_mem`)
	}()
	if _, err := conn.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("hnsw: create %s: %w", name, err)
	}
	return nil
}

// ListEmbeddingTargets reads distinct model/dimension pairs that have a vector.
func ListEmbeddingTargets(ctx context.Context, pool *pgxpool.Pool) ([]EmbeddingTarget, error) {
	if pool == nil {
		return nil, fmt.Errorf("hnsw: pool is nil")
	}
	minChunks, err := resolveMinChunks(ctx, pool)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT embedding_model, embedding_dim, NULL::uuid, count(*)::int
		FROM gratia.chunk_embeddings
		WHERE embedding IS NOT NULL AND embedding_dim > 0 AND embedding_model <> ''
		GROUP BY embedding_model, embedding_dim
		UNION ALL
		SELECT embedding_model, embedding_dim, knowledge_id, count(*)::int
		FROM gratia.chunk_embeddings
		WHERE embedding IS NOT NULL AND embedding_dim > 0 AND embedding_model <> ''
		  AND knowledge_id IS NOT NULL
		GROUP BY embedding_model, embedding_dim, knowledge_id
		HAVING count(*) >= $1
		ORDER BY 1, 2`, minChunks)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EmbeddingTarget
	for rows.Next() {
		var t EmbeddingTarget
		var kid *uuid.UUID
		if err := rows.Scan(&t.Model, &t.Dim, &kid, &t.Rows); err != nil {
			return nil, err
		}
		t.KnowledgeID = kid
		out = append(out, t)
	}
	return out, rows.Err()
}

// EnsureForKnowledge creates the shared and per-collection indexes touched by
// one knowledge. It does not drop existing indexes.
func EnsureForKnowledge(ctx context.Context, pool *pgxpool.Pool, knowledgeID uuid.UUID, m, efConstruction int) error {
	targets, err := ListEmbeddingTargets(ctx, pool)
	if err != nil {
		return err
	}
	var mine []EmbeddingTarget
	for _, t := range targets {
		if t.KnowledgeID != nil && *t.KnowledgeID == knowledgeID {
			mine = append(mine, t)
		}
	}
	if len(mine) == 0 {
		return nil
	}
	return EnsureHNSWIndexes(ctx, pool, mine, m, efConstruction, false)
}

func resolveMinChunks(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	if PartialMinChunks != DefaultPartialMinChunks {
		if PartialMinChunks < 1 {
			return 1, nil
		}
		return PartialMinChunks, nil
	}
	var n int32
	err := pool.QueryRow(ctx, `SELECT hnsw_partial_min_chunks FROM gratia.app_settings LIMIT 1`).Scan(&n)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42703" {
			return DefaultPartialMinChunks, nil
		}
		return 0, fmt.Errorf("hnsw: partial min chunks: %w", err)
	}
	if n < 1 {
		return DefaultPartialMinChunks, nil
	}
	return int(n), nil
}
