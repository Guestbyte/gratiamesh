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

// ScheduleKnowledgeRSSSyncEvery enqueues sync jobs for due RSS collections.
func ScheduleKnowledgeRSSSyncEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleKnowledgeRSSSyncEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "knowledge_rss_sync", func(ctx context.Context) error {
					tickKnowledgeRSSSync(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickKnowledgeRSSSync(ctx context.Context, q *db.Queries) {
	items, err := q.ListKnowledgeDueForRSSSync(ctx, 32)
	if err != nil {
		log.Printf("[ScheduleKnowledgeRSSSyncEvery] list: %v", err)
		return
	}
	for _, k := range items {
		if err := knowledgesvc.EnqueueKnowledgeRSSSync(ctx, q, k.ID, knowledgesvc.IndexTriggerScheduled); err != nil {
			log.Printf("[ScheduleKnowledgeRSSSyncEvery] enqueue %s: %v", k.ID, err)
		}
	}
}
