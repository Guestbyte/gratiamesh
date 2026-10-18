package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"gratia/internal/db"
	"gratia/internal/eval/reportpdf"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ExportEvalRunReportPDF GET /api/v1/eval/runs/{id}/report.pdf
func ExportEvalRunReportPDF(w http.ResponseWriter, r *http.Request) {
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
	suiteName := run.SuiteID.String()
	if suite, serr := queries.GetEvalSuiteByID(r.Context(), run.SuiteID); serr == nil {
		suiteName = suite.Name
	}
	results, _ := queries.ListEvalRunResults(r.Context(), db.ListEvalRunResultsParams{
		RunID:  id,
		Limit:  25,
		Offset: 0,
	})
	doc := reportpdf.BuildEvalRunDoc(run, suiteName, results)
	pdf := reportpdf.Render(doc)

	filename := fmt.Sprintf("eval-run-%s.pdf", id.String())
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(pdf)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
}

type promptAcceptHistoryResponse struct {
	ID               string  `json:"id"`
	ImproveJobID     string  `json:"improve_job_id,omitempty"`
	SuiteID          string  `json:"suite_id"`
	AgentID          string  `json:"agent_id,omitempty"`
	TargetKind       string  `json:"target_kind"`
	PreviousPrompt   string  `json:"previous_prompt"`
	AcceptedPrompt   string  `json:"accepted_prompt"`
	CycleIndex       *int32  `json:"cycle_index,omitempty"`
	BestPassRate     float64 `json:"best_pass_rate"`
	HardGateOverride bool    `json:"hard_gate_override"`
	CreatedBy        string  `json:"created_by,omitempty"`
	CreatedAt        string  `json:"created_at"`
}

func promptAcceptHistoryToResponse(row db.GratiaEvalPromptAcceptHistory) promptAcceptHistoryResponse {
	out := promptAcceptHistoryResponse{
		ID:               row.ID.String(),
		SuiteID:          row.SuiteID.String(),
		TargetKind:       row.TargetKind,
		PreviousPrompt:   row.PreviousPrompt,
		AcceptedPrompt:   row.AcceptedPrompt,
		BestPassRate:     row.BestPassRate,
		HardGateOverride: row.HardGateOverride,
		CreatedAt:        row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}
	if row.ImproveJobID.Valid {
		out.ImproveJobID = row.ImproveJobID.UUID.String()
	}
	if row.AgentID.Valid {
		out.AgentID = row.AgentID.UUID.String()
	}
	if row.CycleIndex.Valid {
		v := row.CycleIndex.Int32
		out.CycleIndex = &v
	}
	if row.CreatedBy.Valid {
		out.CreatedBy = row.CreatedBy.UUID.String()
	}
	return out
}

// ListEvalPromptAcceptHistory GET /api/v1/eval/prompt-accept-history
func ListEvalPromptAcceptHistory(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	limit, offset := parseLimitOffset(r, 50, 0)
	params := db.ListEvalPromptAcceptHistoryParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	}
	if s := r.URL.Query().Get("suite_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid suite_id")
			return
		}
		params.SuiteID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if s := r.URL.Query().Get("agent_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		params.AgentID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if s := r.URL.Query().Get("improve_job_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid improve_job_id")
			return
		}
		params.ImproveJobID = uuid.NullUUID{UUID: id, Valid: true}
	}
	rows, err := queries.ListEvalPromptAcceptHistory(r.Context(), params)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list accept history failed")
		return
	}
	total, err := queries.CountEvalPromptAcceptHistory(r.Context(), db.CountEvalPromptAcceptHistoryParams{
		SuiteID:      params.SuiteID,
		AgentID:      params.AgentID,
		ImproveJobID: params.ImproveJobID,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "count accept history failed")
		return
	}
	items := make([]promptAcceptHistoryResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, promptAcceptHistoryToResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}
