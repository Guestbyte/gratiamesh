package middleware

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

type RateLimiter struct {
	requests   map[string][]time.Time
	mu         sync.RWMutex
	limit      int
	window     time.Duration
	// maxTracked bounds how many distinct buckets the limiter will hold before
	// opportunistically sweeping expired ones (see allow).
	maxTracked int
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		requests:   make(map[string][]time.Time),
		limit:      limit,
		window:     window,
		maxTracked: 4096,
	}
}

// allow records one hit for key at now and reports whether it is permitted.
// Expired buckets are evicted, and the map is hard-capped at maxTracked live
// buckets (least-recently-active evicted when the cap is hit), so distinct
// source IPs cannot grow the map unbounded over the process lifetime.
func (rl *RateLimiter) allow(key string, now time.Time) bool {
	rl.mu.Lock()
	times := rl.requests[key]
	var valid []time.Time
	for _, t := range times {
		if now.Sub(t) < rl.window {
			valid = append(valid, t)
		}
	}
	if len(valid) >= rl.limit {
		rl.mu.Unlock()
		return false
	}
	if len(valid) == 0 && len(times) > 0 {
		// The previous bucket is fully outside the window; drop the key so
		// abandoned IPs do not linger in the map.
		delete(rl.requests, key)
	}
	// Opportunistic sweep: drop any other bucket whose window has fully
	// passed. Runs on every hit; O(n) over live keys, bounded by maxTracked,
	// so the cost is proportional to the capped map size (never unbounded).
	for k := range rl.requests {
		if k == key {
			continue
		}
		hits := rl.requests[k]
		if len(hits) == 0 || now.Sub(hits[0]) >= rl.window {
			delete(rl.requests, k)
		}
	}
	if len(rl.requests) >= rl.maxTracked {
		// Still at the cap after dropping expired buckets (e.g. a burst of
		// distinct live IPs): evict the least-recently-active bucket(s) so
		// the map stays hard-bounded.
		for {
			oldest := ""
			var oldestHit time.Time
			for k := range rl.requests {
				if k == key {
					continue
				}
				hits := rl.requests[k]
				if len(hits) == 0 {
					oldest = k
					break
				}
				hit := hits[0]
				if now.Sub(hit) >= rl.window {
					oldest = k
					break
				}
				if oldest == "" || hit.Before(oldestHit) {
					oldest = k
					oldestHit = hit
				}
			}
			if oldest == "" {
				break // only key left (or map empty)
			}
			delete(rl.requests, oldest)
			if len(rl.requests) < rl.maxTracked {
				break
			}
		}
	}
	rl.requests[key] = append(valid, now)
	rl.mu.Unlock()
	return true
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := rl.key(r)
		now := time.Now()

		if !rl.allow(key, now) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit exceeded"}`))
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (rl *RateLimiter) key(r *http.Request) string {
	ip := r.RemoteAddr
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		ip = strings.Split(fwd, ",")[0]
	}
	return ip + ":" + r.URL.Path
}
