package llmgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"gratia/internal/db"
)

const (
	BreakerClosed   = "closed"
	BreakerOpen     = "open"
	BreakerHalfOpen = "half_open"
)

var ErrCircuitOpen = errors.New("bifrost circuit breaker is open")

type CircuitBreakerConfig struct {
	Enabled          bool          `json:"enabled"`
	FailureThreshold int           `json:"failure_threshold"`
	OpenTimeout      time.Duration `json:"-"`
}

type breakerConfigJSON struct {
	Enabled          *bool `json:"enabled"`
	FailureThreshold *int  `json:"failure_threshold"`
	OpenTimeoutSec   *int  `json:"open_timeout_seconds"`
}

func DefaultCircuitBreakerConfig() CircuitBreakerConfig {
	return CircuitBreakerConfig{Enabled: true, FailureThreshold: 5, OpenTimeout: 30 * time.Second}
}

func NormalizeCircuitBreakerConfig(c CircuitBreakerConfig) CircuitBreakerConfig {
	if c.FailureThreshold < 1 {
		c.FailureThreshold = 1
	}
	if c.FailureThreshold > 100 {
		c.FailureThreshold = 100
	}
	if c.OpenTimeout < time.Second {
		c.OpenTimeout = time.Second
	}
	if c.OpenTimeout > 30*time.Minute {
		c.OpenTimeout = 30 * time.Minute
	}
	return c
}

func ParseCircuitBreakerConfig(raw []byte) (CircuitBreakerConfig, error) {
	var j breakerConfigJSON
	if err := json.Unmarshal(raw, &j); err != nil {
		return CircuitBreakerConfig{}, fmt.Errorf("decode Bifrost breaker config: %w", err)
	}
	if j.Enabled == nil || j.FailureThreshold == nil || j.OpenTimeoutSec == nil {
		return CircuitBreakerConfig{}, errors.New("Bifrost breaker config requires enabled, failure_threshold, and open_timeout_seconds")
	}
	return NormalizeCircuitBreakerConfig(CircuitBreakerConfig{
		Enabled: *j.Enabled, FailureThreshold: *j.FailureThreshold,
		OpenTimeout: time.Duration(*j.OpenTimeoutSec) * time.Second,
	}), nil
}

func MarshalCircuitBreakerConfig(c CircuitBreakerConfig) ([]byte, error) {
	c = NormalizeCircuitBreakerConfig(c)
	return json.Marshal(struct {
		Enabled          bool `json:"enabled"`
		FailureThreshold int  `json:"failure_threshold"`
		OpenTimeoutSec   int  `json:"open_timeout_seconds"`
	}{c.Enabled, c.FailureThreshold, int(c.OpenTimeout / time.Second)})
}

type CircuitBreaker struct {
	mu             sync.Mutex
	config         CircuitBreakerConfig
	state          string
	failures       int
	openedAt       time.Time
	halfOpenActive bool
	requests       uint64
	failed         uint64
	rejected       uint64
	transitions    uint64
}

func NewCircuitBreaker(config CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{config: NormalizeCircuitBreakerConfig(config), state: BreakerClosed}
}

func (b *CircuitBreaker) Configure(config CircuitBreakerConfig) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.config = NormalizeCircuitBreakerConfig(config)
	if !b.config.Enabled {
		b.setStateLocked(BreakerClosed, time.Now())
		b.failures = 0
		b.halfOpenActive = false
	}
}

func (b *CircuitBreaker) State(now time.Time) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refreshStateLocked(now)
	return b.state
}

// Allow grants a single probe in half-open state; concurrent probes are denied.
func (b *CircuitBreaker) Allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refreshStateLocked(now)
	if !b.config.Enabled {
		b.requests++
		return true
	}
	if b.state == BreakerOpen || (b.state == BreakerHalfOpen && b.halfOpenActive) {
		b.rejected++
		return false
	}
	if b.state == BreakerHalfOpen {
		b.halfOpenActive = true
	}
	b.requests++
	return true
}

func (b *CircuitBreaker) RecordFailure(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.config.Enabled {
		return
	}
	b.failed++
	if b.state == BreakerOpen {
		b.openedAt = now
		return
	}
	if b.state == BreakerHalfOpen || b.state == BreakerClosed && b.failures+1 >= b.config.FailureThreshold {
		b.failures = b.config.FailureThreshold
		b.openedAt = now
		b.halfOpenActive = false
		b.setStateLocked(BreakerOpen, now)
		return
	}
	b.failures++
}

