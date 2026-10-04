package llmgateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBifrostHTTPRequestsTripAndHonorBreaker(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	breaker := NewCircuitBreaker(CircuitBreakerConfig{Enabled: true, FailureThreshold: 2, OpenTimeout: time.Second})
	client := &BifrostClient{baseURL: server.URL, http: server.Client(), breaker: breaker}
	for i := 0; i < 2; i++ {
		resp, err := client.executeHTTP(context.Background(), http.MethodGet, "/health", nil)
		if err != nil {
			t.Fatalf("upstream 503 attempt %d: %v", i+1, err)
		}
		resp.Body.Close()
	}
	if breaker.State(time.Now()) != BreakerOpen {
		t.Fatalf("state after repeated 503 = %s, want open", breaker.State(time.Now()))
	}
	_, err := client.executeHTTP(context.Background(), http.MethodGet, "/health", nil)
	if !errors.Is(err, ErrCircuitOpen) {
		t.Fatalf("request with open breaker error = %v, want ErrCircuitOpen", err)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("Bifrost server received %d requests after breaker trip, want 2", got)
	}
}

func TestBifrostBreakerMetricsExposeStateAndCounters(t *testing.T) {
	b := NewCircuitBreaker(CircuitBreakerConfig{Enabled: true, FailureThreshold: 1, OpenTimeout: time.Minute})
	b.Allow(time.Now())
	b.RecordFailure(time.Now())
	old := sharedBreaker
	sharedBreaker = b
	t.Cleanup(func() { sharedBreaker = old })

	var output strings.Builder
	WriteBifrostBreakerPrometheus(&output)
	for _, expected := range []string{
		"gratiamesh_bifrost_breaker_state{state=\"open\"} 1",
		"gratiamesh_bifrost_breaker_requests_total{result=\"failure\"} 1",
		"gratiamesh_bifrost_breaker_transitions_total 1",
	} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("metrics missing %q:\n%s", expected, output.String())
		}
	}
}

func TestCircuitBreakerConfigJSONRoundTrip(t *testing.T) {
	cfg := CircuitBreakerConfig{Enabled: true, FailureThreshold: 7, OpenTimeout: 42 * time.Second}
	raw, err := MarshalCircuitBreakerConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseCircuitBreakerConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got != cfg {
		t.Fatalf("round-trip = %+v, want %+v", got, cfg)
	}
}
