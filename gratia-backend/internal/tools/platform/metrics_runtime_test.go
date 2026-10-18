package platform

import (
	"strings"
	"testing"
)

func TestValidatePromQL(t *testing.T) {
	if err := validatePromQL(`rate(gratia_dbpool_empty_acquire_total[5m])`); err != nil {
		t.Fatalf("allowed: %v", err)
	}
	if err := validatePromQL(`sum(rate(node_cpu_seconds_total[5m]))`); err == nil {
		t.Fatal("expected reject for node_ metric")
	}
	if err := validatePromQL("gratia_x; drop"); err == nil {
		t.Fatal("expected reject for semicolon")
	}
	if err := validatePromQL(strings.Repeat("gratia_x", 200)); err == nil {
		t.Fatal("expected reject for length")
	}
}

func TestPromPresetsCoverBottlenecks(t *testing.T) {
	need := []string{"dbpool_pressure", "http_p95", "http_5xx", "goroutines", "jobs_pending", "memory_alloc"}
	for _, p := range need {
		if _, ok := promPresets[p]; !ok {
			t.Fatalf("missing preset %s", p)
		}
		if err := validatePromQL(promPresets[p]); err != nil {
			t.Fatalf("preset %s invalid: %v", p, err)
		}
	}
}

func TestRuntimeHintsIdleHealthy(t *testing.T) {
	hints := runtimeHints(map[string]any{
		"connected":      true,
		"acquired_conns": int32(0),
		"max_conns":      int32(32),
		"idle_conns":     int32(11),
		"total_conns":    int32(11),
		"acquired_ratio": 0.0,
	}, map[string]any{"pending": int64(0), "failed": int64(0)}, 40, 50<<20)
	joined := strings.Join(hints, " ")
	if !strings.Contains(joined, "healthy/idle") {
		t.Fatalf("hints=%v", hints)
	}
}

func TestRuntimeHintsNearSaturation(t *testing.T) {
	hints := runtimeHints(map[string]any{
		"connected":      true,
		"acquired_conns": int32(30),
		"max_conns":      int32(32),
		"idle_conns":     int32(0),
		"total_conns":    int32(32),
		"acquired_ratio": 30.0 / 32.0,
	}, map[string]any{}, 40, 50<<20)
	joined := strings.Join(hints, " ")
	if !strings.Contains(joined, "saturation") {
		t.Fatalf("hints=%v", hints)
	}
}
