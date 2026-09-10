package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/eval/promptimprove"
	"gratia/internal/httpx"
	"gratia/internal/jobs"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type promptImproveResponse struct {
	ID              string          `json:"id"`
	SuiteID         string          `json:"suite_id"`
	Status          string          `json:"status"`
	MaxCycles       int32           `json:"max_cycles"`
	ResearcherLLMID string          `json:"researcher_llm_id,omitempty"`
	BaselinePrompt  string          `json:"baseline_prompt"`
	BestPrompt      string          `json:"best_prompt"`
	CurrentPrompt   string          `json:"current_prompt"`
	BestRunID       string          `json:"best_run_id,omitempty"`
	BestPassRate    float64         `json:"best_pass_rate"`
	Cycles          json.RawMessage `json:"cycles"`
	Report          json.RawMessage `json:"report"`
	ErrorMessage    string          `json:"error_message,omitempty"`
	MutatesAgent    bool            `json:"mutates_agent"`
	Accepted        bool            `json:"accepted"`
	StartedAt       string          `json:"started_at,omitempty"`
	FinishedAt      string          `json:"finished_at,omitempty"`
	CreatedAt       string          `json:"created_at"`
}

func promptImproveToResponse(row db.GratiaEvalPromptImproveJob) promptImproveResponse {
	out := promptImproveResponse{
		ID:             row.ID.String(),
		SuiteID:        row.SuiteID.String(),
		Status:         row.Status,
		MaxCycles:      row.MaxCycles,
		BaselinePrompt: row.BaselinePrompt,
		BestPrompt:     row.BestPrompt,
		CurrentPrompt:  row.CurrentPrompt,
		BestPassRate:   row.BestPassRate,
		Cycles:         json.RawMessage(row.Cycles),
		Report:         json.RawMessage(row.Report),
		MutatesAgent:   false,
		CreatedAt:      row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}
	if len(out.Cycles) == 0 {
		out.Cycles = json.RawMessage(`[]`)
	}
	if len(out.Report) == 0 {
		out.Report = json.RawMessage(`{}`)
	} else {
		var rep map[string]any
		if json.Unmarshal(out.Report, &rep) == nil {
			if v, ok := rep["accepted"].(bool); ok && v {
				out.Accepted = true
			}
			if v, ok := rep["mutated_agent"].(bool); ok && v {
				out.MutatesAgent = true
			}
		}
	}
	if row.ResearcherLLMID.Valid {
		out.ResearcherLLMID = row.ResearcherLLMID.UUID.String()
	}
	if row.BestRunID.Valid {
		out.BestRunID = row.BestRunID.UUID.String()
	}
	if row.ErrorMessage.Valid {
		out.ErrorMessage = row.ErrorMessage.String
	}
	if row.StartedAt.Valid {
		out.StartedAt = row.StartedAt.Time.UTC().Format(time.RFC3339)
	}
	if row.FinishedAt.Valid {
		out.FinishedAt = row.FinishedAt.Time.UTC().Format(time.RFC3339)
	}
	return out
}

