package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type DLQListResponse struct {
	Items []db.GratiaFailedJob `json:"items"`
	Total int64                `json:"total"`
}

func ListDLQ(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	kind := r.URL.Query().Get("kind")
	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")

	limit := int32(50)
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = int32(l)
	}
	offset := int32(0)
	if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
		offset = int32(o)
	}

	items, err := queries.ListFailedJobs(ctx, db.ListFailedJobsParams{
		Column1: kind,
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dlq", err)
		return
	}

	total, err := queries.CountFailedJobs(ctx, kind)
	if err != nil {
		total = int64(len(items))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(DLQListResponse{Items: items, Total: total})
}

func GetDLQItem(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	item, err := queries.GetFailedJobByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(item)
}

func RetryDLQItem(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	item, err := queries.GetFailedJobByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	if err := queries.MarkFailedJobRetried(ctx, db.MarkFailedJobRetriedParams{
		ID: id,
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/dlq", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"message":  "marked for retry",
		"job_kind": item.JobKind,
		"job_args": item.JobArgs,
	})
}

func DeleteDLQItem(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.DeleteFailedJob(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/dlq", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
