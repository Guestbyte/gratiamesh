package promptimprove

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExtractResponseAndExpected(t *testing.T) {
	resp, _ := json.Marshal(map[string]any{"content": "actual answer here", "llm": "x"})
	if got := extractResponseContent(resp); got != "actual answer here" {
		t.Fatalf("response content: %q", got)
	}
	exp, _ := json.Marshal(map[string]any{
		"expected_answer":   "gold",
		"expected_behavior": "cite sources",
	})
	if got := extractExpectedAnswer(exp); got != "gold" {
		t.Fatalf("expected_answer: %q", got)
	}
	if got := extractExpectedBehavior(exp); got != "cite sources" {
		t.Fatalf("expected_behavior: %q", got)
	}
	long := strings.Repeat("x", 2000)
	if got := truncateRunes(long, 10); len([]rune(got)) != 11 { // 10 + ellipsis
		t.Fatalf("truncate len=%d got=%q", len([]rune(got)), got)
	}
}