// StartEvalPromptImprove POST /api/v1/eval/suites/{id}/prompt-improve
func StartEvalPromptImprove(w http.ResponseWriter, r *http.Request) {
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

	var body struct {
		MaxCycles         int    `json:"max_cycles"`
		ResearcherLLMID   string `json:"researcher_llm_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	maxCycles := promptimprove.ClampMaxCycles(body.MaxCycles)

	baseline, err := promptimprove.BaselinePromptForSuite(r.Context(), queries, suite)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	researcher := uuid.NullUUID{}
	if s := strings.TrimSpace(body.ResearcherLLMID); s != "" {
		id, perr := uuid.Parse(s)
		if perr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid researcher_llm_id")
			return
		}
		if _, lerr := queries.GetLLMByID(r.Context(), id); lerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "researcher llm not found")
			return
		}
		researcher = uuid.NullUUID{UUID: id, Valid: true}
	}

	job, err := queries.CreateEvalPromptImproveJob(r.Context(), db.CreateEvalPromptImproveJobParams{
		SuiteID:         suite.ID,
		MaxCycles:       int32(maxCycles),
		ResearcherLLMID: researcher,
		BaselinePrompt:  baseline,
		CreatedBy:       uuid.NullUUID{UUID: user.ID, Valid: true},
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "create prompt-improve job failed")
		return
	}
	if err := jobs.EnqueuePromptImprove(r.Context(), queries, job.ID); err != nil {
		msg := "enqueue failed: " + err.Error()
		_, _ = queries.UpdateEvalPromptImproveFinished(r.Context(), db.UpdateEvalPromptImproveFinishedParams{
			ID: job.ID, Status: "failed",
			ErrorMessage: pgtype.Text{String: msg, Valid: true},
		})
		httpx.WriteError(w, http.StatusInternalServerError, "could not enqueue prompt-improve job")
		return
	}
	job, _ = queries.GetEvalPromptImproveJobByID(r.Context(), job.ID)
	httpx.WriteJSON(w, http.StatusAccepted, promptImproveToResponse(job))
}

// ListEvalPromptImproveJobs GET /api/v1/eval/prompt-improve
func ListEvalPromptImproveJobs(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	limit, offset := parseLimitOffset(r, 50, 0)
	params := db.ListEvalPromptImproveJobsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	}
	if s := strings.TrimSpace(r.URL.Query().Get("suite_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid suite_id")
			return
		}
		params.SuiteID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		params.Status = pgtype.Text{String: s, Valid: true}
	}
	rows, err := queries.ListEvalPromptImproveJobs(r.Context(), params)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list failed")
		return
	}
	total, _ := queries.CountEvalPromptImproveJobs(r.Context(), db.CountEvalPromptImproveJobsParams{
		SuiteID: params.SuiteID, Status: params.Status,
	})
	items := make([]promptImproveResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, promptImproveToResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "limit": limit, "offset": offset,
	})
}

// GetEvalPromptImproveJob GET /api/v1/eval/prompt-improve/{id}
func GetEvalPromptImproveJob(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetEvalPromptImproveJobByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get failed")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, promptImproveToResponse(row))
}

// CancelEvalPromptImproveJob POST /api/v1/eval/prompt-improve/{id}/cancel
func CancelEvalPromptImproveJob(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := promptimprove.CancelImprove(r.Context(), queries, id)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, promptImproveToResponse(row))
}

// AcceptEvalPromptImproveJob POST /api/v1/eval/prompt-improve/{id}/accept
// Applies best_prompt (or body.prompt / cycle_index) to the suite target agent or LLM overrides.
func AcceptEvalPromptImproveJob(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	user, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Prompt     string `json:"prompt"`
		CycleIndex *int   `json:"cycle_index"`
		Force      bool   `json:"force"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	res, err := promptimprove.Accept(r.Context(), queries, id, promptimprove.AcceptOptions{
		Prompt:     body.Prompt,
		CycleIndex: body.CycleIndex,
		CreatedBy:  uuid.NullUUID{UUID: user.ID, Valid: true},
		Force:      body.Force,
	})
	if err != nil {
		status := http.StatusConflict
		if errors.Is(err, promptimprove.ErrAcceptNotAllowed) {
			status = http.StatusConflict
		}
		if errors.Is(err, eval.ErrHardGate) {
			payload := map[string]any{
				"error": err.Error(),
				"code":  "eval_hard_gate",
			}
			if res.HardGateWarning != nil {
				payload["eval_warning"] = res.HardGateWarning
			}
			httpx.WriteJSON(w, http.StatusConflict, payload)
			return
		}
		httpx.WriteError(w, status, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"job":                promptImproveToResponse(res.Job),
		"applied_prompt":     res.AppliedPrompt,
		"previous_prompt":    res.PreviousPrompt,
		"target_kind":        res.TargetKind,
		"agent_id":           res.AgentID,
		"suite_id":           res.SuiteID,
		"history_id":         res.HistoryID,
		"cycle_index":        res.CycleIndex,
		"hard_gate_override": res.HardGateOverride,
	})
}
