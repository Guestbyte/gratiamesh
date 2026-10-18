package operator

import "testing"

func TestApplyUtilizationPercent(t *testing.T) {
	out := RuntimeStats{
		MetricsAvailable:   true,
		CPUMillicores:      250,
		MemoryBytes:        128 * 1024 * 1024,
		CPULimitMillicores: 500,
		MemoryLimitBytes:   256 * 1024 * 1024,
	}
	applyUtilizationPercent(&out, 1)
	if out.CPUPercent != 50 {
		t.Fatalf("cpuPercent=%v want 50", out.CPUPercent)
	}
	if out.MemoryPercent != 50 {
		t.Fatalf("memoryPercent=%v want 50", out.MemoryPercent)
	}

	out = RuntimeStats{
		MetricsAvailable:   true,
		CPUMillicores:      300,
		MemoryBytes:        64 * 1024 * 1024,
		CPULimitMillicores: 500,
		MemoryLimitBytes:   256 * 1024 * 1024,
	}
	applyUtilizationPercent(&out, 2)
	if out.CPUPercent != 30 {
		t.Fatalf("cpuPercent=%v want 30 (300 / (500*2))", out.CPUPercent)
	}
	if out.MemoryPercent != 12.5 {
		t.Fatalf("memoryPercent=%v want 12.5", out.MemoryPercent)
	}
}

func TestRoundPercent(t *testing.T) {
	if got := roundPercent(12.34); got != 12.3 {
		t.Fatalf("roundPercent(12.34)=%v", got)
	}
	if got := roundPercent(-1); got != 0 {
		t.Fatalf("roundPercent(-1)=%v", got)
	}
}
