package metrics

import (
	"fmt"
	"io"
	"sync/atomic"
	"time"
)

var (
	graphMutationsAppliedTotal atomic.Uint64
	graphMutationsFailedTotal  atomic.Uint64
	graphTraversalCount          atomic.Uint64
	graphTraversalDurationNs     atomic.Uint64
)

// AddGraphMutationApplied increments applied graph mutation counter.
func AddGraphMutationApplied() {
	graphMutationsAppliedTotal.Add(1)
}

// AddGraphMutationFailed increments failed graph mutation counter.
func AddGraphMutationFailed() {
	graphMutationsFailedTotal.Add(1)
}

// ObserveGraphTraversal records traversal latency for Prometheus summary fields.
func ObserveGraphTraversal(d time.Duration) {
	if d < 0 {
		return
	}
	graphTraversalCount.Add(1)
	graphTraversalDurationNs.Add(uint64(d.Nanoseconds()))
}

// GraphMutationsAppliedTotal returns applied counter (tests).
func GraphMutationsAppliedTotal() uint64 {
	return graphMutationsAppliedTotal.Load()
}

// GraphMutationsFailedTotal returns failed counter (tests).
func GraphMutationsFailedTotal() uint64 {
	return graphMutationsFailedTotal.Load()
}

// GraphTraversalCount returns traversal observation count (tests).
func GraphTraversalCount() uint64 {
	return graphTraversalCount.Load()
}

// WriteGraphPrometheus emits graph memory counters and traversal latency summary.
func WriteGraphPrometheus(w io.Writer) {
	applied := graphMutationsAppliedTotal.Load()
	failed := graphMutationsFailedTotal.Load()
	count := graphTraversalCount.Load()
	sumSec := float64(graphTraversalDurationNs.Load()) / 1e9

	fmt.Fprintf(w, "# HELP graph_mutations_applied_total Graph mutations applied successfully\n")
	fmt.Fprintf(w, "# TYPE graph_mutations_applied_total counter\n")
	fmt.Fprintf(w, "graph_mutations_applied_total %d\n", applied)

	fmt.Fprintf(w, "# HELP graph_mutations_failed_total Graph mutations marked failed\n")
	fmt.Fprintf(w, "# TYPE graph_mutations_failed_total counter\n")
	fmt.Fprintf(w, "graph_mutations_failed_total %d\n", failed)

	fmt.Fprintf(w, "# HELP graph_traversal_duration_seconds Graph BFS traversal latency\n")
	fmt.Fprintf(w, "# TYPE graph_traversal_duration_seconds summary\n")
	fmt.Fprintf(w, "graph_traversal_duration_seconds_sum %.6f\n", sumSec)
	fmt.Fprintf(w, "graph_traversal_duration_seconds_count %d\n", count)
}
