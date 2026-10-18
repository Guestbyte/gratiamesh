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

// ScheduleKnowledgeWebSyncEvery enqueues sync jobs for due web collections.
func ScheduleKnowledgeWebSyncEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleKnowledgeWebSyncEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "knowledge_web_sync", func(ctx context.Context) error {
					tickKnowledgeWebSync(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickKnowledgeWebSync(ctx context.Context, q *db.Queries) {
	items, err := q.ListKnowledgeDueForWebSync(ctx, 32)
	if err != nil {
		log.Printf("[ScheduleKnowledgeWebSyncEvery] list: %v", err)
		return
	}
	for _, k := range items {
		if err := knowledgesvc.EnqueueKnowledgeWebSync(ctx, q, k.ID, knowledgesvc.IndexTriggerScheduled); err != nil {
			log.Printf("[ScheduleKnowledgeWebSyncEvery] enqueue %s: %v", k.ID, err)
		}
	}
}
