package extraction

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTikaHTTPTimeout_default(t *testing.T) {
	t.Setenv("TIKA_TIMEOUT_SECONDS", "")
	t.Setenv("TIKA_TIMEOUT", "")
	if got := TikaHTTPTimeout(); got != 5*time.Minute {
		t.Fatalf("default = %v, want 5m", got)
	}
}

func TestTikaHTTPTimeout_secondsEnv(t *testing.T) {
	t.Setenv("TIKA_TIMEOUT_SECONDS", "300")
	t.Setenv("TIKA_TIMEOUT", "")
	if got := TikaHTTPTimeout(); got != 5*time.Minute {
		t.Fatalf("got %v, want 5m", got)
	}
}

func TestTikaHTTPTimeout_durationEnv(t *testing.T) {
	t.Setenv("TIKA_TIMEOUT_SECONDS", "")
	t.Setenv("TIKA_TIMEOUT", "90s")
	if got := TikaHTTPTimeout(); got != 90*time.Second {
		t.Fatalf("got %v, want 90s", got)
	}
}

func TestTikaHTTPTimeout_clampsLow(t *testing.T) {
	t.Setenv("TIKA_TIMEOUT_SECONDS", "5")
	t.Setenv("TIKA_TIMEOUT", "")
	if got := TikaHTTPTimeout(); got != minTikaTimeout {
		t.Fatalf("got %v, want min %v", got, minTikaTimeout)
	}
}

func TestNewTikaClient_usesTimeout(t *testing.T) {
	t.Setenv("TIKA_TIMEOUT_SECONDS", "300")
	c := NewTikaClient()
	if c.timeout != 5*time.Minute || c.client.Timeout != 5*time.Minute {
		t.Fatalf("client timeout = %v", c.client.Timeout)
	}
}

func TestTikaExtractRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("12345"))
	}))
	defer server.Close()
	client := &TikaClient{baseURL: server.URL, client: server.Client(), timeout: time.Second, maxResponseBytes: 4}
	_, err := client.Extract(context.Background(), "application/pdf", "large.pdf", strings.NewReader("pdf"))
	if err == nil || !strings.Contains(err.Error(), "response exceeds limit") {
		t.Fatalf("expected oversized-response error, got %v", err)
	}
}

func TestTikaExtractAcceptsResponseAtLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("1234"))
	}))
	defer server.Close()
	client := &TikaClient{baseURL: server.URL, client: server.Client(), timeout: time.Second, maxResponseBytes: 4}
	got, err := client.Extract(context.Background(), "application/pdf", "small.pdf", strings.NewReader("pdf"))
	if err != nil || got != "1234" {
		t.Fatalf("got %q, err=%v", got, err)
	}
}
