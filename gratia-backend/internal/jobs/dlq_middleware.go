package jobs

import (
	"context"
	"errors"
	"log"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/webhooks"

	"github.com/jackc/pgx/v5/pgtype"
)

// DLQMiddleware records exhausted jobs in gratia.failed_jobs.
//
// It only writes to the DLQ when the worker returned an error AND the job
// has consumed all its attempts. Transient failures (attempts < max) are
// left to the runner's retry loop. The DLQ insert is best-effort: if the
// DB write itself fails we log and keep returning the original error so
// the runner can fail the job in background_jobs.
type DLQMiddleware struct {
	Queries *db.Queries
}

func (m *DLQMiddleware) Wrap(worker func(ctx context.Context, job *Job) error) func(ctx context.Context, job *Job) error {
	return func(ctx context.Context, job *Job) error {
		err := worker(ctx, job)
		// ErrPermanent fails immediately (no retry churn); still record DLQ.
		if err != nil && (job.Attempts >= job.MaxAttempts || errors.Is(err, ErrPermanent)) {
			errKind := classifyError(err)
			argsJSON := job.Args
			if len(argsJSON) == 0 {
				argsJSON = []byte("{}")
			}

			row, dbErr := m.Queries.InsertFailedJob(ctx, db.InsertFailedJobParams{
				JobKind:    job.Kind,
				JobArgs:    argsJSON,
				Attempts:   int32(job.Attempts),
				LastError:  err.Error(),
				ErrorKind:  pgtype.Text{String: errKind, Valid: errKind != ""},
				OriginalID: pgtype.Int8{Int64: job.ID, Valid: true},
			})
			if dbErr != nil {
				log.Printf("[DLQ] failed to record failed job: %v", dbErr)
			} else {
				webhooks.EmitBackgroundJobFailed(ctx, job.ID, job.Kind, err.Error(), errKind, job.Attempts, row.ID)
				alerts.MaybeBackgroundJobFailed(ctx, m.Queries, job.ID, job.Kind, err.Error(), job.Attempts)
			}
		}
		return err
	}
}
