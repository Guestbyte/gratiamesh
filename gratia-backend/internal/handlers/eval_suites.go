package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type evalSuiteRequest struct {
	Name                    string               `json:"name"`
	Description             string               `json:"description"`
	DatasetID               string               `json:"dataset_id"`
	PinnedDatasetVersionID  string               `json:"pinned_dataset_version_id"`
	UseLatestDatasetVersion bool                 `json:"use_latest_dataset_version"`
	TargetKind              string               `json:"target_kind"`
	TargetAgentID           string               `json:"target_agent_id"`
	TargetLLMID             string               `json:"target_llm_id"`
	TargetOverrides         json.RawMessage      `json:"target_overrides"`
	JudgeLLMID              string               `json:"judge_llm_id"`
	Judges                  []eval.JudgeSpec     `json:"judges"`
	Budgets                 *eval.BudgetsSpec    `json:"budgets"`
	Thresholds              *eval.ThresholdsSpec `json:"thresholds"`
	CompareBaseline         string               `json:"compare_baseline"`
	ScheduleCron            string               `json:"schedule_cron"`
	ScheduleEnabled         bool                 `json:"schedule_enabled"`
	Notify                  json.RawMessage      `json:"notify"`
}

type evalSuiteResponse struct {
	ID                      string          `json:"id"`
	Name                    string          `json:"name"`
	Description             string          `json:"description"`
	DatasetID               string          `json:"dataset_id"`
	PinnedDatasetVersionID  string          `json:"pinned_dataset_version_id"`
	UseLatestDatasetVersion bool            `json:"use_latest_dataset_version"`
	EffectiveDatasetVersion string          `json:"effective_dataset_version_id,omitempty"`
	TargetKind              string          `json:"target_kind"`
	TargetAgentID           string          `json:"target_agent_id,omitempty"`
	TargetLLMID             string          `json:"target_llm_id,omitempty"`
	TargetOverrides         json.RawMessage `json:"target_overrides"`
	JudgeLLMID              string          `json:"judge_llm_id,omitempty"`
	Judges                  json.RawMessage `json:"judges"`
	Budgets                 json.RawMessage `json:"budgets"`
	Thresholds              json.RawMessage `json:"thresholds"`
	CompareBaseline         string          `json:"compare_baseline"`
	ScheduleCron            string          `json:"schedule_cron,omitempty"`
	ScheduleEnabled         bool            `json:"schedule_enabled"`
	NextRunAt               string          `json:"next_run_at,omitempty"`
	Notify                  json.RawMessage `json:"notify"`
	CreatedBy               string          `json:"created_by"`
	CreatedAt               string          `json:"created_at"`
	UpdatedAt               string          `json:"updated_at"`
}

func evalSuiteToResponse(row db.GratiaEvalSuite, effectiveVersion uuid.UUID) evalSuiteResponse {
	out := evalSuiteResponse{
		ID:                      row.ID.String(),
		Name:                    row.Name,
		Description:             row.Description,
		DatasetID:               row.DatasetID.String(),
		PinnedDatasetVersionID:  row.PinnedDatasetVersionID.String(),
		UseLatestDatasetVersion: row.UseLatestDatasetVersion,
		TargetKind:              row.TargetKind,
		TargetOverrides:         json.RawMessage(row.TargetOverrides),
		Judges:                  json.RawMessage(row.Judges),
		Budgets:                 json.RawMessage(row.Budgets),
		Thresholds:              json.RawMessage(row.Thresholds),
		CompareBaseline:         row.CompareBaseline,
		ScheduleEnabled:         row.ScheduleEnabled,
		CreatedBy:               row.CreatedBy.String(),
		CreatedAt:               row.CreatedAt.Time.UTC().Format(timeRFC3339),
		UpdatedAt:               row.UpdatedAt.Time.UTC().Format(timeRFC3339),
		Notify:                  emptyJSONB(row.Notify),
	}
	if effectiveVersion != uuid.Nil {
		out.EffectiveDatasetVersion = effectiveVersion.String()
	}
	if row.TargetAgentID.Valid {
		out.TargetAgentID = row.TargetAgentID.UUID.String()
	}
	if row.TargetLLMID.Valid {
		out.TargetLLMID = row.TargetLLMID.UUID.String()
	}
	if row.JudgeLLMID.Valid {
		out.JudgeLLMID = row.JudgeLLMID.UUID.String()
	}
	if row.ScheduleCron.Valid {
		out.ScheduleCron = row.ScheduleCron.String
	}
	if row.NextRunAt.Valid {
		out.NextRunAt = row.NextRunAt.Time.UTC().Format(timeRFC3339)
	}
	if len(out.TargetOverrides) == 0 {
		out.TargetOverrides = json.RawMessage(`{}`)
	}
	if len(out.Judges) == 0 {
		out.Judges = json.RawMessage(`[]`)
	}
	if len(out.Budgets) == 0 {
		out.Budgets = json.RawMessage(`{}`)
	}
	if len(out.Thresholds) == 0 {
		out.Thresholds = json.RawMessage(`{}`)
	}
	return out
}

