package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// PublishEvalDatasetVersion POST /api/v1/eval/datasets/{id}/versions
func PublishEvalDatasetVersion(w http.ResponseWriter, r *http.Request) {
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
	if _, err := queries.GetEvalDatasetByID(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "dataset not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get dataset failed")
		return
	}

	cases, stage, tag, err := parsePublishBody(r)
	if err != nil {
		writeEvalImportError(w, err)
		return
	}
	rows, err := eval.NormalizeCases(cases)
	if err != nil {
		writeEvalImportError(w, err)
		return
	}
	res, err := eval.PublishVersion(r.Context(), db.Pool, eval.PublishParams{
		DatasetID:   id,
		PublishedBy: user.ID,
		Stage:       stage,
		Tag:         tag,
		Rows:        rows,
	})
	if err != nil {
		writeEvalImportError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(evalVersionToResponse(res.Version))
}

// ListEvalDatasetRows GET /api/v1/eval/datasets/{id}/versions/{vid}/rows
func ListEvalDatasetRows(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	datasetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid dataset id")
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "vid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid version id")
		return
	}
	ver, err := queries.GetEvalDatasetVersionByID(r.Context(), versionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "version not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get version failed")
		return
	}
	if ver.DatasetID != datasetID {
		httpx.WriteError(w, http.StatusNotFound, "version not found")
		return
	}
	limit, offset := parseLimitOffset(r, 100, 0)
	rows, err := queries.ListEvalDatasetRows(r.Context(), db.ListEvalDatasetRowsParams{
		DatasetVersionID: versionID,
		Limit:            int32(limit),
		Offset:           int32(offset),
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list rows failed")
		return
	}
	total, err := queries.CountEvalDatasetRows(r.Context(), versionID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "count rows failed")
		return
	}
	items := make([]evalRowResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, evalRowResponse{
			ID:       row.ID.String(),
			Position: row.Position,
			Input:    json.RawMessage(row.Input),
			Expected: json.RawMessage(row.Expected),
			Metadata: json.RawMessage(row.Metadata),
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"items":   items,
		"total":   total,
		"limit":   limit,
		"offset":  offset,
		"version": evalVersionToResponse(ver),
	})
}

// ExportEvalDatasetVersion GET /api/v1/eval/datasets/{id}/versions/{vid}/export?format=csv|jsonl
func ExportEvalDatasetVersion(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	datasetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid dataset id")
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "vid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid version id")
		return
	}
	ver, err := queries.GetEvalDatasetVersionByID(r.Context(), versionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "version not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get version failed")
		return
	}
	if ver.DatasetID != datasetID {
		httpx.WriteError(w, http.StatusNotFound, "version not found")
		return
	}
	ds, err := queries.GetEvalDatasetByID(r.Context(), datasetID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "dataset not found")
		return
	}
	rows, err := queries.ListEvalDatasetRowsAll(r.Context(), versionID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list rows failed")
		return
	}
	cases := make([]eval.Case, 0, len(rows))
	for _, row := range rows {
		cases = append(cases, eval.CaseFromStoredRow(row.Input, row.Expected))
	}
	format := strings.TrimSpace(r.URL.Query().Get("format"))
	body, contentType, filename, err := eval.ExportBytes(format, cases)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	safeName := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, ds.Name)
	if safeName == "" {
		safeName = "dataset"
	}
	ext := ".csv"
	if strings.HasSuffix(filename, ".jsonl") {
		ext = ".jsonl"
	}
	filename = fmt.Sprintf("%s-v%d%s", safeName, ver.Version, ext)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func parsePublishBody(r *http.Request) (cases []eval.Case, stage, tag string, err error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(strings.ToLower(ct), "multipart/") {
		if err := r.ParseMultipartForm(eval.MaxImportFileBytes); err != nil {
			return nil, "", "", fmt.Errorf("multipart: %w", err)
		}
		stage = strings.TrimSpace(r.FormValue("stage"))
		tag = strings.TrimSpace(r.FormValue("tag"))
		file, hdr, ferr := r.FormFile("file")
		if ferr != nil {
			return nil, "", "", fmt.Errorf("multipart file required: %w", ferr)
		}
		defer file.Close()
		cases, err = eval.ParseImport(file, hdr.Header.Get("Content-Type"), hdr.Filename)
		return cases, stage, tag, err
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, eval.MaxImportFileBytes+1))
	if err != nil {
		return nil, "", "", fmt.Errorf("read body: %w", err)
	}
	if len(body) > eval.MaxImportFileBytes {
		return nil, "", "", eval.ErrImportFileTooBig
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, "", "", eval.ErrEmptyImport
	}

	if strings.HasPrefix(trimmed, "{") {
		var req publishEvalVersionJSONRequest
		if jerr := json.Unmarshal(body, &req); jerr == nil && len(req.Rows) > 0 {
			return req.Rows, strings.TrimSpace(req.Stage), strings.TrimSpace(req.Tag), nil
		}
	}
	cases, err = eval.ParseImport(strings.NewReader(trimmed), ct, "")
	return cases, stage, tag, err
}

func writeEvalImportError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, eval.ErrEmptyImport):
		httpx.WriteError(w, http.StatusBadRequest, "no rows to publish")
	case errors.Is(err, eval.ErrTooManyRows):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, eval.ErrRowTooLarge):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, eval.ErrImportFileTooBig):
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "import file too large (max 10MB)")
	case errors.Is(err, eval.ErrInvalidStage):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		msg := err.Error()
		if strings.Contains(msg, "query required") ||
			strings.Contains(msg, "expected_answer") ||
			strings.Contains(msg, "csv:") ||
			strings.Contains(msg, "jsonl") ||
			strings.Contains(msg, "json array") ||
			strings.Contains(msg, "multipart") {
			httpx.WriteError(w, http.StatusBadRequest, msg)
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "publish version failed")
	}
}

func parseLimitOffset(r *http.Request, defLimit, defOffset int) (int, int) {
	limit := defLimit
	offset := defOffset
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	return limit, offset
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
