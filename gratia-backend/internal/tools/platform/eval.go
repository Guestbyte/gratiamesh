package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("eval.datasets.list", actionListEvalDatasets)
	register("eval.datasets.get", actionGetEvalDataset)
	register("eval.datasets.rows.list", actionListEvalDatasetRows)
	register("eval.suites.list", actionListEvalSuites)
	register("eval.suites.get", actionGetEvalSuite)
	register("eval.runs.list", actionListEvalRuns)
	register("eval.runs.get", actionGetEvalRun)
	register("eval.runs.results.list", actionListEvalRunResults)
}

func actionListEvalDatasets(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	limit := clampLimit(params.Limit)
	offset := int32(0)
	if params.Offset > 0 {
		offset = int32(params.Offset)
	}
	rows, err := queries.ListEvalDatasets(ctx, db.ListEvalDatasetsParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return "", err
	}
	total, _ := queries.CountEvalDatasets(ctx)
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		item := map[string]any{
			"id":         r.ID.String(),
			"name":       r.Name,
			"created_at": r.CreatedAt.Time.UTC().Format(timeRFC3339),
			"updated_at": r.UpdatedAt.Time.UTC().Format(timeRFC3339),
		}
		if r.Description != "" {
			item["description"] = r.Description
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]any{"count": len(items), "total": total, "datasets": items})
}

