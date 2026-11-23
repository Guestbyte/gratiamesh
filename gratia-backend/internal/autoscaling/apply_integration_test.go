package autoscaling

import (
	"context"
	"os"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

func openTestDB(t *testing.T) *db.Queries {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("postgres ping failed: %v", err)
	}
	t.Cleanup(pool.Close)
	return db.New(pool)
}

func TestReconcileWorkerDryRunWritesEvent(t *testing.T) {
	q := openTestDB(t)
	ctx := context.Background()

	// Ensure schema from migration 00055 is present.
	if _, err := q.CountAutoscalingQueueDepth(ctx); err != nil {
		t.Skipf("autoscaling queries unavailable (run migrations): %v", err)
	}

	name := "test-worker-autoscaler-dryrun"
	scaler := &mockScaler{
		enabled:  true,
		replicas: map[string]int32{name: 3},
	}
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.DryRun = true
	cfg.CooldownSec = 0
	cfg.ScaleDownStabilizationSec = 0
	cfg.Worker.Enabled = true
	cfg.Worker.DeploymentName = name
	cfg.Worker.TargetJobsPerReplica = 1
	cfg.Worker.MinReplicas = 1
	cfg.Worker.MaxReplicas = 5

	queue, err := q.CountAutoscalingQueueDepth(ctx)
	if err != nil {
		t.Fatalf("queue depth: %v", err)
	}
	age, err := q.OldestPendingJobAgeSeconds(ctx)
	if err != nil {
		t.Fatalf("oldest pending: %v", err)
	}
	want := DecideWorker(WorkerSignal{
		CurrentReplicas:     3,
		QueueDepth:          queue,
		OldestPendingAgeSec: age,
	}, cfg.Worker, cfg.ScaleUpStep, cfg.ScaleDownStep)
	if !want.Changed {
		t.Skipf("queue/signal already at desired=%d; nothing to reconcile", want.DesiredReplicas)
	}

	if err := ReconcileWorker(ctx, q, scaler, cfg); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(scaler.scaled) != 0 {
		t.Fatalf("dry_run must not call Scale: %+v", scaler.scaled)
	}

	ev, err := q.LastAutoscalingEventForTarget(ctx, db.LastAutoscalingEventForTargetParams{
		TargetType: string(TargetWorker),
		TargetName: name,
	})
	if err != nil {
		t.Fatalf("last event: %v", err)
	}
	if !ev.DryRun {
		t.Fatalf("expected dry_run event, got %+v", ev)
	}
	if ev.DesiredReplicas != want.DesiredReplicas {
		t.Fatalf("desired=%d want %d (DecideWorker on live queue=%d)", ev.DesiredReplicas, want.DesiredReplicas, queue)
	}
}
