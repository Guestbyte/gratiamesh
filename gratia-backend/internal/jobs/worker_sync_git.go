package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
	"gratia/internal/metrics"
)

// SyncKnowledgeGitWorker runs Git clone/enqueue/tombstone phases.
type SyncKnowledgeGitWorker struct {
	Queries *db.Queries
}

func (w *SyncKnowledgeGitWorker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.SyncGitJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	res, _, err := knowledgesvc.RunKnowledgeGitSync(ctx, w.Queries, args)
	if err != nil {
		return err
	}
	log.Printf("[SyncKnowledgeGit] knowledge_id=%s enqueued=%d tombstoned=%d requeued=%v",
		args.KnowledgeID, res.Enqueued, res.Tombstoned, res.Requeued)
	metrics.AddSyncResult("git", res.Enqueued, res.Tombstoned)
	return nil
}
