package jobs

import (
	"context"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/repository/vectorrepo"
)

// RebuildHNSWWorker creates partial HNSW indexes for every embedding model
// and dimension currently stored. The build uses one session and a raised
// maintenance_work_mem that is reset before the connection returns to the pool.
type RebuildHNSWWorker struct {
	Queries *db.Queries
}

func (w *RebuildHNSWWorker) Work(ctx context.Context, _ *Job) error {
	if db.Pool == nil {
		return fmt.Errorf("hnsw rebuild: database pool is not ready")
	}
	row, err := w.Queries.GetAppSettings(ctx)
	if err != nil {
		return fmt.Errorf("hnsw rebuild: settings: %w", err)
	}
	targets, err := vectorrepo.ListEmbeddingTargets(ctx, db.Pool)
	if err != nil {
		return fmt.Errorf("hnsw rebuild: targets: %w", err)
	}
	if len(targets) == 0 {
		return nil
	}
	m := int(row.HnswM)
	ef := int(row.HnswEfConstruction)
	if err := vectorrepo.EnsureHNSWIndexes(ctx, db.Pool, targets, m, ef, true); err != nil {
		return err
	}
	return nil
}
