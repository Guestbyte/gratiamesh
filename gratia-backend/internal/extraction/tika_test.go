package extraction

import (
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
