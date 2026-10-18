package jobs

import (
	"context"
	"log"

	"gratia/internal/db"
)

// EnqueueReconcileBifrost enqueues at most one active reconcile job (pending or running).
func EnqueueReconcileBifrost(ctx context.Context, q *db.Queries, maxAttempts int32) error {
	if n, err := q.CountPendingBackgroundJobsByKind(ctx, KindReconcileBifrost); err != nil {
		return err
	} else if n > 0 {
		if extra, err := q.FailExtraPendingBackgroundJobsByKind(ctx, KindReconcileBifrost); err == nil && extra > 0 {
			log.Printf("[ReconcileBifrost] superseded %d duplicate pending job(s)", extra)
		}
		if n, err = q.CountPendingBackgroundJobsByKind(ctx, KindReconcileBifrost); err != nil {
			return err
		} else if n > 0 {
			return nil
		}
	}
	return Enqueue(ctx, q, KindReconcileBifrost, map[string]string{}, maxAttempts)
}
