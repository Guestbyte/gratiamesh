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
	graphTraversalCount        atomic.Uint64
	graphTraversalDurationNs   atomic.Uint64
	// Fase 4 extraction counters
	graphExtractionOk             atomic.Uint64
	graphExtractionInvalidJSON    atomic.Uint64
	graphExtractionTransient      atomic.Uint64
	graphExtractionTokensInTotal  atomic.Uint64
	graphExtractionTokensOutTotal atomic.Uint64
	jobKindCircuitTripsTotal      atomic.Uint64
)

// AddGraphMutationApplied increments applied graph mutation counter.
func AddGraphMutationApplied() {
	graphMutationsAppliedTotal.Add(1)
}

// AddGraphMutationFailed increments failed graph mutation counter.
func AddGraphMutationFailed() {
	graphMutationsFailedTotal.Add(1)
}

// AddGraphExtractionOk bumps the counter for successful entity extraction
// runs (LLM returned parseable JSON; ops may be empty when the LLM
// correctly concluded the chunk has no entities).
func AddGraphExtractionOk() {
	graphExtractionOk.Add(1)
}

// AddGraphExtractionInvalidJSON bumps the counter for permanent failures
// (LLM returned garbage we could not parse). The worker DLQs these.
func AddGraphExtractionInvalidJSON() {
	graphExtractionInvalidJSON.Add(1)
}

// AddGraphExtractionTransient bumps the counter for transient upstream
// failures (Bifrost 5xx, network reset). The worker retries these
// with backoff; the counter exists so operators can spot upstream
// saturation without grepping DLQs.
func AddGraphExtractionTransient() {
	graphExtractionTransient.Add(1)
}

// AddGraphExtractionTokensIn accumulates prompt tokens used by the
// extractor. Combined with token-out lets ops forecast spend.
func AddGraphExtractionTokensIn(n int) {
	if n > 0 {
		graphExtractionTokensInTotal.Add(uint64(n))
	}
}

// AddGraphExtractionTokensOut accumulates completion tokens.
func AddGraphExtractionTokensOut(n int) {
	if n > 0 {
		graphExtractionTokensOutTotal.Add(uint64(n))
	}
}

// IncJobKindCircuitTrip records an auto-pause of a background job kind
// (provider quota / availability). Label is emitted as a fixed counter bump;
// kind is logged; cardinality kept low via a single total.
func IncJobKindCircuitTrip(kind string) {
	_ = kind
	jobKindCircuitTripsTotal.Add(1)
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

	// Fase 4 extraction counters.
	fmt.Fprintf(w, "# HELP graph_extraction_jobs_total{outcome=ok|invalid|transient} Entity-extraction runs by outcome\n")
	fmt.Fprintf(w, "# TYPE graph_extraction_jobs_total counter\n")
	fmt.Fprintf(w, "graph_extraction_jobs_total{outcome=\"ok\"} %d\n", graphExtractionOk.Load())
	fmt.Fprintf(w, "graph_extraction_jobs_total{outcome=\"invalid\"} %d\n", graphExtractionInvalidJSON.Load())
	fmt.Fprintf(w, "graph_extraction_jobs_total{outcome=\"transient\"} %d\n", graphExtractionTransient.Load())

	fmt.Fprintf(w, "# HELP graph_extraction_tokens_total{dir=in|out} Cumulative tokens used by entity extraction\n")
	fmt.Fprintf(w, "# TYPE graph_extraction_tokens_total counter\n")
	fmt.Fprintf(w, "graph_extraction_tokens_total{dir=\"in\"} %d\n", graphExtractionTokensInTotal.Load())
	fmt.Fprintf(w, "graph_extraction_tokens_total{dir=\"out\"} %d\n", graphExtractionTokensOutTotal.Load())

	fmt.Fprintf(w, "# HELP job_kind_circuit_trips_total Background job kinds auto-paused (provider quota)\n")
	fmt.Fprintf(w, "# TYPE job_kind_circuit_trips_total counter\n")
	fmt.Fprintf(w, "job_kind_circuit_trips_total %d\n", jobKindCircuitTripsTotal.Load())
}
