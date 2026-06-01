package jobs

import (
	"context"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
)

// ReconcileBifrostWorker mirrors GratiaMesh's providers + LLMs into Bifrost.
// Scheduled periodically by ScheduleReconcileEvery; also runs on demand
// when the admin UI triggers a manual reconcile. The type assertion to
// *BifrostClient is intentional: ReconcileAll is not part of the Gateway
// interface to keep that interface narrow and testable.
type ReconcileBifrostWorker struct {
	Queries *db.Queries
	Gateway llmgateway.Gateway
}

func (w *ReconcileBifrostWorker) Work(ctx context.Context, job *Job) error {
	log.Printf("[ReconcileBifrost] attempt=%d/%d", job.Attempts, job.MaxAttempts)

	client, ok := w.Gateway.(*llmgateway.BifrostClient)
	if !ok {
		log.Printf("[ReconcileBifrost] gateway is not bifrost client, skipping")
		return nil
	}

	if _, err := client.ReconcileAll(ctx, w.Queries); err != nil {
		return fmt.Errorf("reconcile providers: %w", err)
	}
	if err := client.SyncAllLLMs(ctx, w.Queries); err != nil {
		return fmt.Errorf("reconcile llms: %w", err)
	}

	log.Printf("[ReconcileBifrost] completed")
	return nil
}