func actionGetEvalDataset(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	ds, err := resolveEvalDataset(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	versions, err := queries.ListEvalDatasetVersions(ctx, ds.ID)
	if err != nil {
		return "", err
	}
	verItems := make([]map[string]any, 0, len(versions))
	for _, v := range versions {
		verItems = append(verItems, map[string]any{
			"id":           v.ID.String(),
			"version":      v.Version,
			"stage":        v.Stage,
			"tag":          textOrEmpty(v.Tag),
			"row_count":    v.RowCount,
			"published_at": v.PublishedAt.Time.UTC().Format(timeRFC3339),
		})
	}
	out := map[string]any{
		"id":         ds.ID.String(),
		"name":       ds.Name,
		"created_at": ds.CreatedAt.Time.UTC().Format(timeRFC3339),
		"updated_at": ds.UpdatedAt.Time.UTC().Format(timeRFC3339),
		"versions":   verItems,
	}
	if ds.Description != "" {
		out["description"] = ds.Description
	}
	return encodeJSON(out)
}

func actionListEvalDatasetRows(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		DatasetID string `json:"dataset_id"`
		VersionID string `json:"version_id"`
		Limit     int    `json:"limit"`
		Offset    int    `json:"offset"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	versionID, err := resolveEvalDatasetVersionID(ctx, queries, params.DatasetID, params.VersionID)
	if err != nil {
		return "", err
	}
	limit := clampLimit(params.Limit)
	offset := int32(0)
	if params.Offset > 0 {
		offset = int32(params.Offset)
	}
	rows, err := queries.ListEvalDatasetRows(ctx, db.ListEvalDatasetRowsParams{
		DatasetVersionID: versionID,
		Limit:            limit,
		Offset:           offset,
	})
	if err != nil {
		return "", err
	}
	total, _ := queries.CountEvalDatasetRows(ctx, versionID)
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]any{
			"id":       r.ID.String(),
			"position": r.Position,
			"input":    rawOrEmpty(r.Input),
			"expected": rawOrEmpty(r.Expected),
			"metadata": rawOrEmpty(r.Metadata),
		})
	}
	return encodeJSON(map[string]any{
		"count":              len(items),
		"total":              total,
		"dataset_version_id": versionID.String(),
		"rows":               items,
	})
}

func actionListEvalSuites(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	limit := clampLimit(params.Limit)
	offset := int32(0)
	if params.Offset > 0 {
		offset = int32(params.Offset)
	}
	rows, err := queries.ListEvalSuites(ctx, db.ListEvalSuitesParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return "", err
	}
	total, _ := queries.CountEvalSuites(ctx)
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		item := map[string]any{
			"id":                         r.ID.String(),
			"name":                       r.Name,
			"dataset_id":                 r.DatasetID.String(),
			"pinned_dataset_version_id":  r.PinnedDatasetVersionID.String(),
			"target_kind":                r.TargetKind,
			"use_latest_dataset_version": r.UseLatestDatasetVersion,
			"schedule_enabled":           r.ScheduleEnabled,
			"compare_baseline":           r.CompareBaseline,
			"created_at":                 r.CreatedAt.Time.UTC().Format(timeRFC3339),
		}
		if r.Description != "" {
			item["description"] = r.Description
		}
		if r.TargetAgentID.Valid {
			item["target_agent_id"] = r.TargetAgentID.UUID.String()
		}
		if r.ScheduleCron.Valid {
			item["schedule_preset"] = r.ScheduleCron.String
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]any{"count": len(items), "total": total, "suites": items})
}

func actionGetEvalSuite(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	suite, err := resolveEvalSuite(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	out := map[string]any{
		"id":                         suite.ID.String(),
		"name":                       suite.Name,
		"dataset_id":                 suite.DatasetID.String(),
		"pinned_dataset_version_id":  suite.PinnedDatasetVersionID.String(),
		"target_kind":                suite.TargetKind,
		"use_latest_dataset_version": suite.UseLatestDatasetVersion,
		"judges":                     rawOrEmpty(suite.Judges),
		"budgets":                    rawOrEmpty(suite.Budgets),
		"thresholds":                 rawOrEmpty(suite.Thresholds),
		"compare_baseline":           suite.CompareBaseline,
		"schedule_enabled":           suite.ScheduleEnabled,
		"created_at":                 suite.CreatedAt.Time.UTC().Format(timeRFC3339),
		"updated_at":                 suite.UpdatedAt.Time.UTC().Format(timeRFC3339),
	}
	if suite.Description != "" {
		out["description"] = suite.Description
	}
	if suite.TargetAgentID.Valid {
		out["target_agent_id"] = suite.TargetAgentID.UUID.String()
	}
	if suite.TargetLLMID.Valid {
		out["target_llm_id"] = suite.TargetLLMID.UUID.String()
	}
	if suite.JudgeLLMID.Valid {
		out["judge_llm_id"] = suite.JudgeLLMID.UUID.String()
	}
	if suite.ScheduleCron.Valid {
		out["schedule_preset"] = suite.ScheduleCron.String
	}
	if suite.NextRunAt.Valid {
		out["next_run_at"] = suite.NextRunAt.Time.UTC().Format(timeRFC3339)
	}
	if latest, err := queries.GetLatestCompletedEvalRunForSuite(ctx, suite.ID); err == nil {
		out["latest_completed_run"] = map[string]any{
			"id":             latest.ID.String(),
			"status":         latest.Status,
			"summary":        rawOrEmpty(latest.Summary),
			"comparison":     rawOrEmpty(latest.Comparison),
			"total_tokens":   latest.TotalTokens,
			"total_cost_usd": numericString(latest.TotalCostUsd),
			"finished_at":    timeOrEmpty(latest.FinishedAt),
		}
	}
	return encodeJSON(out)
}

func actionListEvalRuns(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		SuiteID string `json:"suite_id"`
		Status  string `json:"status"`
		Limit   int    `json:"limit"`
		Offset  int    `json:"offset"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	limit := clampLimit(params.Limit)
	offset := int32(0)
	if params.Offset > 0 {
		offset = int32(params.Offset)
	}
	q := db.ListEvalRunsParams{Limit: limit, Offset: offset}
	if sid := strings.TrimSpace(params.SuiteID); sid != "" {
		id, err := uuid.Parse(sid)
		if err != nil {
			return "", fmt.Errorf("invalid suite_id")
		}
		q.SuiteID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if st := strings.TrimSpace(params.Status); st != "" && !strings.EqualFold(st, "all") {
		q.Status = pgtype.Text{String: st, Valid: true}
	}
	rows, err := queries.ListEvalRuns(ctx, q)
	if err != nil {
		return "", err
	}
	total, _ := queries.CountEvalRuns(ctx, db.CountEvalRunsParams{
		SuiteID: q.SuiteID,
		Status:  q.Status,
	})
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		items = append(items, slimEvalRun(r))
	}
	return encodeJSON(map[string]any{"count": len(items), "total": total, "runs": items})
}

func actionGetEvalRun(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required (uuid)")
	}
	row, err := queries.GetEvalRunByID(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("eval run not found")
		}
		return "", err
	}
	return encodeJSON(fullEvalRun(row))
}

