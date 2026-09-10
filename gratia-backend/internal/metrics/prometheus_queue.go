package metrics

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"

	"gratia/internal/db"
)

var reaperReclaimedTotal atomic.Uint64

// AddReaperReclaimed increments the Prometheus counter for stale job reclaims.
func AddReaperReclaimed(n int64) {
	if n > 0 {
		reaperReclaimedTotal.Add(uint64(n))
	}
}

// ReaperReclaimedTotal returns the current reaper reclaim counter (for tests).
func ReaperReclaimedTotal() uint64 {
	return reaperReclaimedTotal.Load()
}

// WriteBackgroundJobsPrometheus emits queue gauges and the reaper counter in Prometheus text format.
func WriteBackgroundJobsPrometheus(w io.Writer, ctx context.Context, q *db.Queries) {
	var pending, running int64
	if q != nil {
		if c, err := q.CountBackgroundJobsByStatus(ctx, "pending"); err == nil {
			pending = c
		}
		if c, err := q.CountBackgroundJobsByStatus(ctx, "running"); err == nil {
			running = c
		}
	}

	fmt.Fprintf(w, "# HELP background_jobs_pending Pending background jobs in gratia.background_jobs\n")
	fmt.Fprintf(w, "# TYPE background_jobs_pending gauge\n")
	fmt.Fprintf(w, "background_jobs_pending %d\n", pending)

	fmt.Fprintf(w, "# HELP background_jobs_running Running background jobs in gratia.background_jobs\n")
	fmt.Fprintf(w, "# TYPE background_jobs_running gauge\n")
	fmt.Fprintf(w, "background_jobs_running %d\n", running)

	fmt.Fprintf(w, "# HELP reaper_reclaimed_total Stale running background jobs requeued by the reaper\n")
	fmt.Fprintf(w, "# TYPE reaper_reclaimed_total counter\n")
	fmt.Fprintf(w, "reaper_reclaimed_total %d\n", reaperReclaimedTotal.Load())
}
