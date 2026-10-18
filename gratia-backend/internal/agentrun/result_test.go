package agentrun

import (
	"errors"
	"fmt"
	"testing"
)

// Tests for the sentinel errors introduced so the HTTP handler can
// classify LLM failures and return a graceful fallback response
// instead of a 502 loop.
func TestSentinelErrors(t *testing.T) {
	t.Run("ErrEmptyCompletion is identifiable", func(t *testing.T) {
		wrapped := fmt.Errorf("agent failed: %w", ErrEmptyCompletion)
		if !errors.Is(wrapped, ErrEmptyCompletion) {
			t.Fatalf("expected errors.Is to match")
		}
		if wrapped.Error() == "" {
			t.Fatalf("expected non-empty message")
		}
	})
	t.Run("ErrLLMUpstream is identifiable", func(t *testing.T) {
		wrapped := fmt.Errorf("bifrost: %w", ErrLLMUpstream)
		if !errors.Is(wrapped, ErrLLMUpstream) {
			t.Fatalf("expected errors.Is to match")
		}
	})
	t.Run("ErrBuildToolModel is identifiable", func(t *testing.T) {
		wrapped := fmt.Errorf("bind: %w", ErrBuildToolModel)
		if !errors.Is(wrapped, ErrBuildToolModel) {
			t.Fatalf("expected errors.Is to match")
		}
	})
	t.Run("sentinels are distinct", func(t *testing.T) {
		// The handler treats these differently — make sure they don't
		// accidentally collapse into each other through errors.Is.
		wrapped := fmt.Errorf("wrap: %w", ErrEmptyCompletion)
		if errors.Is(wrapped, ErrLLMUpstream) {
			t.Fatalf("ErrEmptyCompletion should not match ErrLLMUpstream")
		}
		wrapped2 := fmt.Errorf("wrap: %w", ErrLLMUpstream)
		if errors.Is(wrapped2, ErrEmptyCompletion) {
			t.Fatalf("ErrLLMUpstream should not match ErrEmptyCompletion")
		}
	})
}
