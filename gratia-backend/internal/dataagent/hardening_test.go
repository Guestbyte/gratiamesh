package dataagent

import (
	"strings"
	"testing"
)

func TestHardening_DefaultAlwaysCompiles(t *testing.T) {
	h := DefaultHardening()
	if h.EnableExternalAccess {
		t.Fatal("external access must default to false")
	}
	if !h.LockConfiguration {
		t.Fatal("lock_configuration must default to true")
	}
	if h.MemoryLimitMB <= 0 {
		t.Fatalf("MemoryLimitMB: %d", h.MemoryLimitMB)
	}
	if h.MaxExpressionDepth <= 0 {
		t.Fatalf("MaxExpressionDepth: %d", h.MaxExpressionDepth)
	}
	if h.Threads <= 0 {
		t.Fatalf("Threads: %d", h.Threads)
	}
	if h.MaxOpenConns <= 0 {
		t.Fatalf("MaxOpenConns: %d", h.MaxOpenConns)
	}
}

func TestHardening_StatementsContainAllFlags(t *testing.T) {
	stmts := DefaultHardening().Statements()
	if len(stmts) != 5 {
		t.Fatalf("expected 5 statements (no Go-side cap), got %d: %v", len(stmts), stmts)
	}
	want := []string{
		"enable_external_access",
		"lock_configuration",
		"memory_limit",
		"max_expression_depth",
		"threads",
	}
	for _, w := range want {
		hit := false
		for _, s := range stmts {
			if strings.Contains(s, w) {
				hit = true
				break
			}
		}
		if !hit {
			t.Fatalf("missing flag %q in %v", w, stmts)
		}
	}
}

func TestHardening_NewFromEnv(t *testing.T) {
	t.Setenv("K8S_POD_MEMORY_LIMIT_BYTES", "536870912")   // 512Mi
	t.Setenv("K8S_POD_CPU_LIMIT_MILLICORES", "1000")      // 1 core
	h := NewHardening()
	wantMB := int64(536870912) * 80 / 100 / (1024 * 1024)
	if int64(h.MemoryLimitMB) != wantMB {
		t.Fatalf("MemoryLimitMB: got %d want %d", h.MemoryLimitMB, wantMB)
	}
	if h.Threads != 1 {
		t.Fatalf("Threads: got %d want 1", h.Threads)
	}
}

func TestHardening_NewFromEnvCoresLegacy(t *testing.T) {
	// Legacy Helm divisor "1" injected whole cores into a MILLICORES-named env.
	t.Setenv("K8S_POD_CPU_LIMIT_MILLICORES", "2")
	h := NewHardening()
	if h.Threads != 2 {
		t.Fatalf("Threads: got %d want 2 (legacy cores)", h.Threads)
	}
}

func TestHardening_NewFromEnvRoundsUp(t *testing.T) {
	t.Setenv("K8S_POD_CPU_LIMIT_MILLICORES", "500") // 0.5 core -> 1
	h := NewHardening()
	if h.Threads < 1 {
		t.Fatalf("Threads: got %d want >=1", h.Threads)
	}
}

func TestHardening_NewFallsBackWithoutEnv(t *testing.T) {
	// Make sure both env vars are unset.
	t.Setenv("K8S_POD_MEMORY_LIMIT_BYTES", "")
	t.Setenv("K8S_CONTAINER_MEMORY_LIMIT_BYTES", "")
	t.Setenv("K8S_POD_CPU_LIMIT_MILLICORES", "")
	t.Setenv("K8S_CONTAINER_CPU_LIMIT_MILLICORES", "")
	h := NewHardening()
	if h.MemoryLimitMB <= 0 {
		t.Fatalf("MemoryLimitMB: %d", h.MemoryLimitMB)
	}
	if h.Threads <= 0 {
		t.Fatalf("Threads: %d", h.Threads)
	}
}

func TestReadInt64Env(t *testing.T) {
	if _, ok := readInt64Env("GRATIA_NONEXISTENT"); ok {
		t.Fatal("unset env should report !ok")
	}
	t.Setenv("GRATIA_TEST_INT", "12345")
	v, ok := readInt64Env("GRATIA_TEST_INT")
	if !ok || v != 12345 {
		t.Fatalf("got %d / %v", v, ok)
	}
	t.Setenv("GRATIA_TEST_INT", "not-a-number")
	if _, ok := readInt64Env("GRATIA_TEST_INT"); ok {
		t.Fatal("non-numeric env should report !ok")
	}
}
