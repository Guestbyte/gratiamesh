package handlers

import (
	"fmt"
	"net/http"
	"runtime"
	"time"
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
}
