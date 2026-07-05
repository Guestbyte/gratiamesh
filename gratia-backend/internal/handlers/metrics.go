package handlers

import (
	"fmt"
	"net/http"
	"runtime"
	"time"

	"gratia/internal/db"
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
		metrics.WriteBackgroundJobsPrometheus(w, r.Context(), db.New(db.Pool))
		metrics.WriteDBPoolPrometheus(w, db.Pool)
	}
	metrics.WriteGraphPrometheus(w)
	metrics.WriteRAGPrometheus(w)
}