// ListEvalSuites GET /api/v1/eval/suites
func ListEvalSuites(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	limit, offset := parseLimitOffset(r, 50, 0)
	rows, err := queries.ListEvalSuites(r.Context(), db.ListEvalSuitesParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list suites failed")
		return
	}
	total, err := queries.CountEvalSuites(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "count suites failed")
		return
	}
	items := make([]evalSuiteResponse, 0, len(rows))
	for _, row := range rows {
		eff, _ := resolveEffectiveDatasetVersion(r.Context(), queries, row)
		items = append(items, evalSuiteToResponse(row, eff))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"items": items, "total": total, "limit": limit, "offset": offset,
	})
}

// CreateEvalSuite POST /api/v1/eval/suites
func CreateEvalSuite(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	user, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}
	var req evalSuiteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	params, err := buildCreateSuiteParams(r, queries, user.ID, req)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := queries.CreateEvalSuite(r.Context(), params)
	if err != nil {
		if isUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, "suite name already exists")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "create suite failed")
		return
	}
	eff, _ := resolveEffectiveDatasetVersion(r.Context(), queries, row)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(evalSuiteToResponse(row, eff))
}

// GetEvalSuite GET /api/v1/eval/suites/{id}
func GetEvalSuite(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetEvalSuiteByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "suite not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get suite failed")
		return
	}
	eff, _ := resolveEffectiveDatasetVersion(r.Context(), queries, row)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(evalSuiteToResponse(row, eff))
}

// UpdateEvalSuite PATCH /api/v1/eval/suites/{id}
func UpdateEvalSuite(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := queries.GetEvalSuiteByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "suite not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get suite failed")
		return
	}
	var req evalSuiteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	// Merge: empty name keeps existing.
	if strings.TrimSpace(req.Name) == "" {
		req.Name = existing.Name
	}
	if strings.TrimSpace(req.DatasetID) == "" {
		req.DatasetID = existing.DatasetID.String()
	}
	if strings.TrimSpace(req.PinnedDatasetVersionID) == "" {
		req.PinnedDatasetVersionID = existing.PinnedDatasetVersionID.String()
	}
	if strings.TrimSpace(req.TargetKind) == "" {
		req.TargetKind = existing.TargetKind
	}
	if req.TargetKind == eval.TargetKindAgent && strings.TrimSpace(req.TargetAgentID) == "" && existing.TargetAgentID.Valid {
		req.TargetAgentID = existing.TargetAgentID.UUID.String()
	}
	if req.TargetKind == eval.TargetKindLLM && strings.TrimSpace(req.TargetLLMID) == "" && existing.TargetLLMID.Valid {
		req.TargetLLMID = existing.TargetLLMID.UUID.String()
	}
	params, err := buildUpdateSuiteParams(r, queries, id, req)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := queries.UpdateEvalSuite(r.Context(), params)
	if err != nil {
		if isUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, "suite name already exists")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "update suite failed")
		return
	}
	eff, _ := resolveEffectiveDatasetVersion(r.Context(), queries, row)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(evalSuiteToResponse(row, eff))
}

// DeleteEvalSuite DELETE /api/v1/eval/suites/{id}
func DeleteEvalSuite(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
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
	if err := queries.DeleteEvalSuite(r.Context(), id); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "delete suite failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
