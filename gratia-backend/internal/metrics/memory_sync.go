package metrics

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	memorySyncMu sync.Mutex
	memorySync   = map[string]*atomic.Uint64{} // key: outcome
)

// IncMemorySync records one AgentMemorySyncJob terminal outcome (ready, failed, disabled).
func IncMemorySync(outcome string) {
	outcome = sanitizeLabel(strings.ToLower(strings.TrimSpace(outcome)), 32)
	if outcome == "" {
		outcome = "unknown"
	}
	addLabeledCounter(&memorySyncMu, memorySync, outcome, 1)
}

func writeMemorySync(w io.Writer) {
	fmt.Fprintf(w, "# HELP gratia_memory_sync_total Agent memory provision sync outcomes\n")
	fmt.Fprintf(w, "# TYPE gratia_memory_sync_total counter\n")
	writeSimpleMap(w, &memorySyncMu, memorySync, "gratia_memory_sync_total", "outcome")
}

func writeSimpleMap(w io.Writer, mu *sync.Mutex, m map[string]*atomic.Uint64, metric, label string) {
	mu.Lock()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	mu.Unlock()
	sort.Strings(keys)
	for _, k := range keys {
		mu.Lock()
		c := m[k]
		mu.Unlock()
		if c == nil {
			continue
		}
		fmt.Fprintf(w, "%s{%s=%q} %d\n", metric, label, k, c.Load())
	}
}
