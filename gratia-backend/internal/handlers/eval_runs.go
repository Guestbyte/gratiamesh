package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/httpx"
	"gratia/internal/jobs"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type evalRunResponse struct {
	ID               string          `json:"id"`
	SuiteID          string          `json:"suite_id"`
	Status           string          `json:"status"`
	DatasetVersionID string          `json:"dataset_version_id"`
	TargetSnapshot   json.RawMessage `json:"target_snapshot"`
	BaselineRunID    string          `json:"baseline_run_id,omitempty"`
	TriggeredBy      string          `json:"triggered_by"`
	Summary          json.RawMessage `json:"summary,omitempty"`
	Comparison       json.RawMessage `json:"comparison,omitempty"`
	TotalTokens      int32           `json:"total_tokens"`
	TotalCostUSD     string          `json:"total_cost_usd"`
	ErrorMessage     string          `json:"error_message,omitempty"`
	JobID            *int64          `json:"job_id,omitempty"`
	StartedAt        string          `json:"started_at,omitempty"`
	FinishedAt       string          `json:"finished_at,omitempty"`
	CreatedBy        string          `json:"created_by,omitempty"`
	RunAsUserID      string          `json:"run_as_user_id,omitempty"`
	CreatedAt        string          `json:"created_at"`
}

type evalRunResultResponse struct {
	ID          string          `json:"id"`
	RunID       string          `json:"run_id"`
	RowID       string          `json:"row_id"`
	Response    json.RawMessage `json:"response,omitempty"`
	JudgeScores json.RawMessage `json:"judge_scores"`
	Passed      bool            `json:"passed"`
	LatencyMs   *int32          `json:"latency_ms,omitempty"`
	Tokens      int32           `json:"tokens"`
	CostUSD     string          `json:"cost_usd"`
	Error       string          `json:"error,omitempty"`
	CreatedAt   string          `json:"created_at"`
}

func evalRunToResponse(row db.GratiaEvalRun) evalRunResponse {
	out := evalRunResponse{
		ID:               row.ID.String(),
		SuiteID:          row.SuiteID.String(),
		Status:           row.Status,
		DatasetVersionID: row.DatasetVersionID.String(),
		TargetSnapshot:   json.RawMessage(row.TargetSnapshot),
		TriggeredBy:      row.TriggeredBy,
		TotalTokens:      row.TotalTokens,
		TotalCostUSD:     numericString(row.TotalCostUsd),
		CreatedAt:        row.CreatedAt.Time.UTC().Format(timeRFC3339),
	}
	if len(out.TargetSnapshot) == 0 {
		out.TargetSnapshot = json.RawMessage(`{}`)
	}
	if len(row.Summary) > 0 {
		out.Summary = json.RawMessage(row.Summary)
	}
	if len(row.Comparison) > 0 {
		out.Comparison = json.RawMessage(row.Comparison)
	}
	if row.BaselineRunID.Valid {
		out.BaselineRunID = row.BaselineRunID.UUID.String()
	}
	if row.ErrorMessage.Valid {
		out.ErrorMessage = row.ErrorMessage.String
	}
	if row.JobID.Valid {
		v := row.JobID.Int64
		out.JobID = &v
	}
	if row.StartedAt.Valid {
		out.StartedAt = row.StartedAt.Time.UTC().Format(timeRFC3339)
	}
	if row.FinishedAt.Valid {
		out.FinishedAt = row.FinishedAt.Time.UTC().Format(timeRFC3339)
	}
	if row.CreatedBy.Valid {
		out.CreatedBy = row.CreatedBy.UUID.String()
	}
	if row.RunAsUserID.Valid {
		out.RunAsUserID = row.RunAsUserID.UUID.String()
	}
	return out
}

func evalRunResultToResponse(row db.GratiaEvalRunResult) evalRunResultResponse {
	out := evalRunResultResponse{
		ID:          row.ID.String(),
		RunID:       row.RunID.String(),
		RowID:       row.RowID.String(),
		JudgeScores: json.RawMessage(row.JudgeScores),
		Passed:      row.Passed,
		Tokens:      row.Tokens,
		CostUSD:     numericString(row.CostUsd),
		CreatedAt:   row.CreatedAt.Time.UTC().Format(timeRFC3339),
	}
	if len(row.Response) > 0 {
		out.Response = json.RawMessage(row.Response)
	}
	if len(out.JudgeScores) == 0 {
		out.JudgeScores = json.RawMessage(`[]`)
	}
	if row.LatencyMs.Valid {
		v := row.LatencyMs.Int32
		out.LatencyMs = &v
	}
	if row.Error.Valid {
		out.Error = row.Error.String
	}
	return out
}

func numericString(n pgtype.Numeric) string {
	if !n.Valid {
		return "0"
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return "0"
	}
	return strconv.FormatFloat(f.Float64, 'f', -1, 64)
}

