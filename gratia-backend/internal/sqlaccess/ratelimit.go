package sqlaccess

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"gratia/internal/middleware"
)

// SQLRateLimiter enforces per-user+agent RPM, per-connection RPM, and
// per-connection concurrency caps using middleware.RateLimiter.
// shortcut: in-memory per-replica limiter; move to Postgres counter if strict multi-replica accuracy is needed.
type SQLRateLimiter struct {
	mu           sync.Mutex
	userLimiters map[int]*middleware.RateLimiter // keyed by rpm
	connLimiters map[int]*middleware.RateLimiter // keyed by rpm
	semaphores   map[string]*semEntry            // keyed by datasourceID
}

type semEntry struct {
	cap int
	ch  chan struct{}
}

// DefaultRateLimiter is shared across all SQL tools in this process.
var DefaultRateLimiter = NewSQLRateLimiter()

func NewSQLRateLimiter() *SQLRateLimiter {
	return &SQLRateLimiter{
		userLimiters: map[int]*middleware.RateLimiter{},
		connLimiters: map[int]*middleware.RateLimiter{},
		semaphores:   map[string]*semEntry{},
	}
}

func (l *SQLRateLimiter) AllowUserAgent(key string, rpm int) bool {
	if rpm <= 0 {
		rpm = DefaultUserAgentRatePerMin
	}
	l.mu.Lock()
	rl, ok := l.userLimiters[rpm]
	if !ok {
		rl = middleware.NewRateLimiter(rpm, time.Minute)
		l.userLimiters[rpm] = rl
	}
	l.mu.Unlock()
	return rl.Allow(key)
}

func (l *SQLRateLimiter) AllowConnection(datasourceID string, rpm int) bool {
	if rpm <= 0 {
		rpm = DefaultConnRatePerMin
	}
	l.mu.Lock()
	rl, ok := l.connLimiters[rpm]
	if !ok {
		rl = middleware.NewRateLimiter(rpm, time.Minute)
		l.connLimiters[rpm] = rl
	}
	l.mu.Unlock()
	return rl.Allow(datasourceID)
}

// AcquireConcurrency reserves one concurrent slot for datasourceID, returning a
// release function or false if maxConcurrent is currently saturated.
func (l *SQLRateLimiter) AcquireConcurrency(datasourceID string, maxConcurrent int) (func(), bool) {
	if maxConcurrent <= 0 {
		maxConcurrent = DefaultMaxConcurrent
	}
	l.mu.Lock()
	entry, ok := l.semaphores[datasourceID]
	if !ok || entry.cap != maxConcurrent {
		entry = &semEntry{cap: maxConcurrent, ch: make(chan struct{}, maxConcurrent)}
		l.semaphores[datasourceID] = entry
	}
	ch := entry.ch
	l.mu.Unlock()

	select {
	case ch <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-ch }) }, true
	default:
		return nil, false
	}
}

// TurnCounter tracks SQL tool calls within a single agent run/turn.
type TurnCounter struct {
	n atomic.Int32
}

type turnCounterKey struct{}

// WithTurnCounter attaches a fresh per-turn SQL call counter to ctx.
func WithTurnCounter(ctx context.Context) context.Context {
	return context.WithValue(ctx, turnCounterKey{}, &TurnCounter{})
}

// AllowTurnCall increments the per-turn counter if present in ctx and reports
// whether the call stays within maxCalls.
func AllowTurnCall(ctx context.Context, maxCalls int) bool {
	c, ok := ctx.Value(turnCounterKey{}).(*TurnCounter)
	if !ok || c == nil {
		return true
	}
	if maxCalls <= 0 {
		maxCalls = DefaultMaxCallsPerTurn
	}
	return int(c.n.Add(1)) <= maxCalls
}
