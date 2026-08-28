package webhooks

import (
	"sync"
	"time"
)

// RateLimiter is a simple in-memory per-trigger sliding window (per process).
type RateLimiter struct {
	mu      sync.Mutex
	windows map[string]*rateWindow
}

type rateWindow struct {
	count int
	start time.Time
}

// NewRateLimiter constructs an empty limiter.
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{windows: make(map[string]*rateWindow)}
}

// Allow reports whether one more event is permitted for key within limitPerMinute.
func (r *RateLimiter) Allow(key string, limitPerMinute int, now time.Time) bool {
	if limitPerMinute <= 0 {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.windows[key]
	if !ok || now.Sub(w.start) >= time.Minute {
		r.windows[key] = &rateWindow{count: 1, start: now}
		return true
	}
	if w.count >= limitPerMinute {
		return false
	}
	w.count++
	return true
}

// DefaultLimiter is shared by inbound handlers in this process.
var DefaultLimiter = NewRateLimiter()
