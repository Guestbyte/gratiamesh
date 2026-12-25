package agentrun

import (
	"strings"
	"testing"

	"gratia/internal/agents/contextpolicy"
)

func TestWithProgressNarrationDirectiveIsolation(t *testing.T) {
	base := "You are a helpful assistant."
	conv := &contextpolicy.Policy{
		ProgressNarration: &contextpolicy.ProgressNarration{
			Mode: contextpolicy.ProgressModeConversational,
		},
	}
	det := &contextpolicy.Policy{
		ProgressNarration: &contextpolicy.ProgressNarration{
			Mode: contextpolicy.ProgressModeDeterministic,
		},
	}

	// Eval / OpenAI proxy path (emitStep == false): must NOT alter system prompt.
	if got := withProgressNarrationDirective(base, conv, false); got != base {
		t.Fatalf("expected unchanged prompt when emitStep=false, got %q", got)
	}
	// Deterministic mode: must NOT inject LLM preamble prompt.
	if got := withProgressNarrationDirective(base, det, true); got != base {
		t.Fatalf("expected unchanged prompt in deterministic mode, got %q", got)
	}
	// Conversational + emitStep=true: must inject directive.
	got := withProgressNarrationDirective(base, conv, true)
	if !strings.Contains(got, "Conversational progress updates:") {
		t.Fatalf("expected progress directive, got %q", got)
	}
}
