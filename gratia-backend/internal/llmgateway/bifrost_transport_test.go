package llmgateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBifrostConnectionRefusalOpensClosedBreaker(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	baseURL := server.URL
	server.Close()

	breaker := NewCircuitBreaker(CircuitBreakerConfig{Enabled: true, FailureThreshold: 1, OpenTimeout: time.Minute})
	client := &BifrostClient{baseURL: baseURL, http: http.DefaultClient, breaker: breaker}
	_, err := client.executeHTTP(context.Background(), http.MethodGet, "/health", nil)
	if err == nil {
		t.Fatal("expected connection refusal")
	}
	if got := breaker.State(time.Now()); got != BreakerOpen {
		t.Fatalf("breaker state after transport refusal = %q, want %q (err=%v)", got, BreakerOpen, err)
	}
}

func TestBifrostContextCancellationDoesNotCountAsBreakerFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	breaker := NewCircuitBreaker(CircuitBreakerConfig{Enabled: true, FailureThreshold: 1, OpenTimeout: time.Minute})
	client := &BifrostClient{baseURL: server.URL, http: server.Client(), breaker: breaker}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := client.executeHTTP(ctx, http.MethodGet, "/health", nil)
	if err == nil {
		t.Fatal("expected context cancellation")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v, want context.Canceled", err)
	}
	if got := breaker.State(time.Now()); got != BreakerClosed {
		t.Fatalf("breaker state after context cancellation = %q, want %q", got, BreakerClosed)
	}
}
