package metrics

import (
	"fmt"
	"io"
	"sync/atomic"
)

var (
	evalRunsCompletedTotal atomic.Uint64
	evalRunsFailedTotal    atomic.Uint64
	evalRunsCancelledTotal atomic.Uint64
	evalCasesPassedTotal   atomic.Uint64
	evalCasesFailedTotal   atomic.Uint64
)

// RecordEvalRunFinished bumps counters for a finished eval run.
// status: completed | failed | cancelled
func RecordEvalRunFinished(status string, passedCases, failedCases int64) {
	switch status {
	case "completed":
		evalRunsCompletedTotal.Add(1)
	case "failed":
		evalRunsFailedTotal.Add(1)
	case "cancelled":
		evalRunsCancelledTotal.Add(1)
	}
	if passedCases > 0 {
		evalCasesPassedTotal.Add(uint64(passedCases))
	}
	if failedCases > 0 {
		evalCasesFailedTotal.Add(uint64(failedCases))
	}
}

// EvalRunsCompletedTotal exposes the completed counter (tests).
func EvalRunsCompletedTotal() uint64 { return evalRunsCompletedTotal.Load() }

// WriteEvalPrometheus emits process-local eval run counters.
func WriteEvalPrometheus(w io.Writer) {
	fmt.Fprintf(w, "# HELP gratiamesh_eval_runs_total Eval runs finished by status (this process)\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_eval_runs_total counter\n")
	fmt.Fprintf(w, "gratiamesh_eval_runs_total{status=\"completed\"} %d\n", evalRunsCompletedTotal.Load())
	fmt.Fprintf(w, "gratiamesh_eval_runs_total{status=\"failed\"} %d\n", evalRunsFailedTotal.Load())
	fmt.Fprintf(w, "gratiamesh_eval_runs_total{status=\"cancelled\"} %d\n", evalRunsCancelledTotal.Load())
	fmt.Fprintf(w, "# HELP gratiamesh_eval_cases_total Eval cases scored by pass/fail (this process)\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_eval_cases_total counter\n")
	fmt.Fprintf(w, "gratiamesh_eval_cases_total{result=\"passed\"} %d\n", evalCasesPassedTotal.Load())
	fmt.Fprintf(w, "gratiamesh_eval_cases_total{result=\"failed\"} %d\n", evalCasesFailedTotal.Load())
}