func (b *CircuitBreaker) RecordSuccess(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.config.Enabled {
		return
	}
	switch b.state {
	case BreakerHalfOpen:
		b.failures = 0
		b.halfOpenActive = false
		b.setStateLocked(BreakerClosed, now)
	case BreakerClosed:
		b.failures = 0
	}
}

func (b *CircuitBreaker) refreshStateLocked(now time.Time) {
	if b.config.Enabled && b.state == BreakerOpen && !now.Before(b.openedAt.Add(b.config.OpenTimeout)) {
		b.halfOpenActive = false
		b.setStateLocked(BreakerHalfOpen, now)
	}
}

func (b *CircuitBreaker) setStateLocked(state string, _ time.Time) {
	if state != b.state {
		b.state = state
		b.transitions++
	}
}

func (b *CircuitBreaker) snapshot(now time.Time) (string, uint64, uint64, uint64, uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refreshStateLocked(now)
	return b.state, b.requests, b.failed, b.rejected, b.transitions
}

var (
	sharedBreaker = NewCircuitBreaker(DefaultCircuitBreakerConfig())
	configMu      sync.Mutex
	configLoaded  time.Time
	configTTL     = 5 * time.Second
)

func currentCircuitBreaker(ctx context.Context) *CircuitBreaker {
	configMu.Lock()
	defer configMu.Unlock()
	if time.Since(configLoaded) < configTTL {
		return sharedBreaker
	}
	configLoaded = time.Now()
	if db.Pool == nil {
		return sharedBreaker
	}
	var raw []byte
	if err := db.Pool.QueryRow(ctx, `SELECT bifrost_breaker_config FROM gratia.app_settings LIMIT 1`).Scan(&raw); err != nil {
		return sharedBreaker
	}
	if cfg, err := ParseCircuitBreakerConfig(raw); err == nil {
		sharedBreaker.Configure(cfg)
	}
	return sharedBreaker
}

// ConfigureBifrostCircuitBreaker applies an admin setting immediately in this process.
// Other API/worker processes load the persisted value on their next cache refresh.
func ConfigureBifrostCircuitBreaker(config CircuitBreakerConfig) {
	configMu.Lock()
	sharedBreaker.Configure(config)
	configLoaded = time.Now()
	configMu.Unlock()
}

// BifrostCircuitBreakerConfig returns the in-process effective configuration.
func BifrostCircuitBreakerConfig() CircuitBreakerConfig {
	sharedBreaker.mu.Lock()
	defer sharedBreaker.mu.Unlock()
	return sharedBreaker.config
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// WriteBifrostBreakerPrometheus writes low-cardinality breaker state and totals.
func WriteBifrostBreakerPrometheus(w io.Writer) {
	state, requests, failures, rejected, transitions := sharedBreaker.snapshot(time.Now())
	fmt.Fprintln(w, "# HELP gratiamesh_bifrost_breaker_state Current Bifrost breaker state (one-hot).")
	fmt.Fprintln(w, "# TYPE gratiamesh_bifrost_breaker_state gauge")
	for _, candidate := range []string{BreakerClosed, BreakerOpen, BreakerHalfOpen} {
		value := 0
		if state == candidate {
			value = 1
		}
		fmt.Fprintf(w, "gratiamesh_bifrost_breaker_state{state=%q} %d\n", candidate, value)
	}
	fmt.Fprintln(w, "# HELP gratiamesh_bifrost_breaker_requests_total Calls admitted, failed, or rejected by the breaker.")
	fmt.Fprintln(w, "# TYPE gratiamesh_bifrost_breaker_requests_total counter")
	fmt.Fprintf(w, "gratiamesh_bifrost_breaker_requests_total{result=\"admitted\"} %d\n", requests)
	fmt.Fprintf(w, "gratiamesh_bifrost_breaker_requests_total{result=\"failure\"} %d\n", failures)
	fmt.Fprintf(w, "gratiamesh_bifrost_breaker_requests_total{result=\"rejected\"} %d\n", rejected)
	fmt.Fprintln(w, "# HELP gratiamesh_bifrost_breaker_transitions_total State transitions since process start.")
	fmt.Fprintln(w, "# TYPE gratiamesh_bifrost_breaker_transitions_total counter")
	fmt.Fprintf(w, "gratiamesh_bifrost_breaker_transitions_total %d\n", transitions)
}
