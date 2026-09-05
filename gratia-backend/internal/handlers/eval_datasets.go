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

// ListEvalDatasets GET /api/v1/eval/datasets
func ListEvalDatasets(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	limit, offset := parseLimitOffset(r, 50, 0)
	rows, err := queries.ListEvalDatasets(r.Context(), db.ListEvalDatasetsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list datasets failed")
		return
	}
	total, err := queries.CountEvalDatasets(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "count datasets failed")
		return
	}
	items := make([]evalDatasetResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, evalDatasetToResponse(row))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// CreateEvalDataset POST /api/v1/eval/datasets
func CreateEvalDataset(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	user, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}
	var req createEvalDatasetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if err := eval.ValidateDatasetName(name); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "name required (max 128)")
		return
	}
	desc := strings.TrimSpace(req.Description)
	if len(desc) > eval.MaxDescriptionLen {
		httpx.WriteError(w, http.StatusBadRequest, "description too long")
		return
	}
	row, err := queries.CreateEvalDataset(r.Context(), db.CreateEvalDatasetParams{
		Name:        name,
		Description: desc,
		CreatedBy:   user.ID,
	})
	if err != nil {
		if isUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, "dataset name already exists")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "create dataset failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(evalDatasetToResponse(row))
}

// GetEvalDataset GET /api/v1/eval/datasets/{id}
func GetEvalDataset(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetEvalDatasetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "dataset not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get dataset failed")
		return
	}
	versions, err := queries.ListEvalDatasetVersions(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list versions failed")
		return
	}
	verItems := make([]evalVersionResponse, 0, len(versions))
	for _, v := range versions {
		verItems = append(verItems, evalVersionToResponse(v))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"dataset":  evalDatasetToResponse(row),
		"versions": verItems,
	})
}

// UpdateEvalDataset PATCH /api/v1/eval/datasets/{id}
func UpdateEvalDataset(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetEvalDatasetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "dataset not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get dataset failed")
		return
	}
	var req updateEvalDatasetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := row.Name
	desc := row.Description
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if err := eval.ValidateDatasetName(name); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "name required (max 128)")
			return
		}
	}
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
		if len(desc) > eval.MaxDescriptionLen {
			httpx.WriteError(w, http.StatusBadRequest, "description too long")
			return
		}
	}
	updated, err := queries.UpdateEvalDataset(r.Context(), db.UpdateEvalDatasetParams{
		ID:          id,
		Name:        name,
		Description: desc,
	})
	if err != nil {
		if isUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, "dataset name already exists")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "update dataset failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(evalDatasetToResponse(updated))
}

// DeleteEvalDataset DELETE /api/v1/eval/datasets/{id}
func DeleteEvalDataset(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := queries.GetEvalDatasetByID(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "dataset not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get dataset failed")
		return
	}
	if err := queries.DeleteEvalDataset(r.Context(), id); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "delete dataset failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DownloadEvalDatasetTemplate GET /api/v1/eval/datasets/template?format=csv|jsonl
func DownloadEvalDatasetTemplate(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	format := strings.TrimSpace(r.URL.Query().Get("format"))
	body, contentType, filename, err := eval.TemplateBytes(format)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
