package jobs

import (
	"context"
	"log"
	"runtime/debug"
	"time"

	"gratia/internal/db"
	"gratia/internal/jobcontrol"
	"gratia/internal/jobqueue"
	"gratia/internal/observability"
)

// ScheduleQualityCheckEvery enqueues a periodic QualityCheckJob (V1 metadata)
// that evaluates every production data product contract (PLAN_DATA_CONTRACTS
// §4.1). DedupeKey prevents stacking scans when a scan is already pending or
// running.
func ScheduleQualityCheckEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleQualityCheckEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "quality_check_schedule", func(ctx context.Context) error {
					tickQualityCheck(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickQualityCheck(ctx context.Context, q *db.Queries) {
	paused, err := jobcontrol.IsKindPaused(ctx, q, KindQualityCheck)
	if err != nil {
		log.Printf("[ScheduleQualityCheckEvery] pause check: %v", err)
		return
	}
	if paused {
		return
	}
	// Pass the struct; jobqueue marshals args itself (a pre-marshaled []byte
	// would be re-encoded as a base64 string and the worker would reject it).
	if err := EnqueueWithOpts(ctx, q, KindQualityCheck, QualityCheckJobArgs{}, 2, jobqueue.EnqueueOpts{
		DedupeKey: "quality_check:all",
	}); err != nil {
		log.Printf("[ScheduleQualityCheckEvery] enqueue: %v", err)
	}
}
