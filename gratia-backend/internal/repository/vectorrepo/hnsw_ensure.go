package vectorrepo

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EmbeddingTarget is one (model, dimension) pair that can own a partial HNSW index.
type EmbeddingTarget struct {
	Model string
	Dim   int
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
	name, err := IndexName(target.Model, target.Dim)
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

	stmt, err := CreateIndexSQL(target.Model, target.Dim, m, efConstruction)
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
	rows, err := pool.Query(ctx, `
		SELECT embedding_model, embedding_dim
		FROM gratia.chunk_embeddings
		WHERE embedding IS NOT NULL AND embedding_dim > 0 AND embedding_model <> ''
		GROUP BY embedding_model, embedding_dim
		ORDER BY embedding_model, embedding_dim`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EmbeddingTarget
	for rows.Next() {
		var t EmbeddingTarget
		if err := rows.Scan(&t.Model, &t.Dim); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
