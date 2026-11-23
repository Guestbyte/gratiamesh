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

// ScheduleKnowledgeAzureBlobSyncEvery enqueues sync jobs for due Azure Blob collections.
func ScheduleKnowledgeAzureBlobSyncEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleKnowledgeAzureBlobSyncEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "knowledge_azure_blob_sync", func(ctx context.Context) error {
					tickKnowledgeAzureBlobSync(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickKnowledgeAzureBlobSync(ctx context.Context, q *db.Queries) {
	items, err := q.ListKnowledgeDueForAzureBlobSync(ctx, 32)
	if err != nil {
		log.Printf("[ScheduleKnowledgeAzureBlobSyncEvery] list: %v", err)
		return
	}
	for _, k := range items {
		if err := knowledgesvc.EnqueueKnowledgeAzureBlobSync(ctx, q, k.ID, knowledgesvc.IndexTriggerScheduled); err != nil {
			log.Printf("[ScheduleKnowledgeAzureBlobSyncEvery] enqueue %s: %v", k.ID, err)
		}
	}
}
