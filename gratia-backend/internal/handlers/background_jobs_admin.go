package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type BackgroundJobsListResponse struct {
	Items []db.GratiaBackgroundJob `json:"items"`
	Total int64                    `json:"total"`
}

type BackgroundJobsSummaryResponse struct {
	Pending   int64 `json:"pending"`
	Running   int64 `json:"running"`
	Failed    int64 `json:"failed"`
	Completed int64 `json:"completed"`
	Total     int64 `json:"total"`
}

func ListBackgroundJobsAdmin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)

	status := r.URL.Query().Get("status")
	kind := r.URL.Query().Get("kind")
	search := r.URL.Query().Get("q")
	limit, offset := httpx.ParsePagination(r, 50, 200)

	filter := db.ListBackgroundJobsAdminParams{
		Status: pgtype.Text{String: status, Valid: status != ""},
		Kind:   pgtype.Text{String: kind, Valid: kind != ""},
		Search: pgtype.Text{String: search, Valid: search != ""},
		Limit:  int32(limit),
		Offset: int32(offset),
	}

	items, err := q.ListBackgroundJobsAdmin(ctx, filter)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_jobs_admin", err)
		return
	}

	total, err := q.CountBackgroundJobsAdmin(ctx, db.CountBackgroundJobsAdminParams{
		Status: filter.Status,
		Kind:   filter.Kind,
		Search: filter.Search,
	})
	if err != nil {
		total = int64(len(items))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(BackgroundJobsListResponse{Items: items, Total: total})
}

func BackgroundJobsSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)

	rows, err := q.BackgroundJobsSummary(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_jobs_admin", err)
		return
	}

	out := BackgroundJobsSummaryResponse{}
	for _, row := range rows {
		switch row.Status {
		case "pending":
			out.Pending = row.Count
		case "running":
			out.Running = row.Count
		case "failed":
			out.Failed = row.Count
		case "completed":
			out.Completed = row.Count
		}
		out.Total += row.Count
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func GetBackgroundJobAdmin(w http.ResponseWriter, r *http.Request) {
	id, err := parseBackgroundJobID(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	item, err := db.New(db.Pool).GetBackgroundJobByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "job not found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(item)
}

func RetryBackgroundJobAdmin(w http.ResponseWriter, r *http.Request) {
	id, err := parseBackgroundJobID(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)

	n, err := q.RequeueBackgroundJob(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_jobs_admin", err)
		return
	}
	if n == 0 {
		httpx.WriteError(w, http.StatusConflict, "job cannot be requeued in its current state")
		return
	}

	item, _ := q.GetBackgroundJobByID(ctx, id)
	audit.Record(ctx, q, audit.Event{
		Action: "retry", ResourceType: "job",
		ResourceID: strconv.FormatInt(id, 10), ResourceName: item.Kind,
		Summary: "job requeued via API",
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message": "job requeued",
		"job":     item,
	})
}

func CancelBackgroundJobAdmin(w http.ResponseWriter, r *http.Request) {
	id, err := parseBackgroundJobID(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)

	n, err := q.CancelBackgroundJob(ctx, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_jobs_admin", err)
		return
	}
	if n == 0 {
		httpx.WriteError(w, http.StatusConflict, "job cannot be cancelled in its current state")
		return
	}

	item, _ := q.GetBackgroundJobByID(ctx, id)
	audit.Record(ctx, q, audit.Event{
		Action: "cancel", ResourceType: "job",
		ResourceID: strconv.FormatInt(id, 10), ResourceName: item.Kind,
		Summary: "job cancelled via API",
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"message": "job cancelled",
		"job":     item,
	})
}

func DeleteBackgroundJobAdmin(w http.ResponseWriter, r *http.Request) {
	id, err := parseBackgroundJobID(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	n, err := db.New(db.Pool).DeleteBackgroundJobAdmin(r.Context(), id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_jobs_admin", err)
		return
	}
	if n == 0 {
		httpx.WriteError(w, http.StatusConflict, "only completed or failed jobs can be deleted")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type bulkBackgroundJobsRequest struct {
	IDs []int64 `json:"ids"`
}

type bulkBackgroundJobsResponse struct {
	Requested int `json:"requested"`
	Updated   int `json:"updated"`
	Skipped   int `json:"skipped"`
}

const bulkBackgroundJobsMaxIDs = 200

func BulkRetryBackgroundJobsAdmin(w http.ResponseWriter, r *http.Request) {
	bulkBackgroundJobsAction(w, r, "retry")
}

func BulkCancelBackgroundJobsAdmin(w http.ResponseWriter, r *http.Request) {
	bulkBackgroundJobsAction(w, r, "cancel")
}

func BulkDeleteBackgroundJobsAdmin(w http.ResponseWriter, r *http.Request) {
	bulkBackgroundJobsAction(w, r, "delete")
}

type cancelBackgroundJobsByFilterRequest struct {
	Status string `json:"status"`
	Kind   string `json:"kind"`
	Search string `json:"q"`
}

func CancelBackgroundJobsByFilterAdmin(w http.ResponseWriter, r *http.Request) {
	var req cancelBackgroundJobsByFilterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	st := strings.TrimSpace(req.Status)
	if st != "pending" && st != "running" && st != "" {
		httpx.WriteError(w, http.StatusBadRequest, "status must be pending, running, or empty (both)")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	updated, err := q.CancelBackgroundJobsAdminByFilter(ctx, db.CancelBackgroundJobsAdminByFilterParams{
		Status: pgtype.Text{String: st, Valid: st != ""},
		Kind:   pgtype.Text{String: strings.TrimSpace(req.Kind), Valid: strings.TrimSpace(req.Kind) != ""},
		Search: pgtype.Text{String: strings.TrimSpace(req.Search), Valid: strings.TrimSpace(req.Search) != ""},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_jobs_admin", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"updated": int(updated),
	})
}

type deleteBackgroundJobsByFilterRequest struct {
	Status string `json:"status"`
	Kind   string `json:"kind"`
	Search string `json:"q"`
}

func DeleteBackgroundJobsByFilterAdmin(w http.ResponseWriter, r *http.Request) {
	var req deleteBackgroundJobsByFilterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	st := strings.TrimSpace(req.Status)
	if st != "" && st != "failed" && st != "completed" {
		httpx.WriteError(w, http.StatusBadRequest, "status must be failed, completed, or empty (both)")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	updated, err := q.DeleteBackgroundJobsAdminByFilter(ctx, db.DeleteBackgroundJobsAdminByFilterParams{
		Status: pgtype.Text{String: st, Valid: st != ""},
		Kind:   pgtype.Text{String: strings.TrimSpace(req.Kind), Valid: strings.TrimSpace(req.Kind) != ""},
		Search: pgtype.Text{String: strings.TrimSpace(req.Search), Valid: strings.TrimSpace(req.Search) != ""},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_jobs_admin", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"deleted": int(updated),
	})
}

func bulkBackgroundJobsAction(w http.ResponseWriter, r *http.Request, action string) {
	var req bulkBackgroundJobsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.IDs) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "ids must not be empty")
		return
	}
	if len(req.IDs) > bulkBackgroundJobsMaxIDs {
		httpx.WriteError(w, http.StatusBadRequest, "too many ids (max 200)")
		return
	}
	ids := make([]int64, 0, len(req.IDs))
	seen := make(map[int64]struct{}, len(req.IDs))
	for _, id := range req.IDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "no valid ids")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	var updated int64
	var err error
	switch action {
	case "retry":
		updated, err = q.BulkRequeueBackgroundJobs(ctx, ids)
	case "cancel":
		updated, err = q.BulkCancelBackgroundJobs(ctx, ids)
	case "delete":
		updated, err = q.BulkDeleteBackgroundJobs(ctx, ids)
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "unknown action")
		return
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/background_jobs_admin", err)
		return
	}

	out := bulkBackgroundJobsResponse{
		Requested: len(ids),
		Updated:   int(updated),
		Skipped:   len(ids) - int(updated),
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func parseBackgroundJobID(raw string) (int64, error) {
	return strconv.ParseInt(raw, 10, 64)
}
