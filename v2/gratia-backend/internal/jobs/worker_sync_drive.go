package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
)

// SyncKnowledgeDriveWorker runs Drive list/enqueue/tombstone phases.
type SyncKnowledgeDriveWorker struct {
	Queries *db.Queries
}

func (w *SyncKnowledgeDriveWorker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.SyncDriveJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	res, _, err := knowledgesvc.RunKnowledgeDriveSync(ctx, w.Queries, args)
	if err != nil {
		return err
	}
	log.Printf("[SyncKnowledgeDrive] knowledge_id=%s enqueued=%d tombstoned=%d requeued=%v",
		args.KnowledgeID, res.Enqueued, res.Tombstoned, res.Requeued)
	return nil
}
