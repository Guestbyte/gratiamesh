package metrics

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"

	"gratia/internal/db"
)

var (
	autoscalingAppliedTotal   atomic.Uint64
	autoscalingDryRunTotal    atomic.Uint64
	autoscalingBlockedTotal   atomic.Uint64
	autoscalingReconcileTotal atomic.Uint64
)

// RecordAutoscalingEvent increments process-local scaler outcome counters.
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

// WriteAutoscalingPrometheus emits process counters plus DB gauges (24h) for the scaler.
func WriteAutoscalingPrometheus(w io.Writer, ctx context.Context, q *db.Queries) {
	fmt.Fprintf(w, "# HELP gratiamesh_autoscaling_events_total Autoscaler decision events by outcome (this process)\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_autoscaling_events_total counter\n")
	fmt.Fprintf(w, "gratiamesh_autoscaling_events_total{result=\"applied\"} %d\n", autoscalingAppliedTotal.Load())
	fmt.Fprintf(w, "gratiamesh_autoscaling_events_total{result=\"dry_run\"} %d\n", autoscalingDryRunTotal.Load())
	fmt.Fprintf(w, "gratiamesh_autoscaling_events_total{result=\"blocked\"} %d\n", autoscalingBlockedTotal.Load())
	fmt.Fprintf(w, "# HELP gratiamesh_autoscaling_reconcile_events_total All autoscaler events recorded this process lifetime\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_autoscaling_reconcile_events_total counter\n")
	fmt.Fprintf(w, "gratiamesh_autoscaling_reconcile_events_total %d\n", autoscalingReconcileTotal.Load())

	byTarget := map[string]int64{"api": 0, "worker": 0, "sandbox": 0}
	byOutcome := map[string]int64{"applied": 0, "dry_run": 0, "blocked": 0, "other": 0}
	if q != nil {
		if rows, err := q.AutoscalingEventsSummary(ctx); err == nil {
			for _, row := range rows {
				byTarget[row.TargetType] = row.Count
			}
		}
		if rows, err := q.AutoscalingEventsOutcomeSummary(ctx); err == nil {
			for _, row := range rows {
				byOutcome[row.Outcome] = row.Count
			}
		}
	}

	fmt.Fprintf(w, "# HELP gratiamesh_autoscaling_events_24h Autoscaling events in the last 24h by target_type\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_autoscaling_events_24h gauge\n")
	for _, t := range []string{"api", "worker", "sandbox"} {
		fmt.Fprintf(w, "gratiamesh_autoscaling_events_24h{target_type=%q} %d\n", t, byTarget[t])
	}
	fmt.Fprintf(w, "# HELP gratiamesh_autoscaling_events_outcome_24h Autoscaling events in the last 24h by outcome\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_autoscaling_events_outcome_24h gauge\n")
	for _, o := range []string{"applied", "dry_run", "blocked", "other"} {
		fmt.Fprintf(w, "gratiamesh_autoscaling_events_outcome_24h{result=%q} %d\n", o, byOutcome[o])
	}
}
