package middleware

import (
	"strconv"
	"testing"
	"time"
)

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
