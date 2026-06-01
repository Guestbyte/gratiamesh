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

// ScheduleKnowledgeS3SyncEvery enqueues sync jobs for due S3 collections.
func ScheduleKnowledgeS3SyncEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleKnowledgeS3SyncEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "knowledge_s3_sync", func(ctx context.Context) error {
					tickKnowledgeS3Sync(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickKnowledgeS3Sync(ctx context.Context, q *db.Queries) {
	items, err := q.ListKnowledgeDueForS3Sync(ctx, 32)
	if err != nil {
		log.Printf("[ScheduleKnowledgeS3SyncEvery] list: %v", err)
		return
	}
	for _, k := range items {
		if err := knowledgesvc.EnqueueKnowledgeS3Sync(ctx, q, k.ID, knowledgesvc.IndexTriggerScheduled); err != nil {
			log.Printf("[ScheduleKnowledgeS3SyncEvery] enqueue %s: %v", k.ID, err)
		}
	}
}
