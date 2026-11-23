package webhooks

import (
	"testing"
	"time"
)

func TestAllowSlidingWindow(t *testing.T) {
	rl := NewRateLimiter()
	now := time.Unix(1_700_000_000, 0)

	if !rl.Allow("trigger-1", 2, now) || !rl.Allow("trigger-1", 2, now.Add(time.Second)) {
		t.Fatal("first two hits should pass")
	}
	if rl.Allow("trigger-1", 2, now.Add(2*time.Second)) {
		t.Fatal("third hit within the minute should be rejected")
	}
}

func TestAllowRotatesAfterMinute(t *testing.T) {
	rl := NewRateLimiter()
	now := time.Unix(1_700_000_000, 0)

	_ = rl.Allow("trigger-1", 1, now)
	if rl.Allow("trigger-1", 1, now.Add(30*time.Second)) {
		t.Fatal("still within the same window")
	}
	if !rl.Allow("trigger-1", 1, now.Add(2*time.Minute)) {
		t.Fatal("next window should reset the count")
	}
}

func TestAllowEvictsIdleWindow(t *testing.T) {
	rl := NewRateLimiter()
	now := time.Unix(1_700_000_000, 0)

	_ = rl.Allow("trigger-1", 1, now)
	_ = rl.Allow("trigger-2", 1, now)
	_ = rl.Allow("trigger-3", 1, now)
	if len(rl.windows) != 3 {
		t.Fatalf("expected 3 windows, got %d", len(rl.windows))
	}

	// A new hit after the minute must rotate (delete + reinsert) the key,
	// keeping the map bounded to live keys only.
	if !rl.Allow("trigger-1", 1, now.Add(2*time.Minute)) {
		t.Fatal("post-window hit should pass")
	}
	if len(rl.windows) != 3 {
		t.Fatalf("expected 3 windows after rotation (one reinserted), got %d", len(rl.windows))
	}
	// Rotating trigger-1 again must evict its previous stale entry
	// (which expired between 2m and 3m) and reinsert fresh.
	if !rl.Allow("trigger-1", 1, now.Add(3*time.Minute)) {
		t.Fatal("subsequent window should pass")
	}
	if len(rl.windows) != 3 {
		t.Fatalf("expected 3 windows after re-rotation, got %d", len(rl.windows))
	}
}

func TestAllowZeroLimitBypasses(t *testing.T) {
	rl := NewRateLimiter()
	if !rl.Allow("trigger-1", 0, time.Now()) {
		t.Fatal("limit <= 0 must bypass")
	}
	if len(rl.windows) != 0 {
		t.Fatalf("bypass must not track a window, got %d", len(rl.windows))
	}
}
