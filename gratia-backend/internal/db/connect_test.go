package db

import (
	"testing"
	"time"
)

func TestEnvInt_FallsBackOnUnset(t *testing.T) {
	t.Setenv("GRATIA_TEST_POOL_INT", "")
	if got := envInt("GRATIA_TEST_POOL_INT", 42); got != 42 {
		t.Fatalf("unset: got %d, want 42", got)
	}
}

func TestEnvInt_FallsBackOnGarbage(t *testing.T) {
	t.Setenv("GRATIA_TEST_POOL_INT", "not-a-number")
	if got := envInt("GRATIA_TEST_POOL_INT", 7); got != 7 {
		t.Fatalf("garbage: got %d, want 7", got)
	}
}

func TestEnvInt_FallsBackOnNegative(t *testing.T) {
	t.Setenv("GRATIA_TEST_POOL_INT", "-3")
	if got := envInt("GRATIA_TEST_POOL_INT", 9); got != 9 {
		t.Fatalf("negative: got %d, want 9", got)
	}
}

func TestEnvInt_ParsesValid(t *testing.T) {
	t.Setenv("GRATIA_TEST_POOL_INT", "25")
	if got := envInt("GRATIA_TEST_POOL_INT", 1); got != 25 {
		t.Fatalf("valid: got %d, want 25", got)
	}
}

func TestEnvDuration_FallsBackOnUnset(t *testing.T) {
	t.Setenv("GRATIA_TEST_POOL_DUR", "")
	want := 30 * time.Second
	if got := envDuration("GRATIA_TEST_POOL_DUR", want); got != want {
		t.Fatalf("unset: got %v, want %v", got, want)
	}
}

func TestEnvDuration_FallsBackOnGarbage(t *testing.T) {
	t.Setenv("GRATIA_TEST_POOL_DUR", "not-a-duration")
	want := 1 * time.Minute
	if got := envDuration("GRATIA_TEST_POOL_DUR", want); got != want {
		t.Fatalf("garbage: got %v, want %v", got, want)
	}
}

func TestEnvDuration_ParsesValid(t *testing.T) {
	t.Setenv("GRATIA_TEST_POOL_DUR", "45s")
	if got := envDuration("GRATIA_TEST_POOL_DUR", 1*time.Hour); got != 45*time.Second {
		t.Fatalf("valid: got %v, want 45s", got)
	}
}

func TestEnvDuration_FallsBackOnNegative(t *testing.T) {
	t.Setenv("GRATIA_TEST_POOL_DUR", "-5m")
	want := 10 * time.Minute
	if got := envDuration("GRATIA_TEST_POOL_DUR", want); got != want {
		t.Fatalf("negative: got %v, want %v", got, want)
	}
}

// TestPoolConfig_RespectsEnvVars documents the public contract: each env
// var is honoured when set. We can't call Connect() without a real DB,
// so we exercise the helpers in isolation. Connect() integration is
// covered by the live cluster smoke test.
func TestPoolConfig_RespectsEnvVars(t *testing.T) {
	t.Setenv("GRATIA_DB_POOL_MAX_CONNS", "50")
	t.Setenv("GRATIA_DB_POOL_MIN_CONNS", "5")
	t.Setenv("GRATIA_DB_POOL_MAX_CONN_LIFETIME", "1h")
	t.Setenv("GRATIA_DB_POOL_MAX_CONN_IDLE", "10m")
	t.Setenv("GRATIA_DB_POOL_HEALTHCHECK", "1m")

	if got := envInt("GRATIA_DB_POOL_MAX_CONNS", 0); got != 50 {
		t.Fatalf("MAX_CONNS: got %d, want 50", got)
	}
	if got := envInt("GRATIA_DB_POOL_MIN_CONNS", 0); got != 5 {
		t.Fatalf("MIN_CONNS: got %d, want 5", got)
	}
	if got := envDuration("GRATIA_DB_POOL_MAX_CONN_LIFETIME", 0); got != time.Hour {
		t.Fatalf("MAX_CONN_LIFETIME: got %v, want 1h", got)
	}
	if got := envDuration("GRATIA_DB_POOL_MAX_CONN_IDLE", 0); got != 10*time.Minute {
		t.Fatalf("MAX_CONN_IDLE: got %v, want 10m", got)
	}
	if got := envDuration("GRATIA_DB_POOL_HEALTHCHECK", 0); got != time.Minute {
		t.Fatalf("HEALTHCHECK: got %v, want 1m", got)
	}
}