func actionListEvalRunResults(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		RunID      string `json:"run_id"`
		Limit      int    `json:"limit"`
		Offset     int    `json:"offset"`
		FailedOnly bool   `json:"failed_only"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	runID, err := uuid.Parse(strings.TrimSpace(params.RunID))
	if err != nil {
		return "", fmt.Errorf("run_id required (uuid)")
	}
	if _, err := queries.GetEvalRunByID(ctx, runID); err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("eval run not found")
		}
		return "", err
	}
	limit := clampLimit(params.Limit)
	offset := int32(0)
	if params.Offset > 0 {
		offset = int32(params.Offset)
	}
	rows, err := queries.ListEvalRunResults(ctx, db.ListEvalRunResultsParams{
		RunID:  runID,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return "", err
	}
	total, _ := queries.CountEvalRunResults(ctx, runID)
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if params.FailedOnly && r.Passed {
			continue
		}
		item := map[string]any{
			"id":           r.ID.String(),
			"row_id":       r.RowID.String(),
			"passed":       r.Passed,
			"tokens":       r.Tokens,
			"cost_usd":     numericString(r.CostUsd),
			"judge_scores": rawOrEmpty(r.JudgeScores),
			"response":     rawOrEmpty(r.Response),
			"created_at":   r.CreatedAt.Time.UTC().Format(timeRFC3339),
		}
		if r.LatencyMs.Valid {
			item["latency_ms"] = r.LatencyMs.Int32
		}
		if r.Error.Valid {
			item["error"] = r.Error.String
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]any{
		"count":   len(items),
		"total":   total,
		"run_id":  runID.String(),
		"results": items,
	})
}

func resolveEvalDataset(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaEvalDataset, error) {
	if strings.TrimSpace(id) != "" {
		uid, err := uuid.Parse(strings.TrimSpace(id))
		if err != nil {
			return db.GratiaEvalDataset{}, fmt.Errorf("invalid id")
		}
		ds, err := queries.GetEvalDatasetByID(ctx, uid)
		if err != nil {
			if err == pgx.ErrNoRows {
				return db.GratiaEvalDataset{}, fmt.Errorf("eval dataset not found")
			}
			return db.GratiaEvalDataset{}, err
		}
		return ds, nil
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaEvalDataset{}, fmt.Errorf("id or name required")
	}
	ds, err := queries.GetEvalDatasetByName(ctx, n)
	if err != nil {
		if err == pgx.ErrNoRows {
			return db.GratiaEvalDataset{}, fmt.Errorf("eval dataset not found")
		}
		return db.GratiaEvalDataset{}, err
	}
	return ds, nil
}

func resolveEvalSuite(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaEvalSuite, error) {
	if strings.TrimSpace(id) != "" {
		uid, err := uuid.Parse(strings.TrimSpace(id))
		if err != nil {
			return db.GratiaEvalSuite{}, fmt.Errorf("invalid id")
		}
		s, err := queries.GetEvalSuiteByID(ctx, uid)
		if err != nil {
			if err == pgx.ErrNoRows {
				return db.GratiaEvalSuite{}, fmt.Errorf("eval suite not found")
			}
			return db.GratiaEvalSuite{}, err
		}
		return s, nil
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaEvalSuite{}, fmt.Errorf("id or name required")
	}
	s, err := queries.GetEvalSuiteByName(ctx, n)
	if err != nil {
		if err == pgx.ErrNoRows {
			return db.GratiaEvalSuite{}, fmt.Errorf("eval suite not found")
		}
		return db.GratiaEvalSuite{}, err
	}
	return s, nil
}

func resolveEvalDatasetVersionID(ctx context.Context, queries *db.Queries, datasetID, versionID string) (uuid.UUID, error) {
	if strings.TrimSpace(versionID) != "" {
		vid, err := uuid.Parse(strings.TrimSpace(versionID))
		if err != nil {
			return uuid.Nil, fmt.Errorf("invalid version_id")
		}
		ver, err := queries.GetEvalDatasetVersionByID(ctx, vid)
		if err != nil {
			if err == pgx.ErrNoRows {
				return uuid.Nil, fmt.Errorf("dataset version not found")
			}
			return uuid.Nil, err
		}
		if did := strings.TrimSpace(datasetID); did != "" {
			dsUUID, err := uuid.Parse(did)
			if err != nil {
				return uuid.Nil, fmt.Errorf("invalid dataset_id")
			}
			if ver.DatasetID != dsUUID {
				return uuid.Nil, fmt.Errorf("version does not belong to dataset")
			}
		}
		return ver.ID, nil
	}
	ds, err := resolveEvalDataset(ctx, queries, datasetID, "")
	if err != nil {
		return uuid.Nil, fmt.Errorf("version_id or dataset_id required: %w", err)
	}
	latest, err := queries.LatestEvalDatasetVersionID(ctx, ds.ID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return uuid.Nil, fmt.Errorf("dataset has no versions")
		}
		return uuid.Nil, err
	}
	return latest, nil
}

func slimEvalRun(r db.GratiaEvalRun) map[string]any {
	out := map[string]any{
		"id":                 r.ID.String(),
		"suite_id":           r.SuiteID.String(),
		"status":             r.Status,
		"dataset_version_id": r.DatasetVersionID.String(),
		"triggered_by":       r.TriggeredBy,
		"summary":            rawOrEmpty(r.Summary),
		"comparison":         rawOrEmpty(r.Comparison),
		"total_tokens":       r.TotalTokens,
		"total_cost_usd":     numericString(r.TotalCostUsd),
		"created_at":         r.CreatedAt.Time.UTC().Format(timeRFC3339),
	}
	if r.BaselineRunID.Valid {
		out["baseline_run_id"] = r.BaselineRunID.UUID.String()
	}
	if r.FinishedAt.Valid {
		out["finished_at"] = r.FinishedAt.Time.UTC().Format(timeRFC3339)
	}
	if r.ErrorMessage.Valid {
		out["error_message"] = r.ErrorMessage.String
	}
	return out
}

func fullEvalRun(r db.GratiaEvalRun) map[string]any {
	out := slimEvalRun(r)
	out["target_snapshot"] = rawOrEmpty(r.TargetSnapshot)
	if r.StartedAt.Valid {
		out["started_at"] = r.StartedAt.Time.UTC().Format(timeRFC3339)
	}
	if r.JobID.Valid {
		out["job_id"] = r.JobID.Int64
	}
	return out
}

func rawOrEmpty(b []byte) any {
	if len(b) == 0 {
		return map[string]any{}
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return string(b)
	}
	return v
}

func textOrEmpty(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

func timeOrEmpty(t pgtype.Timestamptz) string {
	if t.Valid {
		return t.Time.UTC().Format(timeRFC3339)
	}
	return ""
}

func numericString(n pgtype.Numeric) string {
	if !n.Valid {
		return "0"
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		b, _ := n.MarshalJSON()
		return strings.Trim(string(b), `"`)
	}
	return fmt.Sprintf("%.6g", f.Float64)
}
