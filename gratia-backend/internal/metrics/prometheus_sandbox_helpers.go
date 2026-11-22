package metrics

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

var (
	sandboxHelperMu    sync.Mutex
	sandboxHelperByKey = map[string]*atomic.Uint64{}
)

// IncSandboxHelper counts one sandbox-runtime helper outcome.
// kind: agent|tool|model ; result: ok|error|forbidden|disabled
func IncSandboxHelper(kind, result string) {
	if kind == "" {
		kind = "unknown"
	}
	if result == "" {
		result = "error"
	}
	addLabeledCounter(&sandboxHelperMu, sandboxHelperByKey, kind+"|"+result, 1)
}

// WriteSandboxHelperPrometheus emits gratiamesh_sandbox_helper_calls_total{kind,result}.
func WriteSandboxHelperPrometheus(w io.Writer) {
	sandboxHelperMu.Lock()
	defer sandboxHelperMu.Unlock()
	fmt.Fprintf(w, "# HELP gratiamesh_sandbox_helper_calls_total Sandbox runtime helper calls by kind and result\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_sandbox_helper_calls_total counter\n")
	for k, c := range sandboxHelperByKey {
		kind, result, _ := splitTwo(k)
		fmt.Fprintf(w, "gratiamesh_sandbox_helper_calls_total{kind=%q,result=%q} %d\n", kind, result, c.Load())
	}
}
