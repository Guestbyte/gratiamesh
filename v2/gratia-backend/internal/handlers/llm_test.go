package handlers

import "testing"

func TestLLMInUseMessage(t *testing.T) {
	tests := []struct {
		name           string
		agents, knowls int64
		want           string
	}{
		{"unused", 0, 0, ""},
		{"agents only", 3, 0, "cannot delete: 3 agent(s) still use this LLM"},
		{"knowledge only", 0, 2, "cannot delete: 2 knowledge collection(s) still use this LLM"},
		{"both", 1, 4, "cannot delete: 1 agent(s) and 4 knowledge collection(s) still use this LLM"},
	}
	for _, tc := range tests {
		got := llmInUseMessage(tc.agents, tc.knowls)
		if got != tc.want {
			t.Errorf("%s: llmInUseMessage(%d, %d) = %q, want %q", tc.name, tc.agents, tc.knowls, got, tc.want)
		}
	}
}
