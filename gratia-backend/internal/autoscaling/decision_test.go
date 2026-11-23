package autoscaling

import (
	"strings"
	"testing"
	"time"
)

func TestDecideWorkerQueueScaleUp(t *testing.T) {
	pol := WorkerPolicy{MinReplicas: 1, MaxReplicas: 5, TargetJobsPerReplica: 2}
	d := DecideWorker(WorkerSignal{CurrentReplicas: 1, QueueDepth: 5}, pol, 1, 1)
	if !d.Changed || d.DesiredReplicas != 2 {
		t.Fatalf("got %+v want desired=2 changed", d)
	}
}

func TestDecideWorkerEmptyQueueMin(t *testing.T) {
	pol := WorkerPolicy{MinReplicas: 1, MaxReplicas: 5, TargetJobsPerReplica: 2}
	d := DecideWorker(WorkerSignal{CurrentReplicas: 3, QueueDepth: 0}, pol, 1, 1)
	if !d.Changed || d.DesiredReplicas != 2 {
		t.Fatalf("got %+v want desired=2 (one step down toward min)", d)
	}
}

func TestDecideWorkerEmptyAtMin(t *testing.T) {
	pol := WorkerPolicy{MinReplicas: 1, MaxReplicas: 5, TargetJobsPerReplica: 2}
	d := DecideWorker(WorkerSignal{CurrentReplicas: 1, QueueDepth: 0}, pol, 1, 1)
	if d.Changed {
		t.Fatalf("got %+v want unchanged", d)
	}
}

func TestDecideWorkerOldestPendingBump(t *testing.T) {
	pol := WorkerPolicy{
		MinReplicas: 1, MaxReplicas: 5, TargetJobsPerReplica: 100,
		OldestPendingAgeSec: 60,
	}
	d := DecideWorker(WorkerSignal{
		CurrentReplicas: 1, QueueDepth: 1, OldestPendingAgeSec: 90,
	}, pol, 1, 1)
	if d.DesiredReplicas != 2 {
		t.Fatalf("got %+v want bump to 2", d)
	}
}

func TestDecideWorkerCPUBumpNeedsQueue(t *testing.T) {
	pol := WorkerPolicy{MinReplicas: 1, MaxReplicas: 5, TargetJobsPerReplica: 100, ScaleUpCPUPercent: 70}
	d := DecideWorker(WorkerSignal{
		CurrentReplicas: 1, QueueDepth: 0, CPUPercent: 90, MetricsAvailable: true,
	}, pol, 1, 1)
	if d.Changed {
		t.Fatalf("cpu alone must not scale: %+v", d)
	}
	d = DecideWorker(WorkerSignal{
		CurrentReplicas: 1, QueueDepth: 1, CPUPercent: 90, MetricsAvailable: true,
	}, pol, 1, 1)
	if d.DesiredReplicas != 2 {
		t.Fatalf("got %+v want bump with queue+cpu", d)
	}
}

func TestDecideWorkerClampMax(t *testing.T) {
	pol := WorkerPolicy{MinReplicas: 1, MaxReplicas: 3, TargetJobsPerReplica: 1}
	d := DecideWorker(WorkerSignal{CurrentReplicas: 3, QueueDepth: 100}, pol, 1, 1)
	if d.DesiredReplicas != 3 || d.Changed {
		t.Fatalf("got %+v want stay at max", d)
	}
}

func TestDecideSandboxInvokesScaleUp(t *testing.T) {
	pol := SandboxPolicy{
		MinReplicas: 1, MaxReplicas: 5,
		TargetInvocationsPerReplicaPerMin: 10,
		WindowSec:                         60,
	}
	// 25 invokes in 60s → 25/min → ceil(25/10)=3, capped +1 from current 1 → 2
	d := DecideSandbox(SandboxSignal{
		CurrentReplicas: 1, ReadyPods: 1, InvokesInWindow: 25, WindowSec: 60,
	}, pol, 1, 1)
	if !d.Changed || d.DesiredReplicas != 2 {
		t.Fatalf("got %+v want desired=2", d)
	}
}

func TestDecideSandboxIdleKeepsMin(t *testing.T) {
	pol := SandboxPolicy{MinReplicas: 1, MaxReplicas: 3, TargetInvocationsPerReplicaPerMin: 20, IdleWindowSec: 600}
	d := DecideSandbox(SandboxSignal{
		CurrentReplicas: 1, InvokesInWindow: 0, InvokesInIdle: 0, WindowSec: 60,
	}, pol, 1, 1)
	if d.Changed {
		t.Fatalf("got %+v want unchanged at min", d)
	}
}

