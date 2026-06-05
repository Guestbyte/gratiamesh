package jobs

import (
	"context"
	"log"
	"runtime/debug"
	"time"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
	"gratia/internal/observability"
)

// ScheduleKnowledgeMicrosoft365SyncEvery enqueues sync jobs for due M365 collections.
func ScheduleKnowledgeMicrosoft365SyncEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleKnowledgeMicrosoft365SyncEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "knowledge_microsoft365_sync", func(ctx context.Context) error {
					tickKnowledgeMicrosoft365Sync(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickKnowledgeMicrosoft365Sync(ctx context.Context, q *db.Queries) {
	items, err := q.ListKnowledgeDueForMicrosoft365Sync(ctx, 32)
	if err != nil {
		log.Printf("[ScheduleKnowledgeMicrosoft365SyncEvery] list: %v", err)
		return
	}
	for _, k := range items {
		if err := knowledgesvc.EnqueueKnowledgeMicrosoft365Sync(ctx, q, k.ID, knowledgesvc.IndexTriggerScheduled); err != nil {
			log.Printf("[ScheduleKnowledgeMicrosoft365SyncEvery] enqueue %s: %v", k.ID, err)
		}
	}
}
