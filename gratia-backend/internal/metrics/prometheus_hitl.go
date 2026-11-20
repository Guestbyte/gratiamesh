package metrics

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

var (
	hitlMu    sync.Mutex
	hitlByKey = map[string]*atomic.Uint64{}
)

// IncHITL counts HITL lifecycle events: pending|approved|rejected|expired.
func IncHITL(status string) {
	if status == "" {
		status = "unknown"
	}
	addLabeledCounter(&hitlMu, hitlByKey, status, 1)
}

// WriteHITLPrometheus emits gratiamesh_hitl_requests_total{status}.
func WriteHITLPrometheus(w io.Writer) {
	hitlMu.Lock()
	defer hitlMu.Unlock()
	fmt.Fprintf(w, "# HELP gratiamesh_hitl_requests_total HITL durable request lifecycle events\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_hitl_requests_total counter\n")
	for status, c := range hitlByKey {
		fmt.Fprintf(w, "gratiamesh_hitl_requests_total{status=%q} %d\n", status, c.Load())
	}
}
