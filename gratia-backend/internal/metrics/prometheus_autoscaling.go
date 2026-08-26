package metrics

import (
	"fmt"
	"io"
	"sync/atomic"
)

var (
	autoscalingAppliedTotal  atomic.Uint64
	autoscalingDryRunTotal   atomic.Uint64
	autoscalingBlockedTotal  atomic.Uint64
	autoscalingReconcileTotal atomic.Uint64
)

// RecordAutoscalingEvent increments scaler outcome counters for Prometheus.
// result: "applied" | "dry_run" | "blocked" | "other"
func RecordAutoscalingEvent(result string) {
	autoscalingReconcileTotal.Add(1)
	switch result {
	case "applied":
		autoscalingAppliedTotal.Add(1)
	case "dry_run":
		autoscalingDryRunTotal.Add(1)
	case "blocked":
		autoscalingBlockedTotal.Add(1)
	}
}

// AutoscalingAppliedTotal returns the applied-scale counter (tests).
func AutoscalingAppliedTotal() uint64 { return autoscalingAppliedTotal.Load() }

// AutoscalingDryRunTotal returns the dry-run counter (tests).
func AutoscalingDryRunTotal() uint64 { return autoscalingDryRunTotal.Load() }

// AutoscalingBlockedTotal returns the blocked (cooldown/stabilization) counter (tests).
func AutoscalingBlockedTotal() uint64 { return autoscalingBlockedTotal.Load() }

// WriteAutoscalingPrometheus emits autoscaler counters in Prometheus text format.
func WriteAutoscalingPrometheus(w io.Writer) {
	fmt.Fprintf(w, "# HELP gratiamesh_autoscaling_events_total Autoscaler decision events by outcome\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_autoscaling_events_total counter\n")
	fmt.Fprintf(w, "gratiamesh_autoscaling_events_total{result=\"applied\"} %d\n", autoscalingAppliedTotal.Load())
	fmt.Fprintf(w, "gratiamesh_autoscaling_events_total{result=\"dry_run\"} %d\n", autoscalingDryRunTotal.Load())
	fmt.Fprintf(w, "gratiamesh_autoscaling_events_total{result=\"blocked\"} %d\n", autoscalingBlockedTotal.Load())
	fmt.Fprintf(w, "# HELP gratiamesh_autoscaling_reconcile_events_total All autoscaler events recorded this process lifetime\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_autoscaling_reconcile_events_total counter\n")
	fmt.Fprintf(w, "gratiamesh_autoscaling_reconcile_events_total %d\n", autoscalingReconcileTotal.Load())
}
