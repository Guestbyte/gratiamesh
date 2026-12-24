package handlers

import (
	"context"
	"errors"
	"testing"
	"time"

	"gratia/internal/sandbox/operator"
)

type slowStatsOp struct {
	operator.Operator
	delay time.Duration
}

func (o slowStatsOp) RuntimeStats(ctx context.Context, name string) (operator.RuntimeStats, error) {
	if name == "broken" {
		return operator.RuntimeStats{}, errors.New("boom")
	}
	select {
	case <-time.After(o.delay):
	case <-ctx.Done():
		return operator.RuntimeStats{}, ctx.Err()
	}
	return operator.RuntimeStats{K8sName: name, PodsTotal: 1}, nil
}

func TestCollectRuntimeStatsParallelAndBounded(t *testing.T) {
	names := []string{"a", "broken", "b", "c"}
	start := time.Now()
	got := collectRuntimeStats(context.Background(), slowStatsOp{delay: 300 * time.Millisecond}, names)
	if el := time.Since(start); el > time.Second {
		t.Fatalf("probes ran sequentially: %v", el)
	}
	for i, n := range names {
		if got[i].K8sName != n {
			t.Fatalf("stats[%d].K8sName = %q, want %q", i, got[i].K8sName, n)
		}
	}
	if got[0].PodsTotal != 1 || got[1].PodsTotal != 0 {
		t.Fatalf("unexpected stats: %+v", got)
	}

	// A probe slower than the timeout returns empty stats instead of blocking.
	start = time.Now()
	got = collectRuntimeStats(context.Background(), slowStatsOp{delay: time.Minute}, []string{"slow"})
	if el := time.Since(start); el > runtimeStatsProbeTimeout+time.Second {
		t.Fatalf("slow probe not bounded: %v", el)
	}
	if got[0].PodsTotal != 0 {
		t.Fatalf("timed-out probe should be empty: %+v", got[0])
	}
}
