package handlers

import (
	"fmt"
	"net/http"
	"runtime"
	"time"

	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
)

var startTime = time.Now()

func Metrics(w http.ResponseWriter, r *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# HELP gratia_uptime_seconds Total uptime in seconds\n")
	fmt.Fprintf(w, "# TYPE gratia_uptime_seconds gauge\n")
	fmt.Fprintf(w, "gratia_uptime_seconds %.0f\n", time.Since(startTime).Seconds())

	fmt.Fprintf(w, "# HELP gratia_memory_alloc_bytes Allocated memory in bytes\n")
	fmt.Fprintf(w, "# TYPE gratia_memory_alloc_bytes gauge\n")
	fmt.Fprintf(w, "gratia_memory_alloc_bytes %d\n", m.Alloc)

	fmt.Fprintf(w, "# HELP gratia_goroutines Number of goroutines\n")
	fmt.Fprintf(w, "# TYPE gratia_goroutines gauge\n")
	fmt.Fprintf(w, "gratia_goroutines %d\n", runtime.NumGoroutine())

	fmt.Fprintf(w, "# HELP gratia_heap_inuse_bytes Heap in-use bytes\n")
	fmt.Fprintf(w, "# TYPE gratia_heap_inuse_bytes gauge\n")
	fmt.Fprintf(w, "gratia_heap_inuse_bytes %d\n", m.HeapInuse)

	fmt.Fprintf(w, "# HELP gratia_heap_sys_bytes Heap reserved from OS bytes\n")
	fmt.Fprintf(w, "# TYPE gratia_heap_sys_bytes gauge\n")
	fmt.Fprintf(w, "gratia_heap_sys_bytes %d\n", m.HeapSys)

	fmt.Fprintf(w, "# HELP gratia_gc_cycles_total Completed GC cycles\n")
	fmt.Fprintf(w, "# TYPE gratia_gc_cycles_total counter\n")
	fmt.Fprintf(w, "gratia_gc_cycles_total %d\n", m.NumGC)

	if db.Pool != nil {
		q := db.New(db.Pool)
		metrics.WriteBackgroundJobsPrometheus(w, r.Context(), q)
		metrics.WriteDBPoolPrometheus(w, db.Pool)
		metrics.WriteAutoscalingPrometheus(w, r.Context(), q)
		metrics.WriteDataPrometheus(w)
	} else {
		metrics.WriteAutoscalingPrometheus(w, r.Context(), nil)
		metrics.WriteDataPrometheus(w)
	}
	metrics.WriteGraphPrometheus(w)
	metrics.WriteContextPolicyPrometheus(w)
	metrics.WriteRAGPrometheus(w)
	metrics.WriteWebSearchPrometheus(w)
	metrics.WriteSandboxHelperPrometheus(w)
	metrics.WriteAgentSandboxPrometheus(w)
	metrics.WriteLiteralQuotesPrometheus(w)
	metrics.WriteHITLPrometheus(w)
	metrics.WriteExtractionPrometheus(w)
	metrics.WriteEvalPrometheus(w)
	llmgateway.WriteBifrostBreakerPrometheus(w)

	total, user, agent, llm := guardrails.BlockCounts()
	tq, spend, retries, cite, outSchema := guardrails.KindBlockCounts()
	fmt.Fprintf(w, "# HELP gratiamesh_guardrail_blocks_total Guardrail blocks by kind and subject\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_guardrail_blocks_total counter\n")
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_total{kind=\"token_quota\",subject=\"user\"} %d\n", user)
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_total{kind=\"token_quota\",subject=\"agent\"} %d\n", agent)
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_total{kind=\"token_quota\",subject=\"llm\"} %d\n", llm)
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_total{kind=\"token_quota\"} %d\n", tq)
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_total{kind=\"spend_cap\"} %d\n", spend)
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_total{kind=\"max_retries\"} %d\n", retries)
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_total{kind=\"require_rag_citation\"} %d\n", cite)
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_total{kind=\"output_schema\"} %d\n", outSchema)
	fmt.Fprintf(w, "# HELP gratiamesh_agent_doomloop_detected_total Identical tool+args repeated consecutively (synthetic nudge, not a hard stop)\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_agent_doomloop_detected_total counter\n")
	fmt.Fprintf(w, "gratiamesh_agent_doomloop_detected_total %d\n", guardrails.DoomLoopDetectedCount())
	fmt.Fprintf(w, "# HELP gratiamesh_guardrail_blocks_sum Total guardrail blocks\n")
	fmt.Fprintf(w, "# TYPE gratiamesh_guardrail_blocks_sum counter\n")
	fmt.Fprintf(w, "gratiamesh_guardrail_blocks_sum %d\n", total)
}
