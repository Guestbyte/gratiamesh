package autoscaling

import (
	"context"
	"encoding/json"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestReconcileSandboxDryRunFromInvokes(t *testing.T) {
	q := openTestDB(t)
	ctx := context.Background()

	if _, err := q.ListRunningSandboxes(ctx); err != nil {
		t.Skipf("list running sandboxes: %v", err)
	}
	if _, err := q.SandboxInvocationWindowStats(ctx, db.SandboxInvocationWindowStatsParams{
		MCPServer: "noop",
		WindowSec: 60,
	}); err != nil {
		t.Skipf("invocation stats unavailable (run migrations): %v", err)
	}

	sbName := "as-test-sb-" + uuid.New().String()[:8]
	k8sName := "gratiamesh-mcp-" + sbName
	cfgJSON, _ := json.Marshal(map[string]any{
		"replicas": 1,
		"k8s_name": k8sName,
		"autoscaling": map[string]any{
			"enabled":                                true,
			"min_replicas":                           1,
			"max_replicas":                           5,
			"target_invocations_per_replica_per_min": 5,
			"window_sec":                             60,
		},
	})

	sb, err := q.CreateSandbox(ctx, db.CreateSandboxParams{
		Name:            sbName,
		RuntimeLanguage: "python",
		Status:          "running",
		Config:          cfgJSON,
	})
	if err != nil {
		t.Fatalf("create sandbox: %v", err)
	}
	t.Cleanup(func() {
		_ = q.DeleteSandbox(context.Background(), sb.ID)
	})

	// mcp_server falls back to sandbox name when mcp_server_id is null.
	for i := 0; i < 20; i++ {
		_, err := q.InsertToolInvocation(ctx, db.InsertToolInvocationParams{
			ToolName:  "ping",
			ToolType:  "mcp",
			MCPServer: pgtype.Text{String: sbName, Valid: true},
			LatencyMs: 10,
			Ok:        true,
		})
		if err != nil {
			t.Fatalf("insert invocation: %v", err)
		}
	}

	scaler := &mockScaler{
		enabled:  true,
		replicas: map[string]int32{k8sName: 1},
	}
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.DryRun = true
	cfg.CooldownSec = 0
	cfg.ScaleDownStabilizationSec = 0
	cfg.SandboxDefaults.Enabled = false

	if err := ReconcileSandboxes(ctx, q, scaler, cfg); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(scaler.scaled) != 0 {
		t.Fatalf("dry_run must not Scale: %+v", scaler.scaled)
	}

	ev, err := q.LastAutoscalingEventForTarget(ctx, db.LastAutoscalingEventForTargetParams{
		TargetType: string(TargetSandbox),
		TargetName: k8sName,
	})
	if err != nil {
		t.Fatalf("last event: %v", err)
	}
	if !ev.DryRun {
		t.Fatalf("expected dry_run, got %+v", ev)
	}
	if ev.DesiredReplicas < 2 {
		t.Fatalf("desired=%d want >=2 (invokes load)", ev.DesiredReplicas)
	}
}
