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

// ScheduleKnowledgeGitSyncEvery enqueues sync jobs for due Git collections.
func ScheduleKnowledgeGitSyncEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleKnowledgeGitSyncEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "knowledge_git_sync", func(ctx context.Context) error {
					tickKnowledgeGitSync(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickKnowledgeGitSync(ctx context.Context, q *db.Queries) {
	items, err := q.ListKnowledgeDueForGitSync(ctx, 32)
	if err != nil {
		log.Printf("[ScheduleKnowledgeGitSyncEvery] list: %v", err)
		return
	}
	for _, k := range items {
		if err := knowledgesvc.EnqueueKnowledgeGitSync(ctx, q, k.ID, knowledgesvc.IndexTriggerScheduled); err != nil {
			log.Printf("[ScheduleKnowledgeGitSyncEvery] enqueue %s: %v", k.ID, err)
		}
	}
}
