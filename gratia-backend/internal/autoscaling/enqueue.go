package autoscaling

import (
	"context"
	"log"

	"gratia/internal/db"
	"gratia/internal/jobcontrol"
	"gratia/internal/jobqueue"
)

// KindAutoscaleReconcile is the background job kind for one reconcile tick.
const KindAutoscaleReconcile = "AutoscaleReconcileJob"

// EnqueueReconcile enqueues at most one pending AutoscaleReconcileJob.
func EnqueueReconcile(ctx context.Context, q *db.Queries, maxAttempts int32) error {
	if n, err := q.CountPendingBackgroundJobsByKind(ctx, KindAutoscaleReconcile); err != nil {
		return err
	} else if n > 0 {
		if extra, err := q.FailExtraPendingBackgroundJobsByKind(ctx, KindAutoscaleReconcile); err == nil && extra > 0 {
			log.Printf("[Autoscale] superseded %d duplicate pending job(s)", extra)
		}
		if n, err = q.CountPendingBackgroundJobsByKind(ctx, KindAutoscaleReconcile); err != nil {
			return err
		} else if n > 0 {
			return nil
		}
	}
	if maxAttempts <= 0 {
		maxAttempts = 2
	}
	return jobqueue.Enqueue(ctx, q, KindAutoscaleReconcile, map[string]string{}, maxAttempts)
}

// MaybeEnqueueIfEnabled loads settings and enqueues when autoscaling is on.
func MaybeEnqueueIfEnabled(ctx context.Context, q *db.Queries) error {
	if paused, err := jobcontrol.IsKindPaused(ctx, q, KindAutoscaleReconcile); err != nil {
		return err
	} else if paused {
		return nil
	}
	cfg, err := LoadConfig(ctx, q)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return nil
	}
	return EnqueueReconcile(ctx, q, 2)
}
