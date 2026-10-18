package autoscaling

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"gratia/internal/db"
)

func TestReconcileAPIDryRunFromLiveSignal(t *testing.T) {
	q := openTestDB(t)
	ctx := context.Background()

	raw, _ := json.Marshal(APILoadSnapshot{
		WindowSec: 60, Requests: 80, RPS: 4, P95LatencyMs: 1500,
		SampledAt: time.Now().UTC().Format(time.RFC3339),
	})
	if _, err := q.UpsertAutoscalingLiveSignal(ctx, db.UpsertAutoscalingLiveSignalParams{
		TargetType: string(TargetAPI),
		Observed:   raw,
	}); err != nil {
		t.Skipf("live signals unavailable (run migrations): %v", err)
	}

	name := "gratiamesh-dev-api"
	scaler := &mockScaler{enabled: true, replicas: map[string]int32{name: 1}}
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.DryRun = true
	cfg.CooldownSec = 0
	cfg.ScaleDownStabilizationSec = 0
	cfg.API.Enabled = true
	cfg.API.DeploymentName = name
	cfg.API.TargetP95LatencyMs = 200
	cfg.API.MinRPSForLatencyScale = 0.5
	cfg.API.SignalStaleSec = 120

	if err := ReconcileAPI(ctx, q, scaler, cfg); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(scaler.scaled) != 0 {
		t.Fatalf("dry_run must not Scale: %+v", scaler.scaled)
	}
	ev, err := q.LastAutoscalingEventForTarget(ctx, db.LastAutoscalingEventForTargetParams{
		TargetType: string(TargetAPI),
		TargetName: name,
	})
	if err != nil {
		t.Fatalf("last event: %v", err)
	}
	if !ev.DryRun || ev.DesiredReplicas < 2 {
		t.Fatalf("got %+v want dry_run desired>=2", ev)
	}
}
