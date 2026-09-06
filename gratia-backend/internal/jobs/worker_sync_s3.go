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

// SyncKnowledgeS3Worker runs S3 list/enqueue/tombstone phases.
type SyncKnowledgeS3Worker struct {
	Queries *db.Queries
}

func (w *SyncKnowledgeS3Worker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.SyncS3JobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	res, _, err := knowledgesvc.RunKnowledgeS3Sync(ctx, w.Queries, args)
	if err != nil {
		return err
	}
	log.Printf("[SyncKnowledgeS3] knowledge_id=%s enqueued=%d tombstoned=%d requeued=%v",
		args.KnowledgeID, res.Enqueued, res.Tombstoned, res.Requeued)
	metrics.AddSyncResult("s3", res.Enqueued, res.Tombstoned)
	return nil
}
