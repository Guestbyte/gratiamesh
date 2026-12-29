package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/httpx"
	"gratia/internal/jobs"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type compareEvalRunRequest struct {
	BaselineRunID string `json:"baseline_run_id"`
}

type scheduleEvalSuiteRequest struct {
	Enabled      bool   `json:"enabled"`
	ScheduleCron string `json:"schedule_cron"`
}

// CompareEvalRun POST /api/v1/eval/runs/{id}/compare
func CompareEvalRun(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid run id")
		return
	}
	var req compareEvalRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	baselineID, err := uuid.Parse(req.BaselineRunID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid baseline_run_id")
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
	baseline, err := queries.GetEvalRunByID(r.Context(), baselineID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "baseline run not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get baseline failed")
		return
	}
	if baseline.SuiteID != run.SuiteID {
		httpx.WriteError(w, http.StatusBadRequest, "baseline must be same suite")
		return
	}
	if baseline.DatasetVersionID != run.DatasetVersionID {
		httpx.WriteError(w, http.StatusBadRequest, "baseline must share dataset_version_id")
		return
	}
	suite, err := queries.GetEvalSuiteByID(r.Context(), run.SuiteID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "get suite failed")
		return
	}
	var th eval.ThresholdsSpec
	_ = json.Unmarshal(suite.Thresholds, &th)
	comp := eval.CompareSummaries(baseline.Summary, run.Summary, th)
	if diff, derr := eval.DiffRuns(r.Context(), queries, baseline.ID, run.ID, run.DatasetVersionID); derr == nil {
		eval.AttachCaseDiff(comp, diff)
	}
	compJSON, _ := json.Marshal(comp)
	updated, err := queries.UpdateEvalRunComparison(r.Context(), db.UpdateEvalRunComparisonParams{
		ID:            run.ID,
		Comparison:    compJSON,
		BaselineRunID: uuid.NullUUID{UUID: baseline.ID, Valid: true},
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "update comparison failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, evalRunToResponse(updated))
}

// ScheduleEvalSuite POST /api/v1/eval/suites/{id}/schedule
func ScheduleEvalSuite(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid suite id")
		return
	}
	var req scheduleEvalSuiteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if _, err := queries.GetEvalSuiteByID(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "suite not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get suite failed")
		return
	}
	row, err := jobs.ApplyEvalSuiteSchedule(r.Context(), queries, id, req.Enabled, req.ScheduleCron)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	eff, _ := resolveEffectiveDatasetVersion(r.Context(), queries, row)
	httpx.WriteJSON(w, http.StatusOK, evalSuiteToResponse(row, eff))
}
