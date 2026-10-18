package guardrails

import "testing"

func TestEstimateInputTokens(t *testing.T) {
	if got := EstimateInputTokens(""); got != 0 {
		t.Fatalf("empty: %d", got)
	}
	if got := EstimateInputTokens("abcd"); got != 1 {
		t.Fatalf("4 runes → 1 token, got %d", got)
	}
	if got := EstimateInputTokens("abcde"); got != 2 {
		t.Fatalf("5 runes → ceil 2, got %d", got)
	}
	if got := EstimateInputTokens("hola", "mundo"); got != 3 {
		// 4+5=9 runes → ceil(9/4)=3
		t.Fatalf("parts: got %d", got)
	}
	// Unicode: one rune each
	if got := EstimateInputTokens("áéíó"); got != 1 {
		t.Fatalf("unicode 4 runes → 1, got %d", got)
	}
}
