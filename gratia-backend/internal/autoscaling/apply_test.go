package autoscaling

import (
	"context"
	"testing"

	"gratia/internal/sandbox/operator"
)

type mockScaler struct {
	enabled  bool
	replicas map[string]int32
	scaled   []scaleCall
	stats    operator.RuntimeStats
}

type scaleCall struct {
	name string
	n    int32
}

func (m *mockScaler) Enabled() bool { return m.enabled }

func (m *mockScaler) Scale(_ context.Context, k8sName string, replicas int32) error {
	m.scaled = append(m.scaled, scaleCall{name: k8sName, n: replicas})
	if m.replicas == nil {
		m.replicas = map[string]int32{}
	}
	m.replicas[k8sName] = replicas
	return nil
}

func (m *mockScaler) GetReplicas(_ context.Context, k8sName string) (int32, error) {
	if m.replicas == nil {
		return 1, nil
	}
	if n, ok := m.replicas[k8sName]; ok {
		return n, nil
	}
	return 1, nil
}

func (m *mockScaler) RuntimeStats(context.Context, string) (operator.RuntimeStats, error) {
	return m.stats, nil
}

func TestReconcileWorkerDisabledNoop(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = false
	err := ReconcileWorker(context.Background(), nil, &mockScaler{enabled: true}, cfg)
	if err != nil {
		t.Fatalf("disabled should noop: %v", err)
	}
}

func TestNormalizeConfigClampsWorker(t *testing.T) {
	cfg := NormalizeConfig(Config{
		PollIntervalSec: 0,
		ScaleUpStep:     0,
		Worker: WorkerPolicy{
			MinReplicas: 3, MaxReplicas: 1, TargetJobsPerReplica: 0,
		},
	})
	if cfg.PollIntervalSec != 30 || cfg.ScaleUpStep != 1 {
		t.Fatalf("global clamps: %+v", cfg)
	}
	if cfg.Worker.MaxReplicas != 3 || cfg.Worker.TargetJobsPerReplica != 2 {
		t.Fatalf("worker clamps: %+v", cfg.Worker)
	}
}
