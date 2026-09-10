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

// SyncKnowledgeMicrosoft365Worker runs SharePoint list/enqueue/tombstone phases.
type SyncKnowledgeMicrosoft365Worker struct {
	Queries *db.Queries
}

func (w *SyncKnowledgeMicrosoft365Worker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.SyncMicrosoft365JobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	res, _, err := knowledgesvc.RunKnowledgeMicrosoft365Sync(ctx, w.Queries, args)
	if err != nil {
		return err
	}
	log.Printf("[SyncKnowledgeMicrosoft365] knowledge_id=%s enqueued=%d tombstoned=%d requeued=%v",
		args.KnowledgeID, res.Enqueued, res.Tombstoned, res.Requeued)
	metrics.AddSyncResult("microsoft365", res.Enqueued, res.Tombstoned)
	return nil
}
