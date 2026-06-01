package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
)

// SyncKnowledgeWebWorker runs web crawl/enqueue/tombstone phases.
type SyncKnowledgeWebWorker struct {
	Queries *db.Queries
}

func (w *SyncKnowledgeWebWorker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.SyncWebJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	res, _, err := knowledgesvc.RunKnowledgeWebSync(ctx, w.Queries, args)
	if err != nil {
		return err
	}
	log.Printf("[SyncKnowledgeWeb] knowledge_id=%s enqueued=%d tombstoned=%d requeued=%v",
		args.KnowledgeID, res.Enqueued, res.Tombstoned, res.Requeued)
	return nil
}
