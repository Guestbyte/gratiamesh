package jobs

import (
	"context"
	"log"
	"runtime/debug"
	"time"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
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
				tickKnowledgeS3Sync(ctx, q)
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
