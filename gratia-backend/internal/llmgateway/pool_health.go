package llmgateway

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	poolBreakerFailureThreshold = 3
	poolBreakerOpenTimeout      = 30 * time.Second
	defaultRateLimitCooldown    = 30 * time.Second
	ewmaAlpha                   = 0.30
	defaultUnmeasuredLatencyMs  = 250.0
)

// ModelHealthSnapshot describes live health of a single real LLM (and optional effort slot).
type ModelHealthSnapshot struct {
	LLMID           string  `json:"llm_id"`
	BreakerState    string  `json:"breaker_state"`
	CooldownUntil   string  `json:"cooldown_until,omitempty"`
	CooldownRemSec  int     `json:"cooldown_remaining_sec,omitempty"`
	Healthy         bool    `json:"healthy"`
	Inflight        int64   `json:"inflight"`
	LatencyEWMAMs   float64 `json:"latency_ewma_ms,omitempty"`
	LastErrorReason string  `json:"last_error_reason,omitempty"`
}

type modelHealthEntry struct {
	breaker       *CircuitBreaker
	cooldownUntil time.Time
	inflight      int64
	lastErr       string
}

// ModelHealthRegistry tracks per-model circuit breakers, 429 cooldowns,
// inflight counts, and Peak EWMA latencies per (llm_id, reasoning_effort).
type ModelHealthRegistry struct {
	mu      sync.Mutex
	models  map[uuid.UUID]*modelHealthEntry
	latEWMA map[string]float64 // key: llmID + "|" + effort
}

// DefaultModelHealth is the process-wide per-model health registry shared by all pools.
var DefaultModelHealth = NewModelHealthRegistry()

func NewModelHealthRegistry() *ModelHealthRegistry {
	return &ModelHealthRegistry{
		models:  make(map[uuid.UUID]*modelHealthEntry),
		latEWMA: make(map[string]float64),
	}
}

func (r *ModelHealthRegistry) entryLocked(id uuid.UUID) *modelHealthEntry {
	e, ok := r.models[id]
	if !ok {
		e = &modelHealthEntry{
			breaker: NewCircuitBreaker(CircuitBreakerConfig{
				Enabled:          true,
				FailureThreshold: poolBreakerFailureThreshold,
				OpenTimeout:      poolBreakerOpenTimeout,
			}),
		}
		r.models[id] = e
	}
	return e
}

// CanSelect reports whether the model is currently eligible (read-only check;
// does not consume a half-open probe slot).
func (r *ModelHealthRegistry) CanSelect(id uuid.UUID, now time.Time) (bool, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.models[id]
	if !ok {
		return true, ""
	}
	if now.Before(e.cooldownUntil) {
		return false, "rate_limited_cooldown"
	}
	if st := e.breaker.State(now); st == BreakerOpen {
		return false, "circuit_open"
	}
	return true, ""
}

// AcquireAttempt checks cooldown + circuit breaker (consuming a half-open probe
// slot when applicable) and increments inflight. Returns release func when ok.
func (r *ModelHealthRegistry) AcquireAttempt(id uuid.UUID, now time.Time) (bool, string, func()) {
	r.mu.Lock()
	e := r.entryLocked(id)
	if now.Before(e.cooldownUntil) {
		r.mu.Unlock()
		return false, "rate_limited_cooldown", nil
	}
	if !e.breaker.Allow(now) {
		r.mu.Unlock()
		return false, "circuit_open", nil
	}
	e.inflight++
	r.mu.Unlock()

	var once sync.Once
	return true, "", func() {
		once.Do(func() {
			r.mu.Lock()
			if e.inflight > 0 {
				e.inflight--
			}
			r.mu.Unlock()
		})
	}
}

// RecordSuccess updates the per-model breaker and (llm_id, effort) EWMA latency.
func (r *ModelHealthRegistry) RecordSuccess(id uuid.UUID, effort string, latency time.Duration, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entryLocked(id)
	e.breaker.RecordSuccess(now)
	e.lastErr = ""
	ms := float64(latency.Milliseconds())
	if ms < 1 {
		ms = 1
	}
	k := id.String() + "|" + effort
	if prev, ok := r.latEWMA[k]; ok {
		r.latEWMA[k] = ewmaAlpha*ms + (1-ewmaAlpha)*prev
	} else {
		r.latEWMA[k] = ms
	}
}

// RecordRateLimit sets the independent 429 cooldown without shortening an
// existing provider Retry-After window.
func (r *ModelHealthRegistry) RecordRateLimit(id uuid.UUID, retryAfter time.Duration, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entryLocked(id)
	if retryAfter <= 0 {
		retryAfter = defaultRateLimitCooldown
	}
	until := now.Add(retryAfter)
	if until.After(e.cooldownUntil) {
		e.cooldownUntil = until
	}
	e.lastErr = "429"
}

// RecordFailure records a retryable failure on the per-model circuit breaker.
func (r *ModelHealthRegistry) RecordFailure(id uuid.UUID, reason string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entryLocked(id)
	e.breaker.RecordFailure(now)
	e.lastErr = reason
}

// FastestScore returns Peak EWMA * (inflight + 1) for the fastest strategy.
func (r *ModelHealthRegistry) FastestScore(id uuid.UUID, effort string) float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	var inflight int64
	if e, ok := r.models[id]; ok {
		inflight = e.inflight
	}
	ewma := defaultUnmeasuredLatencyMs
	if v, ok := r.latEWMA[id.String()+"|"+effort]; ok {
		ewma = v
	}
	return ewma * float64(inflight+1)
}

// Snapshot returns live health metrics for a real model (and optional effort).
func (r *ModelHealthRegistry) Snapshot(id uuid.UUID, effort string, now time.Time) ModelHealthSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	snap := ModelHealthSnapshot{
		LLMID:        id.String(),
		BreakerState: BreakerClosed,
		Healthy:      true,
	}
	if v, ok := r.latEWMA[id.String()+"|"+effort]; ok {
		snap.LatencyEWMAMs = v
	}
	e, ok := r.models[id]
	if !ok {
		return snap
	}
	st := e.breaker.State(now)
	snap.BreakerState = st
	snap.Inflight = e.inflight
	snap.LastErrorReason = e.lastErr
	if now.Before(e.cooldownUntil) {
		snap.CooldownUntil = e.cooldownUntil.UTC().Format(time.RFC3339)
		rem := int(e.cooldownUntil.Sub(now).Seconds())
		if rem < 1 {
			rem = 1
		}
		snap.CooldownRemSec = rem
		snap.Healthy = false
	}
	if st == BreakerOpen {
		snap.Healthy = false
	}
	return snap
}
