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

// SyncKnowledgeAzureBlobWorker runs Azure Blob list/enqueue/tombstone phases.
type SyncKnowledgeAzureBlobWorker struct {
	Queries *db.Queries
}

func (w *SyncKnowledgeAzureBlobWorker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.SyncAzureBlobJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	res, _, err := knowledgesvc.RunKnowledgeAzureBlobSync(ctx, w.Queries, args)
	if err != nil {
		return err
	}
	log.Printf("[SyncKnowledgeAzureBlob] knowledge_id=%s enqueued=%d tombstoned=%d requeued=%v",
		args.KnowledgeID, res.Enqueued, res.Tombstoned, res.Requeued)
	metrics.AddSyncResult("azure_blob", res.Enqueued, res.Tombstoned)
	return nil
}
