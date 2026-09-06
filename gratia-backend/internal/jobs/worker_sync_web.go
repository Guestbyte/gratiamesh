package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
	"gratia/internal/metrics"
	"gratia/internal/observability"

	"go.opentelemetry.io/otel/attribute"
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
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	ctx, span := observability.StartSpan(ctx, "knowledgesvc.web_sync",
		attribute.String("langfuse.trace.name", "knowledge.web_sync"),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("job.kind", KindSyncKnowledgeWeb),
		attribute.Int64("job.id", job.ID),
		attribute.String("knowledge.id", args.KnowledgeID.String()),
		attribute.String("job.phase", phase),
	)
	defer span.End()

	start := time.Now()
	res, _, err := knowledgesvc.RunKnowledgeWebSync(ctx, w.Queries, args)
	if err != nil {
		return err
	}
	log.Printf("[SyncKnowledgeWeb] job_id=%d knowledge_id=%s phase=%s pages=%d frontier=%d enqueued_total=%d batch_enqueued=%d skipped=%d errors=%d tombstoned=%d pending_ingest=%d requeued=%v elapsed=%s",
		job.ID, args.KnowledgeID, res.Phase, res.PagesFetched, res.FrontierSize, res.EnqueuedTotal,
		res.Enqueued, res.Skipped, res.Errors, res.Tombstoned, res.PendingIngest, res.Requeued, time.Since(start).Round(time.Millisecond))
	metrics.AddSyncResult("web", res.Enqueued, res.Tombstoned)
	return nil
}
