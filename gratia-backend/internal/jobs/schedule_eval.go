package jobs

import (
	"context"
	"errors"
	"log"
	"runtime/debug"
	"time"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/jobcontrol"
	"gratia/internal/knowledgesvc"
	"gratia/internal/observability"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ScheduleEvalSuitesEvery ticks due eval suites and enqueues EvalRunJob.
func ScheduleEvalSuitesEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleEvalSuitesEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "eval_suite_schedules", func(ctx context.Context) error {
					tickEvalSuiteSchedules(ctx, q)
					return nil
				})
			}
		}
	}()
}

func tickEvalSuiteSchedules(ctx context.Context, q *db.Queries) {
	paused, err := jobcontrol.IsKindPaused(ctx, q, KindEvalRun)
	if err != nil {
		log.Printf("[ScheduleEvalSuitesEvery] pause check: %v", err)
		return
	}
	if paused {
		return
	}
	rows, err := q.ListDueEvalSuites(ctx, 16)
	if err != nil {
		log.Printf("[ScheduleEvalSuitesEvery] list: %v", err)
		return
	}
	for _, suite := range rows {
		if err := enqueueScheduledEvalSuite(ctx, q, suite); err != nil {
			log.Printf("[ScheduleEvalSuitesEvery] suite %s: %v", suite.ID, err)
			preset := ""
			if suite.ScheduleCron.Valid {
				preset = suite.ScheduleCron.String
			}
			next := knowledgesvc.ComputeNextSyncAt(preset)
			_, _ = q.UpdateEvalSuiteNextRun(ctx, db.UpdateEvalSuiteNextRunParams{
				ID:        suite.ID,
				NextRunAt: next,
			})
		}
	}
}

func enqueueScheduledEvalSuite(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite) error {
	versionID, err := resolveSuiteDatasetVersion(ctx, q, suite)
	if err != nil {
		return err
	}
	var snapshot []byte
	if suite.TargetKind == eval.TargetKindAgent && suite.TargetAgentID.Valid {
		agent, aerr := q.GetAgentByID(ctx, suite.TargetAgentID.UUID)
		if aerr != nil {
			return aerr
		}
		snapshot = eval.BuildTargetSnapshot(agent)
	} else {
		snapshot = []byte(`{"target_kind":"llm"}`)
	}

	run, err := q.CreateEvalRun(ctx, db.CreateEvalRunParams{
		SuiteID:          suite.ID,
		DatasetVersionID: versionID,
		TriggeredBy:      "schedule",
		CreatedBy:        uuid.NullUUID{UUID: suite.CreatedBy, Valid: true},
		TargetSnapshot:   snapshot,
	})
	if err != nil {
		return err
	}
	if err := Enqueue(ctx, q, KindEvalRun, EvalRunJobArgs{RunID: run.ID.String()}, 3); err != nil {
		if errors.Is(err, jobcontrol.ErrKindPaused) {
			return nil
		}
		return err
	}
	preset := ""
	if suite.ScheduleCron.Valid {
		preset = suite.ScheduleCron.String
	}
	next := knowledgesvc.ComputeNextSyncAt(preset)
	_, err = q.UpdateEvalSuiteNextRun(ctx, db.UpdateEvalSuiteNextRunParams{
		ID:        suite.ID,
		NextRunAt: next,
	})
	return err
}

func resolveSuiteDatasetVersion(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite) (uuid.UUID, error) {
	if !suite.UseLatestDatasetVersion {
		return suite.PinnedDatasetVersionID, nil
	}
	id, err := q.LatestEvalDatasetVersionID(ctx, suite.DatasetID)
	if err != nil {
		return suite.PinnedDatasetVersionID, err
	}
	return id, nil
}

// ApplyEvalSuiteSchedule sets enabled + preset and computes next_run_at.
func ApplyEvalSuiteSchedule(ctx context.Context, q *db.Queries, suiteID uuid.UUID, enabled bool, preset string) (db.GratiaEvalSuite, error) {
	preset, err := eval.NormalizeSchedulePreset(preset)
	if err != nil {
		return db.GratiaEvalSuite{}, err
	}
	if enabled && preset == "" {
		return db.GratiaEvalSuite{}, errors.New("schedule_cron required when enabling")
	}
	var next pgtype.Timestamptz
	cron := pgtype.Text{}
	if enabled {
		cron = pgtype.Text{String: preset, Valid: true}
		next = knowledgesvc.ComputeNextSyncAt(preset)
	}
	return q.UpdateEvalSuiteSchedule(ctx, db.UpdateEvalSuiteScheduleParams{
		ID:              suiteID,
		ScheduleCron:    cron,
		ScheduleEnabled: enabled,
		NextRunAt:       next,
	})
}
