package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/jobqueue"
	"gratia/internal/rbac"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("eval.suites.run", actionStartEvalSuiteRun)
	register("eval.suites.schedule", actionScheduleEvalSuite)
	register("eval.runs.compare", actionCompareEvalRun)
	register("eval.runs.cancel", actionCancelEvalRun)
}

func actionStartEvalSuiteRun(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalManage); err != nil {
		return "", err
	}
	var params struct {
		Confirm bool   `json:"confirm"`
		ID      string `json:"id"`
		Name    string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "eval.suites.run"); err != nil {
		return "", err
	}
	suite, err := resolveEvalSuite(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	versionID, err := resolveSuiteDatasetVersion(ctx, queries, suite)
	if err != nil {
		return "", fmt.Errorf("cannot resolve dataset version: %w", err)
	}
	if _, err := queries.GetEvalDatasetVersionByID(ctx, versionID); err != nil {
		return "", fmt.Errorf("dataset version not found")
	}

	var snapshot []byte
	if suite.TargetKind == eval.TargetKindAgent && suite.TargetAgentID.Valid {
		agent, aerr := queries.GetAgentByID(ctx, suite.TargetAgentID.UUID)
		if aerr != nil {
			return "", fmt.Errorf("target agent not found")
		}
		agent, aerr = eval.ApplyTargetOverrides(agent, suite.TargetOverrides)
		if aerr != nil {
			return "", aerr
		}
		snapshot = eval.AttachRunMetadata(eval.BuildTargetSnapshot(agent), suite)
	} else if suite.TargetKind == eval.TargetKindLLM {
		_, llm, ov, lerr := eval.ResolveTargetLLM(ctx, queries, suite)
		if lerr != nil {
			return "", lerr
		}
		snapshot = eval.AttachRunMetadata(eval.BuildLLMTargetSnapshot(llm, ov), suite)
	} else {
		return "", fmt.Errorf("unsupported target_kind")
	}

	createdBy := uuid.NullUUID{}
	if uid, uerr := auth.CurrentUserID(ctx); uerr == nil {
		if id, perr := uuid.Parse(uid); perr == nil {
			createdBy = uuid.NullUUID{UUID: id, Valid: true}
		}
	}

	run, err := queries.CreateEvalRun(ctx, db.CreateEvalRunParams{
		SuiteID:          suite.ID,
		DatasetVersionID: versionID,
		TriggeredBy:      "manual",
		CreatedBy:        createdBy,
		TargetSnapshot:   snapshot,
	})
	if err != nil {
		return "", fmt.Errorf("create run: %w", err)
	}
	job, err := jobqueue.EnqueueReturning(ctx, queries, "EvalRunJob", map[string]string{
		"run_id": run.ID.String(),
	}, 3)
	if err != nil {
		_, _ = queries.UpdateEvalRunFinished(ctx, db.UpdateEvalRunFinishedParams{
			ID:           run.ID,
			Status:       "failed",
			TotalTokens:  0,
			TotalCostUsd: pgtype.Numeric{},
			ErrorMessage: pgtype.Text{String: "enqueue failed: " + err.Error(), Valid: true},
		})
		return "", fmt.Errorf("enqueue eval run: %w", err)
	}
	run, err = queries.AttachEvalRunJobID(ctx, db.AttachEvalRunJobIDParams{
		ID:    run.ID,
		JobID: pgtype.Int8{Int64: job.ID, Valid: true},
	})
	if err != nil {
		return "", fmt.Errorf("attach job id: %w", err)
	}
	return encodeJSON(fullEvalRun(run))
}

func actionScheduleEvalSuite(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalManage); err != nil {
		return "", err
	}
	var params struct {
		Confirm      bool   `json:"confirm"`
		ID           string `json:"id"`
		Name         string `json:"name"`
		Enabled      bool   `json:"enabled"`
		ScheduleCron string `json:"schedule_cron"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "eval.suites.schedule"); err != nil {
		return "", err
	}
	suite, err := resolveEvalSuite(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	row, err := eval.ApplySuiteSchedule(ctx, queries, suite.ID, params.Enabled, params.ScheduleCron)
	if err != nil {
		return "", err
	}
	out := map[string]any{
		"id":               row.ID.String(),
		"name":             row.Name,
		"schedule_enabled": row.ScheduleEnabled,
	}
	if row.ScheduleCron.Valid {
		out["schedule_cron"] = row.ScheduleCron.String
	}
	if row.NextRunAt.Valid {
		out["next_run_at"] = row.NextRunAt.Time.UTC().Format(timeRFC3339)
	}
	if eff, eerr := resolveSuiteDatasetVersion(ctx, queries, row); eerr == nil {
		out["effective_dataset_version_id"] = eff.String()
	}
	return encodeJSON(out)
}

func actionCompareEvalRun(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalManage); err != nil {
		return "", err
	}
	var params struct {
		Confirm       bool   `json:"confirm"`
		ID            string `json:"id"`
		BaselineRunID string `json:"baseline_run_id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "eval.runs.compare"); err != nil {
		return "", err
	}
	runID, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("invalid id")
	}
	baselineID, err := uuid.Parse(strings.TrimSpace(params.BaselineRunID))
	if err != nil {
		return "", fmt.Errorf("invalid baseline_run_id")
	}
	run, err := queries.GetEvalRunByID(ctx, runID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("run not found")
		}
		return "", err
	}
	baseline, err := queries.GetEvalRunByID(ctx, baselineID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("baseline run not found")
		}
		return "", err
	}
	if baseline.SuiteID != run.SuiteID {
		return "", fmt.Errorf("baseline must be same suite")
	}
	if baseline.DatasetVersionID != run.DatasetVersionID {
		return "", fmt.Errorf("baseline must share dataset_version_id")
	}
	suite, err := queries.GetEvalSuiteByID(ctx, run.SuiteID)
	if err != nil {
		return "", err
	}
	var th eval.ThresholdsSpec
	_ = json.Unmarshal(suite.Thresholds, &th)
	comp := eval.CompareSummaries(baseline.Summary, run.Summary, th)
	if diff, derr := eval.DiffRuns(ctx, queries, baseline.ID, run.ID, run.DatasetVersionID); derr == nil {
		eval.AttachCaseDiff(comp, diff)
	}
	compJSON, _ := json.Marshal(comp)
	updated, err := queries.UpdateEvalRunComparison(ctx, db.UpdateEvalRunComparisonParams{
		ID:            run.ID,
		Comparison:    compJSON,
		BaselineRunID: uuid.NullUUID{UUID: baseline.ID, Valid: true},
	})
	if err != nil {
		return "", fmt.Errorf("update comparison: %w", err)
	}
	return encodeJSON(fullEvalRun(updated))
}

func actionCancelEvalRun(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalManage); err != nil {
		return "", err
	}
	var params struct {
		Confirm bool   `json:"confirm"`
		ID      string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "eval.runs.cancel"); err != nil {
		return "", err
	}
	runID, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("invalid id")
	}
	run, err := eval.CancelRun(ctx, queries, runID)
	if err != nil {
		return "", err
	}
	return encodeJSON(fullEvalRun(run))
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
