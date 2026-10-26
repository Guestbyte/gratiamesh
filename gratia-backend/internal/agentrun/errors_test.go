package agentrun

import (
	"fmt"
	"strings"
	"testing"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
)

type testErr struct{ msg string }

func (e *testErr) Error() string { return e.msg }

func TestBuildEmptyFallbackMessage(t *testing.T) {
	cases := []struct {
		name        string
		agentName   string
		indicator   string
		errMsg      string
		mustContain string
	}{
		{
			name:        "uses agent name when present",
			agentName:   "Chat Assistant",
			indicator:   "chat-assistant",
			errMsg:      "",
			mustContain: "[Chat Assistant could not answer]",
		},
		{
			name:        "falls back to indicator when name empty",
			agentName:   "",
			indicator:   "support-rag",
			errMsg:      "",
			mustContain: "[support-rag could not answer]",
		},
		{
			name:        "context length error",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "context length exceeded",
			mustContain: "prompt exceeded the model's context length",
		},
		{
			name:        "rate limit error",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "provider rate_limit exceeded",
			mustContain: "rate-limited",
		},
		{
			name:        "timeout error",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "context deadline exceeded",
			mustContain: "timed out",
		},
		{
			name:        "unknown error uses generic cause",
			agentName:   "X",
			indicator:   "x",
			errMsg:      "some random failure",
			mustContain: "returned an empty response",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.errMsg != "" {
				err = &testErr{msg: tc.errMsg}
			}
			agent := db.GratiaAgent{Name: tc.agentName, Indicator: tc.indicator}
			msg := BuildEmptyFallbackMessage(agent, err)
			if !strings.Contains(msg.Content, tc.mustContain) {
				t.Fatalf("missing %q in %q", tc.mustContain, msg.Content)
			}
		})
	}
	t.Run("no choices sentinel", func(t *testing.T) {
		err := fmt.Errorf("model generate: %w", llmgateway.ErrNoChoices)
		msg := BuildEmptyFallbackMessage(db.GratiaAgent{Name: "X", Indicator: "x"}, err)
		if !strings.Contains(msg.Content, "no completion (likely context too long or content filter)") {
			t.Fatalf("got %q", msg.Content)
		}
	})
}

func TestIsEmptyCompletionError(t *testing.T) {
	t.Run("nil is not empty-completion", func(t *testing.T) {
		if IsEmptyCompletionError(nil) {
			t.Fatal("nil must not match")
		}
	})
	t.Run("ErrEmptyCompletion matches", func(t *testing.T) {
		if !IsEmptyCompletionError(ErrEmptyCompletion) {
			t.Fatal("ErrEmptyCompletion must match")
		}
	})
	t.Run("wrapped ErrEmptyCompletion matches", func(t *testing.T) {
		wrapped := fmt.Errorf("agent failed: %w", ErrEmptyCompletion)
		if !IsEmptyCompletionError(wrapped) {
			t.Fatal("wrapped empty completion must match")
		}
	})
	t.Run("ErrNoChoices matches", func(t *testing.T) {
		wrapped := fmt.Errorf("model generate: %w", llmgateway.ErrNoChoices)
		if !IsEmptyCompletionError(wrapped) {
			t.Fatal("ErrNoChoices must match")
		}
	})
	t.Run("no choices bare text does not match", func(t *testing.T) {
		if IsEmptyCompletionError(&testErr{msg: "model generate: no choices in completion response"}) {
			t.Fatal("bare text must not match without sentinel")
		}
	})
	t.Run("random error does not match", func(t *testing.T) {
		if IsEmptyCompletionError(&testErr{msg: "boom"}) {
			t.Fatal("random error must not match")
		}
	})
}
