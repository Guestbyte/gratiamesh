package middleware

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type RateLimiter struct {
	requests map[string][]time.Time
	mu       sync.RWMutex
	limit    int
	window   time.Duration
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
// Allow checks and records one hit for key in the sliding window.
func (rl *RateLimiter) Allow(key string) bool {
	return rl.allow(key, time.Now())
}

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
	return clientIP(r) + ":" + r.URL.Path
}

// clientIP returns the caller address used as the anonymous rate-limit key.
// X-Forwarded-For is honored only when the direct peer is a private, loopback,
// or link-local proxy (Caddy on the compose network). Caddy appends the address
// it accepted, so the rightmost hop is the client. The leftmost hop is
// caller-controlled and must not choose the bucket. The ephemeral port is stripped.
func clientIP(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	peer := net.ParseIP(strings.TrimSpace(host))
	if peer != nil && trustedProxy(peer) {
		if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
			parts := strings.Split(fwd, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				if ip := net.ParseIP(strings.TrimSpace(parts[i])); ip != nil {
					return ip.String()
				}
			}
		}
	}
	if peer != nil {
		return peer.String()
	}
	return host
}

func trustedProxy(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}
