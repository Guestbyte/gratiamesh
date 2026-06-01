package jobs

import (
	"context"
	"encoding/json"
	"log"
	"runtime/debug"
	"time"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
	"gratia/internal/llmgateway"
	"gratia/internal/observability"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Runner polls gratia.background_jobs and executes workers.
type Runner struct {
	Queries *db.Queries
	Gateway llmgateway.Gateway
	Stop    chan struct{}
}

func StartRunner(ctx context.Context, queries *db.Queries, gateway llmgateway.Gateway) *Runner {
	r := &Runner{
		Queries: queries,
		Gateway: gateway,
		Stop:    make(chan struct{}),
	}
	go r.loop(ctx)
	return r
}

func (r *Runner) loop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	reconcileTicker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	defer reconcileTicker.Stop()
	_ = observability.RunScheduledTask(ctx, "reconcile_stale_indexes", func(ctx context.Context) error {
		knowledgesvc.ReconcileAllStaleIndexes(ctx, r.Queries)
		return nil
	})
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.Stop:
			return
		case <-reconcileTicker.C:
			_ = observability.RunScheduledTask(ctx, "reconcile_stale_indexes", func(ctx context.Context) error {
				knowledgesvc.ReconcileAllStaleIndexes(ctx, r.Queries)
				return nil
			})
		case <-ticker.C:
			r.processOne(ctx)
		}
	}
}

func (r *Runner) processOne(ctx context.Context) {
	job, err := r.Queries.ClaimNextBackgroundJob(ctx)
	if err != nil {
		if err == pgx.ErrNoRows {
			return
		}
		return
	}

	j := &Job{
		ID:          job.ID,
		Args:        job.Args,
		Attempts:    int(job.Attempts),
		MaxAttempts: int(job.MaxAttempts),
		Kind:        job.Kind,
	}

	dlq := &DLQMiddleware{Queries: r.Queries}
	var worker func(context.Context, *Job) error

	switch job.Kind {
	case KindIngestKnowledge:
		worker = (&IngestKnowledgeWorker{Queries: r.Queries}).Work
	case KindIngestKnowledgeDocument:
		worker = (&IngestKnowledgeDocumentWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeS3:
		worker = (&SyncKnowledgeS3Worker{Queries: r.Queries}).Work
	case KindSyncKnowledgeDrive:
		worker = (&SyncKnowledgeDriveWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeGit:
		worker = (&SyncKnowledgeGitWorker{Queries: r.Queries}).Work
	case KindSyncKnowledgeWeb:
		worker = (&SyncKnowledgeWebWorker{Queries: r.Queries}).Work
	case KindReconcileBifrost:
		worker = (&ReconcileBifrostWorker{Queries: r.Queries, Gateway: r.Gateway}).Work
	case KindReindexEmbeddings:
		worker = (&ReindexEmbeddingsWorker{Queries: r.Queries, Gateway: r.Gateway}).Work
	default:
		_ = r.Queries.FailBackgroundJob(ctx, db.FailBackgroundJobParams{
			ID:        job.ID,
			LastError: pgtype.Text{String: "unknown job kind: " + job.Kind, Valid: true},
		})
		return
	}

	err = observability.RunBackgroundJob(ctx, job.Kind, job.ID, func(ctx context.Context) error {
		return dlq.Wrap(worker)(ctx, j)
	})
	if err != nil {
		_ = r.Queries.FailBackgroundJob(ctx, db.FailBackgroundJobParams{
			ID:        job.ID,
			LastError: pgtype.Text{String: err.Error(), Valid: true},
		})
		return
	}
	_ = r.Queries.CompleteBackgroundJob(ctx, job.ID)
}

// Enqueue is a helper to insert a background job.
func Enqueue(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32) error {
	return EnqueueAt(ctx, q, kind, args, maxAttempts, time.Time{})
}

// EnqueueAt schedules a job at a specific time (zero = now).
func EnqueueAt(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32, at time.Time) error {
	b, err := json.Marshal(args)
	if err != nil {
		return err
	}
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	sched := pgtype.Timestamptz{Valid: false}
	if !at.IsZero() {
		sched = pgtype.Timestamptz{Time: at.UTC(), Valid: true}
	}
	_, err = q.EnqueueBackgroundJob(ctx, db.EnqueueBackgroundJobParams{
		Kind:        kind,
		Args:        b,
		MaxAttempts: maxAttempts,
		ScheduledAt: sched,
	})
	return err
}

// ScheduleReconcileEvery starts periodic Bifrost reconcile jobs.
func ScheduleReconcileEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleReconcileEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "reconcile_bifrost", func(ctx context.Context) error {
					return Enqueue(ctx, q, KindReconcileBifrost, map[string]string{}, 2)
				})
			}
		}
	}()
}
