package metrics

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWriteGraphPrometheus(t *testing.T) {
	beforeApplied := GraphMutationsAppliedTotal()
	beforeFailed := GraphMutationsFailedTotal()
	beforeCircuit := jobKindCircuitTripsTotal.Load()
	AddGraphMutationApplied()
	AddGraphMutationFailed()
	IncJobKindCircuitTrip("ExtractEntitiesJob")
	ObserveGraphTraversal(50 * time.Millisecond)

	var buf bytes.Buffer
	WriteGraphPrometheus(&buf)
	out := buf.String()
	require.Contains(t, out, "graph_mutations_applied_total")
	require.Contains(t, out, "graph_mutations_failed_total")
	require.Contains(t, out, "graph_traversal_duration_seconds_sum")
	require.Contains(t, out, "graph_traversal_duration_seconds_count")
	require.Contains(t, out, "job_kind_circuit_trips_total")
	require.True(t, strings.Contains(out, "graph_traversal_duration_seconds_count 1") ||
		GraphTraversalCount() >= 1)

	// Restore-ish: counters are monotonic; just verify increments happened.
	require.Equal(t, beforeApplied+1, GraphMutationsAppliedTotal())
	require.Equal(t, beforeFailed+1, GraphMutationsFailedTotal())
	require.Equal(t, beforeCircuit+1, jobKindCircuitTripsTotal.Load())
}
