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

// ScheduleKnowledgeDriveSyncEvery enqueues sync jobs for due Drive collections.
func ScheduleKnowledgeDriveSyncEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleKnowledgeDriveSyncEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "knowledge_drive_sync", func(ctx context.Context) error {
					tickKnowledgeDriveSync(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickKnowledgeDriveSync(ctx context.Context, q *db.Queries) {
	items, err := q.ListKnowledgeDueForDriveSync(ctx, 32)
	if err != nil {
		log.Printf("[ScheduleKnowledgeDriveSyncEvery] list: %v", err)
		return
	}
	for _, k := range items {
		if err := knowledgesvc.EnqueueKnowledgeDriveSync(ctx, q, k.ID, knowledgesvc.IndexTriggerScheduled); err != nil {
			log.Printf("[ScheduleKnowledgeDriveSyncEvery] enqueue %s: %v", k.ID, err)
		}
	}
}