func TestDecideSandboxScaleToZero(t *testing.T) {
	pol := SandboxPolicy{
		MinReplicas: 0, MaxReplicas: 3,
		TargetInvocationsPerReplicaPerMin: 20,
		IdleWindowSec:                     600,
		ScaleDownCPUPercent:               100, // allow down even without metrics
	}
	d := DecideSandbox(SandboxSignal{
		CurrentReplicas: 1, InvokesInWindow: 0, InvokesInIdle: 0, WindowSec: 60,
	}, pol, 1, 1)
	if !d.Changed || d.DesiredReplicas != 0 {
		t.Fatalf("got %+v want scale to 0", d)
	}
}

func TestDecideSandboxP95Bump(t *testing.T) {
	pol := SandboxPolicy{
		MinReplicas: 1, MaxReplicas: 5,
		TargetInvocationsPerReplicaPerMin: 1000,
		TargetP95LatencyMs:                500,
	}
	d := DecideSandbox(SandboxSignal{
		CurrentReplicas: 1, ReadyPods: 1, InvokesInWindow: 2, P95LatencyMs: 900, WindowSec: 60,
	}, pol, 1, 1)
	if d.DesiredReplicas != 2 {
		t.Fatalf("got %+v want p95 bump", d)
	}
}

func TestDecideSandboxCPUNeedsInvokes(t *testing.T) {
	pol := SandboxPolicy{
		MinReplicas: 1, MaxReplicas: 5,
		TargetInvocationsPerReplicaPerMin: 1000,
		ScaleUpCPUPercent:                 70,
	}
	d := DecideSandbox(SandboxSignal{
		CurrentReplicas: 1, InvokesInWindow: 0, CPUPercent: 95, MetricsAvailable: true, WindowSec: 60,
	}, pol, 1, 1)
	if d.Changed {
		t.Fatalf("cpu alone must not scale: %+v", d)
	}
}

func TestParseConfigDefaults(t *testing.T) {
	cfg := ParseConfig(nil)
	if cfg.Enabled || !cfg.DryRun {
		t.Fatalf("defaults: %+v", cfg)
	}
	if cfg.Worker.TargetJobsPerReplica != 2 {
		t.Fatalf("worker defaults: %+v", cfg.Worker)
	}
	if cfg.SandboxDefaults.Enabled || cfg.SandboxDefaults.MinReplicas != 1 {
		t.Fatalf("sandbox defaults: %+v", cfg.SandboxDefaults)
	}
}

func TestMergeSandboxPolicyOverride(t *testing.T) {
	en := true
	min := int32(0)
	pol := MergeSandboxPolicy(DefaultSandboxPolicy(), SandboxOverride{
		Enabled: &en, MinReplicas: &min,
	}, true)
	if !pol.Enabled || pol.MinReplicas != 0 {
		t.Fatalf("merge: %+v", pol)
	}
}

func TestPatchConfigReplicas(t *testing.T) {
	out := PatchConfigReplicas([]byte(`{"replicas":1,"image":"x"}`), 3)
	if !strings.Contains(string(out), `"replicas":3`) {
		t.Fatalf("patch: %s", out)
	}
}

func TestDecideAPILatencyScaleUp(t *testing.T) {
	pol := DefaultAPIPolicy()
	pol.Enabled = true
	d := DecideAPI(APISignal{
		CurrentReplicas: 1, RPS: 5, P95LatencyMs: 1200, SignalFresh: true, Requests: 50,
	}, pol, 1, 1)
	if !d.Changed || d.DesiredReplicas != 2 {
		t.Fatalf("got %+v want scale up", d)
	}
}

func TestDecideAPIStaleNoChange(t *testing.T) {
	pol := DefaultAPIPolicy()
	d := DecideAPI(APISignal{
		CurrentReplicas: 2, RPS: 10, P95LatencyMs: 2000, SignalFresh: false,
	}, pol, 1, 1)
	if d.Changed {
		t.Fatalf("stale must not change: %+v", d)
	}
}

func TestDecideAPINeverZero(t *testing.T) {
	pol := DefaultAPIPolicy()
	pol.MinReplicas = 0 // normalize path in DecideAPI
	d := DecideAPI(APISignal{
		CurrentReplicas: 1, RPS: 0, P95LatencyMs: 0, SignalFresh: true,
	}, pol, 1, 1)
	if d.DesiredReplicas < 1 {
		t.Fatalf("must keep >=1: %+v", d)
	}
}

func TestHTTPLoadSnapshotP95(t *testing.T) {
	h := NewHTTPLoad(time.Minute)
	for i := 0; i < 20; i++ {
		h.Observe(200, time.Duration(10+i)*time.Millisecond)
	}
	h.Observe(500, 50*time.Millisecond)
	snap := h.Snapshot(60)
	if snap.Requests < 20 || snap.P95LatencyMs < 10 {
		t.Fatalf("snap=%+v", snap)
	}
	if snap.Rate5xx <= 0 {
		t.Fatalf("expected 5xx rate: %+v", snap)
	}
}
