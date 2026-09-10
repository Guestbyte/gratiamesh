package dataagent

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
)

// Hardening is the 5-flag configuration the future DuckDB backend
// will apply at boot. It is a plain struct so the API pod (no DuckDB)
// can still produce a deterministic value to log and to expose via
// the data_agents endpoint, and so the worker pod can consume it
// when the CGO build tag lands.
//
// The flags are: enable_external_access, lock_configuration,
// memory_limit, max_expression_depth, threads. The Go-side
// SetMaxOpenConns(8) cap is part of the same struct because the two
// layers must agree.
type Hardening struct {
	EnableExternalAccess  bool
	LockConfiguration     bool
	MemoryLimitMB         int
	MaxExpressionDepth    int
	Threads               int
	MaxOpenConns          int
}

// DefaultHardening returns a safe, dev-friendly value that always
// compiles. The K8s-aware sources (Downward API + cgroup files) are
// read in NewHardening; this is the fallback.
func DefaultHardening() Hardening {
	return Hardening{
		EnableExternalAccess: false,
		LockConfiguration:    true,
		MemoryLimitMB:        512,
		MaxExpressionDepth:   1000,
		Threads:              2,
		MaxOpenConns:         8,
	}
}

// NewHardening probes the pod environment in 5-priority order and
// returns a fully-populated Hardening. The same lookup function is
// used for memory and threads so the rules stay consistent.
func NewHardening() Hardening {
	h := DefaultHardening()
	h.MemoryLimitMB = calculateMemoryLimitMB()
	h.Threads = calculateThreads()
	return h
}

// Statements returns the SET statements a DuckDB backend would run
// to apply h. The API pod can use this to log the effective policy
// even though it does not run DuckDB.
func (h Hardening) Statements() []string {
	return []string{
		fmt.Sprintf("SET enable_external_access = %t;", h.EnableExternalAccess),
		fmt.Sprintf("SET lock_configuration = %t;", h.LockConfiguration),
		fmt.Sprintf("SET memory_limit = '%dMB';", h.MemoryLimitMB),
		fmt.Sprintf("SET max_expression_depth = %d;", h.MaxExpressionDepth),
		fmt.Sprintf("SET threads = %d;", h.Threads),
	}
}

// calculateMemoryLimitMB returns 80% of the pod memory limit, in MB.
//
// Priority:
//  1. K8S_POD_MEMORY_LIMIT_BYTES env (Downward API, value in bytes).
//  2. K8S_CONTAINER_MEMORY_LIMIT_BYTES env (Downward API per-container).
//  3. /sys/fs/cgroup/memory.max (cgroup v2, plain number).
//  4. /sys/fs/cgroup/memory/memory.limit_in_bytes (cgroup v1, legacy).
//  5. Fallback: 512MB (dev local).
func calculateMemoryLimitMB() int {
	for _, key := range []string{
		"K8S_POD_MEMORY_LIMIT_BYTES",
		"K8S_CONTAINER_MEMORY_LIMIT_BYTES",
	} {
		if v, ok := readInt64Env(key); ok && v > 0 {
			return int((v * 80) / 100 / (1024 * 1024))
		}
	}
	for _, path := range []string{
		"/sys/fs/cgroup/memory.max",
		"/sys/fs/cgroup/memory/memory.limit_in_bytes",
	} {
		if v, ok := readInt64File(path); ok && v > 0 {
			return int((v * 80) / 100 / (1024 * 1024))
		}
	}
	return 512
}

// calculateThreads returns the number of threads DuckDB should use,
// aligned with the pod's CPU limit (not the node's).
//
// Priority:
//  1. K8S_POD_CPU_LIMIT_MILLICORES (Downward API, millicores).
//  2. K8S_CONTAINER_CPU_LIMIT_MILLICORES (Downward API per-container).
//  3. GOMAXPROCS (Go runtime, cgroup-aware in modern Go).
//  4. runtime.NumCPU() (last resort, can be excessive on shared nodes).
//  5. Fallback: 2.
func calculateThreads() int {
	for _, key := range []string{
		"K8S_POD_CPU_LIMIT_MILLICORES",
		"K8S_CONTAINER_CPU_LIMIT_MILLICORES",
	} {
		if v, ok := readInt64Env(key); ok && v > 0 {
			// Accept both millicores (preferred: Downward API divisor 1m)
			// and whole cores (legacy divisor "1" misconfiguration).
			milli := v
			if v < 100 {
				milli = v * 1000
			}
			n := int(milli / 1000)
			if n < 1 {
				n = 1
			}
			return n
		}
	}
	if g := runtime.GOMAXPROCS(0); g > 0 {
		return g
	}
	if n := runtime.NumCPU(); n > 0 {
		return n
	}
	return 2
}

func readInt64Env(key string) (int64, bool) {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func readInt64File(path string) (int64, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	s := string(b)
	if s == "" || s == "max" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
