package guardrails

import "unicode/utf8"

// EstimateInputTokens approximates prompt size as ceil(runes/4).
// This is a coarse pre-check heuristic (not a tokenizer); output tokens
// are still unknown until the LLM responds.
func EstimateInputTokens(parts ...string) int64 {
	var n int64
	for _, p := range parts {
		n += int64(utf8.RuneCountInString(p))
	}
	if n <= 0 {
		return 0
	}
	return (n + 3) / 4
}
