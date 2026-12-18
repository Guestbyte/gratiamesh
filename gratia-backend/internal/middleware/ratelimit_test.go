package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func httptestRequest(remote, forwarded string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.RemoteAddr = remote
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	return req
}

func TestAllowRecordsUntilLimit(t *testing.T) {
	rl := NewRateLimiter(3, time.Minute)
	now := time.Unix(1_700_000_000, 0)

	if !rl.allow("ip1:/api/v1/foo", now) {
		t.Fatal("first hit should pass")
	}
	if !rl.allow("ip1:/api/v1/foo", now.Add(time.Second)) {
		t.Fatal("second hit should pass")
	}
	if !rl.allow("ip1:/api/v1/foo", now.Add(2*time.Second)) {
		t.Fatal("third hit should pass")
	}
	if rl.allow("ip1:/api/v1/foo", now.Add(3*time.Second)) {
		t.Fatal("fourth hit within window should be rejected")
	}
}

func TestAllowDistinctKeysIndependent(t *testing.T) {
	rl := NewRateLimiter(2, time.Minute)
	now := time.Unix(1_700_000_000, 0)

	if !rl.allow("ip1:/a", now) || !rl.allow("ip1:/a", now.Add(time.Second)) {
		t.Fatal("ip1 should fill its own bucket")
	}
	if rl.allow("ip1:/a", now.Add(2*time.Second)) {
		t.Fatal("ip1 should be over limit")
	}
	if !rl.allow("ip2:/b", now) {
		t.Fatal("different key must not be rate limited by ip1")
	}
}

func TestAllowEvictsIdleBucket(t *testing.T) {
	rl := NewRateLimiter(2, time.Minute)
	now := time.Unix(1_700_000_000, 0)

	if !rl.allow("ip1:/a", now) {
		t.Fatal("seed bucket")
	}
	if len(rl.requests) != 1 {
		t.Fatalf("expected 1 tracked key, got %d", len(rl.requests))
	}

	// After the window fully passes, the next hit must rotate and the old
	// bucket must be evicted rather than rewritten in place.
	if !rl.allow("ip1:/a", now.Add(2*time.Minute)) {
		t.Fatal("next window should pass")
	}
	if len(rl.requests) != 1 {
		t.Fatalf("idle bucket should be evicted, got %d keys", len(rl.requests))
	}

	// A second hit in the new window now counts toward the limit.
	if !rl.allow("ip1:/a", now.Add(2*time.Minute).Add(time.Second)) {
		t.Fatal("new window should allow up to limit")
	}
	if rl.allow("ip1:/a", now.Add(2*time.Minute).Add(2*time.Second)) {
		t.Fatal("limit reached in new window")
	}
}

func TestAllowManyIdleKeysStaysBounded(t *testing.T) {
	rl := NewRateLimiter(5, time.Minute)
	rl.maxTracked = 10 // force the opportunistic sweep to kick in
	now := time.Unix(1_700_000_000, 0)

	for i := 0; i < 500; i++ {
		if !rl.allow(fmtKey(i, "/a"), now.Add(time.Duration(i)*time.Millisecond)) {
			t.Fatal("unique keys should pass")
		}
	}

	// Only maxTracked keys survive at a time; the sweep keeps the map bounded.
	if len(rl.requests) > rl.maxTracked {
		t.Fatalf("map should stay <= maxTracked, got %d", len(rl.requests))
	}

	// After the window fully passes, all remaining buckets are stale; a new
	// hit must rotate and sweep them, leaving a single live bucket.
	after := now.Add(2 * time.Minute)
	if !rl.allow(fmtKey(999, "/a"), after) {
		t.Fatal("post-window hit should pass")
	}
	if len(rl.requests) != 1 {
		t.Fatalf("expected only the live bucket after eviction, got %d", len(rl.requests))
	}
}

func fmtKey(i int, path string) string {
	return "ip" + strconv.Itoa(i) + ":" + path
}

func TestClientIPIgnoresForwardedForFromPublicPeer(t *testing.T) {
	req := httptestRequest("203.0.113.9:4444", "198.51.100.7")
	if got := clientIP(req); got != "203.0.113.9" {
		t.Fatalf("public peer must ignore X-Forwarded-For, got %q", got)
	}
}

func TestClientIPTrustsForwardedForFromPrivateProxy(t *testing.T) {
	req := httptestRequest("172.18.0.4:443", "198.51.100.77, 203.0.113.9")
	if got := clientIP(req); got != "203.0.113.9" {
		t.Fatalf("private proxy should use the hop Caddy appended, got %q", got)
	}
}

func TestClientIPStripsPort(t *testing.T) {
	req := httptestRequest("192.0.2.10:5555", "")
	if got := clientIP(req); got != "192.0.2.10" {
		t.Fatalf("port should be stripped, got %q", got)
	}
}
