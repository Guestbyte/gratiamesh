package jobs

import (
	"context"
	"fmt"
	"log"

	"gratia/internal/autoscaling"
	"gratia/internal/db"
	"gratia/internal/sandbox/operator"
)

// AutoscaleWorker reconciles worker Deployment replicas from queue signals.
type AutoscaleWorker struct {
	Queries *db.Queries
	Scaler  autoscaling.Scaler
}

func (w *AutoscaleWorker) Work(ctx context.Context, job *Job) error {
	log.Printf("[Autoscale] job_id=%d attempt=%d/%d", job.ID, job.Attempts, job.MaxAttempts)
	cfg, err := autoscaling.LoadConfig(ctx, w.Queries)
	if err != nil {
		return fmt.Errorf("load autoscaling config: %w", err)
	}
	if !cfg.Enabled {
		log.Printf("[Autoscale] disabled in settings; skip")
		return nil
	}
	scaler := w.Scaler
	if scaler == nil {
		scaler = operator.Default()
	}
	if err := autoscaling.ReconcileWorker(ctx, w.Queries, scaler, cfg); err != nil {
		return fmt.Errorf("reconcile worker: %w", err)
	}
	if err := autoscaling.ReconcileSandboxes(ctx, w.Queries, scaler, cfg); err != nil {
		return fmt.Errorf("reconcile sandboxes: %w", err)
	}
	if err := autoscaling.ReconcileAPI(ctx, w.Queries, scaler, cfg); err != nil {
		return fmt.Errorf("reconcile api: %w", err)
	}
	return nil
}
