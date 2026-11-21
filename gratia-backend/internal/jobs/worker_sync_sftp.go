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

// SyncKnowledgeSFTPWorker runs SFTP list/enqueue/tombstone/archive phases.
type SyncKnowledgeSFTPWorker struct {
	Queries *db.Queries
}

func (w *SyncKnowledgeSFTPWorker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.SyncSFTPJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	res, _, err := knowledgesvc.RunKnowledgeSFTPSync(ctx, w.Queries, args)
	if err != nil {
		return err
	}
	log.Printf("[SyncKnowledgeSFTP] knowledge_id=%s enqueued=%d tombstoned=%d archived=%d requeued=%v",
		args.KnowledgeID, res.Enqueued, res.Tombstoned, res.Archived, res.Requeued)
	metrics.AddSyncResult("sftp", res.Enqueued, res.Tombstoned)
	return nil
}
