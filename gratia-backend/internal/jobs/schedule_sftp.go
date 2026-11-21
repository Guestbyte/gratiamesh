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

// ScheduleKnowledgeSFTPSyncEvery enqueues sync jobs for due SFTP collections.
func ScheduleKnowledgeSFTPSyncEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleKnowledgeSFTPSyncEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "knowledge_sftp_sync", func(ctx context.Context) error {
					tickKnowledgeSFTPSync(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickKnowledgeSFTPSync(ctx context.Context, q *db.Queries) {
	items, err := q.ListKnowledgeDueForSFTPSync(ctx, 32)
	if err != nil {
		log.Printf("[ScheduleKnowledgeSFTPSyncEvery] list: %v", err)
		return
	}
	for _, k := range items {
		if err := knowledgesvc.EnqueueKnowledgeSFTPSync(ctx, q, k.ID, knowledgesvc.IndexTriggerScheduled); err != nil {
			log.Printf("[ScheduleKnowledgeSFTPSyncEvery] enqueue %s: %v", k.ID, err)
		}
	}
}
