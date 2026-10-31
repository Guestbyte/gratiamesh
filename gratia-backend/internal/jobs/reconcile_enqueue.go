package jobs

import (
	"context"
	"log"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
)

// BifrostMirrorRequired is true when at least one enabled provider uses upstream=bifrost.
func BifrostMirrorRequired(ctx context.Context, q *db.Queries) (bool, error) {
	return llmgateway.AnyProviderRequiresBifrost(ctx, q)
}

// EnqueueReconcileBifrost enqueues at most one active reconcile job (pending or running).
func EnqueueReconcileBifrost(ctx context.Context, q *db.Queries, maxAttempts int32) error {
	need, err := BifrostMirrorRequired(ctx, q)
	if err != nil {
		return err
	}
	if !need {
		return nil
	}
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