// StartEvalSuiteRun POST /api/v1/eval/suites/{id}/run
func StartEvalSuiteRun(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	user, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}
	suiteID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid suite id")
		return
	}
	suite, err := queries.GetEvalSuiteByID(r.Context(), suiteID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "suite not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get suite failed")
		return
	}
	versionID, err := resolveEffectiveDatasetVersion(r.Context(), queries, suite)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "cannot resolve dataset version")
		return
	}
	if _, err := queries.GetEvalDatasetVersionByID(r.Context(), versionID); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "dataset version not found")
		return
	}

	var snapshot []byte
	if suite.TargetKind == eval.TargetKindAgent && suite.TargetAgentID.Valid {
		agent, aerr := queries.GetAgentByID(r.Context(), suite.TargetAgentID.UUID)
		if aerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "target agent not found")
			return
		}
		agent, aerr = eval.ApplyTargetOverrides(agent, suite.TargetOverrides)
		if aerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, aerr.Error())
			return
		}
		snapshot = eval.AttachRunMetadata(eval.BuildTargetSnapshot(agent), suite)
	} else if suite.TargetKind == eval.TargetKindLLM {
		_, llm, ov, lerr := eval.ResolveTargetLLM(r.Context(), queries, suite)
		if lerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, lerr.Error())
			return
		}
		snapshot = eval.AttachRunMetadata(eval.BuildLLMTargetSnapshot(llm, ov), suite)
	} else {
		httpx.WriteError(w, http.StatusBadRequest, "unsupported target_kind")
		return
	}

	var runAsUserID uuid.NullUUID
	if r.Body != nil {
		var body struct {
			RunAsUserID string `json:"run_as_user_id"`
		}
		if derr := json.NewDecoder(r.Body).Decode(&body); derr != nil && !errors.Is(derr, io.EOF) {
			httpx.WriteError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		if raw := strings.TrimSpace(body.RunAsUserID); raw != "" {
			uid, perr := uuid.Parse(raw)
			if perr != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid run_as_user_id")
				return
			}
			if _, uerr := queries.GetUserByID(r.Context(), uid); uerr != nil {
				httpx.WriteError(w, http.StatusBadRequest, "run_as_user_id not found")
				return
			}
			runAsUserID = uuid.NullUUID{UUID: uid, Valid: true}
		}
	}

	run, err := queries.CreateEvalRun(r.Context(), db.CreateEvalRunParams{
		SuiteID:          suite.ID,
		DatasetVersionID: versionID,
		TriggeredBy:      "manual",
		CreatedBy:        uuid.NullUUID{UUID: user.ID, Valid: true},
		TargetSnapshot:   snapshot,
		RunAsUserID:      runAsUserID,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "create run failed")
		return
	}

	if err := jobs.EnqueueEvalRun(r.Context(), queries, run.ID); err != nil {
		_, _ = queries.UpdateEvalRunFinished(r.Context(), db.UpdateEvalRunFinishedParams{
			ID:           run.ID,
			Status:       "failed",
			TotalTokens:  0,
			TotalCostUsd: pgtype.Numeric{},
			ErrorMessage: pgtype.Text{String: "enqueue failed: " + err.Error(), Valid: true},
		})
		alerts.MaybeEvalRunFailed(r.Context(), queries, run.ID, suite.ID, "enqueue failed: "+err.Error())
		httpx.WriteError(w, http.StatusInternalServerError, "could not enqueue eval run")
		return
	}
	run, _ = queries.GetEvalRunByID(r.Context(), run.ID)
	httpx.WriteJSON(w, http.StatusAccepted, evalRunToResponse(run))
}

// ListEvalRuns GET /api/v1/eval/runs
func ListEvalRuns(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	limit, offset := parseLimitOffset(r, 50, 0)
	params := db.ListEvalRunsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	}
	if sid := strings.TrimSpace(r.URL.Query().Get("suite_id")); sid != "" {
		id, err := uuid.Parse(sid)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid suite_id")
			return
		}
		params.SuiteID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		params.Status = pgtype.Text{String: st, Valid: true}
	}
	rows, err := queries.ListEvalRuns(r.Context(), params)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list runs failed")
		return
	}
	total, err := queries.CountEvalRuns(r.Context(), db.CountEvalRunsParams{
		SuiteID: params.SuiteID,
		Status:  params.Status,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "count runs failed")
		return
	}
	items := make([]evalRunResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, evalRunToResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetEvalRun GET /api/v1/eval/runs/{id}
func GetEvalRun(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	row, err := queries.GetEvalRunByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "run not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get run failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, evalRunToResponse(row))
}

// ListEvalRunResults GET /api/v1/eval/runs/{id}/results
func ListEvalRunResults(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	if _, err := queries.GetEvalRunByID(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "run not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get run failed")
		return
	}
	limit, offset := parseLimitOffset(r, 100, 0)
	rows, err := queries.ListEvalRunResults(r.Context(), db.ListEvalRunResultsParams{
		RunID:  id,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list results failed")
		return
	}
	total, err := queries.CountEvalRunResults(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "count results failed")
		return
	}
	items := make([]evalRunResultResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, evalRunResultToResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetEvalRunProgress GET /api/v1/eval/runs/{id}/progress
func GetEvalRunProgress(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	run, err := queries.GetEvalRunByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "run not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get run failed")
		return
	}
	version, err := queries.GetEvalDatasetVersionByID(r.Context(), run.DatasetVersionID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "get dataset version failed")
		return
	}
	resultsCount, err := queries.CountEvalRunResults(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "count results failed")
		return
	}
	passedCount, err := queries.CountEvalRunResultsPassed(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "count passed failed")
		return
	}
	failedCount := resultsCount - passedCount
	var summary json.RawMessage
	if len(run.Summary) > 0 {
		summary = json.RawMessage(run.Summary)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"run_id":            run.ID.String(),
		"status":            run.Status,
		"results_count":     resultsCount,
		"passed_count":      passedCount,
		"failed_count":      failedCount,
		"dataset_row_count": version.RowCount,
		"summary":           summary,
	})
}

// CancelEvalRun POST /api/v1/eval/runs/{id}/cancel
func CancelEvalRun(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	run, err := eval.CancelRun(r.Context(), queries, id)
	if err != nil {
		if errors.Is(err, eval.ErrRunNotCancellable) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "run not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "cancel failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, evalRunToResponse(run))
}
