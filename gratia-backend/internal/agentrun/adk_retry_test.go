package agentrun

import (
	"context"
	"errors"
	"testing"
)

func TestDefaultModelRetry_RetriesOn429(t *testing.T) {
	c := defaultModelRetry()
	if c == nil {
		t.Fatal("expected non-nil config")
	}
	if c.MaxRetries < 1 {
		t.Fatalf("expected MaxRetries >= 1, got %d", c.MaxRetries)
	}
	if !c.IsRetryAble(context.Background(), errors.New("HTTP 429 Too Many Requests")) {
		t.Fatal("expected 429 to be retryable")
	}
	if !c.IsRetryAble(context.Background(), errors.New("rate limit exceeded")) {
		t.Fatal("expected 'rate limit' to be retryable")
	}
}

func TestDefaultModelRetry_SkipsValidationErrors(t *testing.T) {
	c := defaultModelRetry()
	if c.IsRetryAble(context.Background(), errors.New("invalid argument: bad JSON")) {
		t.Fatal("validation errors should not be retried")
	}
	if c.IsRetryAble(context.Background(), errors.New("auth failed: 401")) {
		t.Fatal("auth errors should not be retried")
	}
}

func TestDefaultModelRetry_NilErrorNotRetryable(t *testing.T) {
	c := defaultModelRetry()
	if c.IsRetryAble(context.Background(), nil) {
		t.Fatal("nil error should not be retryable")
	}
}

func TestDefaultModelRetry_IsCaseInsensitive(t *testing.T) {
	c := defaultModelRetry()
	if !c.IsRetryAble(context.Background(), errors.New("RATE LIMIT")) {
		t.Fatal("uppercase 'RATE LIMIT' should be retryable")
	}
}
