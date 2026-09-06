package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
	"gratia/internal/metrics"
)

// SyncKnowledgeRSSWorker executes RSS feed sync jobs.
type SyncKnowledgeRSSWorker struct {
	Queries *db.Queries
}

func (w *SyncKnowledgeRSSWorker) Work(ctx context.Context, job *Job) error {
	var args knowledgesvc.SyncRSSJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	trigger := strings.TrimSpace(args.Trigger)
	if trigger == "" {
		trigger = knowledgesvc.IndexTriggerManualSync
	}

	res, err := knowledgesvc.SyncFromRSS(ctx, w.Queries, args.KnowledgeID, trigger)
	if err != nil {
		if errors.Is(err, knowledgesvc.ErrIndexInProgress) {
			return err // retryable
		}
		log.Printf("[SyncKnowledgeRSS] knowledge_id=%s error: %v", args.KnowledgeID, err)
		return err
	}

	log.Printf("[SyncKnowledgeRSS] knowledge_id=%s entries_discovered=%d entries_new=%d errors=%d",
		args.KnowledgeID, res.EntriesDiscovered, res.EntriesNew, len(res.Errors))
	metrics.AddSyncResult("rss", res.EntriesNew, 0)
	return nil
}
