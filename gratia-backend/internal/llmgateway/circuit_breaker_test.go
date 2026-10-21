package llmgateway

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCircuitBreakerClosedOpenHalfOpenClosed(t *testing.T) {
	cfg := CircuitBreakerConfig{Enabled: true, FailureThreshold: 2, OpenTimeout: time.Second}
	b := NewCircuitBreaker(cfg)
	now := time.Now()
	if ok := b.Allow(now); !ok || !b.Allow(now) {
		t.Fatal("closed breaker should allow requests")
	}
	b.RecordFailure(now)
	b.RecordFailure(now)
	if got := b.State(now); got != BreakerOpen {
		t.Fatalf("state after threshold = %q, want open", got)
	}
	if b.Allow(now) {
		t.Fatal("open breaker allowed a request before timeout")
	}
	probeAt := now.Add(time.Second)
	if got := b.State(probeAt); got != BreakerHalfOpen {
		t.Fatalf("state after timeout = %q, want half-open", got)
	}
	if !b.Allow(probeAt) || b.Allow(probeAt) {
		t.Fatal("half-open should admit exactly one probe")
	}
	b.RecordSuccess(probeAt)
	if got := b.State(probeAt); got != BreakerClosed {
		t.Fatalf("state after successful probe = %q, want closed", got)
	}
	if !b.Allow(probeAt) {
		t.Fatal("closed breaker should allow traffic after recovery")
	}
}

func TestCircuitBreakerFailedProbeReopens(t *testing.T) {
	b := NewCircuitBreaker(CircuitBreakerConfig{Enabled: true, FailureThreshold: 1, OpenTimeout: time.Second})
	now := time.Now()
	b.RecordFailure(now)
	probeAt := now.Add(time.Second)
	if !b.Allow(probeAt) {
		t.Fatal("expected half-open probe")
	}
	b.RecordFailure(probeAt)
	if got := b.State(probeAt); got != BreakerOpen {
		t.Fatalf("failed probe state = %q, want open", got)
	}
}

func TestCircuitBreakerAllowsOnlyOneConcurrentHalfOpenProbe(t *testing.T) {
	b := NewCircuitBreaker(CircuitBreakerConfig{Enabled: true, FailureThreshold: 1, OpenTimeout: time.Second})
	now := time.Now()
	b.RecordFailure(now)
	probeAt := now.Add(time.Second)
	var wg sync.WaitGroup
	var admitted atomic.Int32
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.Allow(probeAt) {
				admitted.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := admitted.Load(); got != 1 {
		t.Fatalf("concurrent half-open probes admitted = %d, want exactly 1", got)
	}
}

func TestCircuitBreakerConfigClampsUnsafeValues(t *testing.T) {
	got := NormalizeCircuitBreakerConfig(CircuitBreakerConfig{Enabled: true, FailureThreshold: -5, OpenTimeout: -time.Second})
	if got.FailureThreshold < 1 || got.OpenTimeout <= 0 {
		t.Fatalf("normalized config = %+v; want positive limits", got)
	}
	if !errors.Is(ErrCircuitOpen, ErrCircuitOpen) {
		t.Fatal("open sentinel should be stable")
	}
}
