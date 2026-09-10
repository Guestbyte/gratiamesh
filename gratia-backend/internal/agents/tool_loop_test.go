package agents

import (
	"fmt"
	"testing"
)

func TestToolCallFingerprintStable(t *testing.T) {
	a := ToolCallFingerprint("add", `{"numbers":[1,3,3,5,5]}`)
	b := ToolCallFingerprint("add", `{"numbers": [1, 3, 3, 5, 5]}`)
	if a == "" || a != b {
		t.Fatalf("fingerprints differ: %q vs %q", a, b)
	}
	c := ToolCallFingerprint("add", `{"numbers":[1,3,3,5,6]}`)
	if a == c {
		t.Fatal("expected different fingerprint for different args")
	}
}

func TestCheckDoomLoopBlocksAtThreshold(t *testing.T) {
	ctx, trace := WithRunTrace(t.Context())
	_ = ctx
	args := `{"numbers":[99]}`

	for i := 1; i <= 2; i++ {
		blocked, _ := trace.CheckDoomLoop("add", args, 3)
		if blocked {
			t.Fatalf("call %d should execute", i)
		}
	}
	blocked, msg := trace.CheckDoomLoop("add", args, 3)
	if !blocked || msg == "" || !IsDoomLoopSynthetic(msg) {
		t.Fatalf("call 3 should block, got blocked=%v msg=%q", blocked, msg)
	}
	// Counter reset after nudge — same call allowed again once.
	blocked, _ = trace.CheckDoomLoop("add", args, 3)
	if blocked {
		t.Fatal("expected counter reset after synthetic nudge")
	}
}

func TestCheckDoomLoopDifferentArgsNoBlock(t *testing.T) {
	_, trace := WithRunTrace(t.Context())
	for i := 1; i <= 5; i++ {
		blocked, _ := trace.CheckDoomLoop("fetch_post", fmt.Sprintf(`{"post_id":%d}`, i), 3)
		if blocked {
			t.Fatalf("pagination-like args should not block at i=%d", i)
		}
	}
}
