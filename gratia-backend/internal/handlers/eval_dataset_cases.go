package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type addEvalCaseRequest struct {
	Source           string `json:"source"`
	SourceID         string `json:"source_id"`
	BaseVersion      int32  `json:"base_version"`
	Query            string `json:"query"`
	ExpectedAnswer   string `json:"expected_answer"`
	ExpectedBehavior string `json:"expected_behavior"`
	AllowDuplicate   bool   `json:"allow_duplicate"`
}

type evalCasePreviewResponse struct {
	Source           string `json:"source"`
	SourceID         string `json:"source_id"`
	Query            string `json:"query"`
	ExpectedAnswer   string `json:"expected_answer,omitempty"`
	ExpectedBehavior string `json:"expected_behavior,omitempty"`
	ActualResponse   string `json:"actual_response,omitempty"`
	Comment          string `json:"comment,omitempty"`
	DatasetID        string `json:"dataset_id,omitempty"`
	CreatedAt        string `json:"created_at,omitempty"`
}

// PreviewEvalCase GET /api/v1/eval/case-preview?source=eval_result|feedback&id=<uuid>
// Loads a single candidate case on demand for explicit admin review before adding to a dataset.
func PreviewEvalCase(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	source := strings.TrimSpace(r.URL.Query().Get("source"))
	idStr := strings.TrimSpace(r.URL.Query().Get("id"))
	sourceID, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()

	switch source {
	case "eval_result":
		var inputRaw, expectedRaw, responseRaw []byte
		var datasetID uuid.UUID
		var createdAt time.Time
		err := db.Pool.QueryRow(ctx, `
			SELECT dr.input, dr.expected, COALESCE(rr.response, '{}'::jsonb), dv.dataset_id, rr.created_at
			FROM gratia.eval_run_results rr
			JOIN gratia.eval_dataset_rows dr ON dr.id = rr.row_id
			JOIN gratia.eval_dataset_versions dv ON dv.id = dr.dataset_version_id
			WHERE rr.id = $1
		`, sourceID).Scan(&inputRaw, &expectedRaw, &responseRaw, &datasetID, &createdAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				httpx.WriteError(w, http.StatusNotFound, "eval result not found")
				return
			}
			httpx.WriteError(w, http.StatusInternalServerError, "load eval result failed")
			return
		}
		var inp, exp, resp map[string]any
		_ = json.Unmarshal(inputRaw, &inp)
		_ = json.Unmarshal(expectedRaw, &exp)
		_ = json.Unmarshal(responseRaw, &resp)
		httpx.WriteJSON(w, http.StatusOK, evalCasePreviewResponse{
			Source:           source,
			SourceID:         sourceID.String(),
			Query:            firstStringField(inp, "query", "prompt", "question", "input"),
			ExpectedAnswer:   firstStringField(exp, "answer", "expected", "text"),
			ExpectedBehavior: firstStringField(exp, "expected_behavior"),
			ActualResponse:   firstStringField(resp, "text", "answer", "output"),
			DatasetID:        datasetID.String(),
			CreatedAt:        createdAt.UTC().Format(time.RFC3339),
		})

	case "feedback":
		var messageID uuid.NullUUID
		var comment string
		var createdAt time.Time
		err := db.Pool.QueryRow(ctx, `
			SELECT message_id, COALESCE(comment, ''), created_at
			FROM gratia.feedback
			WHERE id = $1 AND rating = -1
		`, sourceID).Scan(&messageID, &comment, &createdAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				httpx.WriteError(w, http.StatusNotFound, "feedback not found")
				return
			}
			httpx.WriteError(w, http.StatusInternalServerError, "load feedback failed")
			return
		}
		if !messageID.Valid {
			httpx.WriteError(w, http.StatusGone, "source message is no longer available")
			return
		}
		var sessionID uuid.UUID
		var ord int32
		var assistantContent string
		err = db.Pool.QueryRow(ctx, `
			SELECT session_id, ord, content
			FROM gratia.chat_messages
			WHERE id = $1
		`, messageID.UUID).Scan(&sessionID, &ord, &assistantContent)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				httpx.WriteError(w, http.StatusGone, "source message is no longer available")
				return
			}
			httpx.WriteError(w, http.StatusInternalServerError, "load message failed")
			return
		}
		var userQuery string
		err = db.Pool.QueryRow(ctx, `
			SELECT content
			FROM gratia.chat_messages
			WHERE session_id = $1 AND role = 'user' AND ord < $2
			ORDER BY ord DESC
			LIMIT 1
		`, sessionID, ord).Scan(&userQuery)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusInternalServerError, "load user query failed")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, evalCasePreviewResponse{
			Source:         source,
			SourceID:       sourceID.String(),
			Query:          userQuery,
			ActualResponse: assistantContent,
			Comment:        comment,
			CreatedAt:      createdAt.UTC().Format(time.RFC3339),
		})

	default:
		httpx.WriteError(w, http.StatusBadRequest, "source must be eval_result or feedback")
	}
}

// AddEvalDatasetCase POST /api/v1/eval/datasets/{id}/cases
// Appends one admin-reviewed case by publishing a new immutable version (stage=traces).
func AddEvalDatasetCase(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	user, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}
	datasetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := queries.GetEvalDatasetByID(r.Context(), datasetID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "dataset not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get dataset failed")
		return
	}

	var req addEvalCaseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Source = strings.TrimSpace(req.Source)
	if req.Source != "eval_result" && req.Source != "feedback" {
		httpx.WriteError(w, http.StatusBadRequest, "source must be eval_result or feedback")
		return
	}
	if _, err := uuid.Parse(strings.TrimSpace(req.SourceID)); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid source_id")
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	req.ExpectedAnswer = strings.TrimSpace(req.ExpectedAnswer)
	req.ExpectedBehavior = strings.TrimSpace(req.ExpectedBehavior)
	if req.Query == "" {
		httpx.WriteError(w, http.StatusBadRequest, "query required")
		return
	}
	if req.ExpectedAnswer == "" && req.ExpectedBehavior == "" {
		httpx.WriteError(w, http.StatusBadRequest, "expected_answer or expected_behavior required")
		return
	}

	versions, err := queries.ListEvalDatasetVersions(r.Context(), datasetID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list versions failed")
		return
	}
	var latestVersion int32
	var latestVersionID uuid.UUID
	if len(versions) > 0 {
		latestVersion = versions[0].Version
		latestVersionID = versions[0].ID
	}
	if req.BaseVersion != latestVersion {
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":          "version_conflict",
			"message":        "dataset has a newer version; refresh and try again",
			"latest_version": latestVersion,
		})
		return
	}

	cases := make([]eval.Case, 0, 1)
	if latestVersion > 0 {
		existingRows, err := queries.ListEvalDatasetRowsAll(r.Context(), latestVersionID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "list existing rows failed")
			return
		}
		cases = make([]eval.Case, 0, len(existingRows)+1)
		normNewQuery := strings.ToLower(req.Query)
		for _, row := range existingRows {
			var inp, exp, meta map[string]any
			_ = json.Unmarshal(row.Input, &inp)
			_ = json.Unmarshal(row.Expected, &exp)
			_ = json.Unmarshal(row.Metadata, &meta)
			if !req.AllowDuplicate {
				if strings.ToLower(strings.TrimSpace(firstStringField(inp, "query"))) == normNewQuery {
					httpx.WriteJSON(w, http.StatusConflict, map[string]any{
						"error":   "duplicate_query",
						"message": "a case with this query already exists in the dataset",
					})
					return
				}
			}
			cases = append(cases, eval.Case{
				Input:    inp,
				Expected: exp,
				Metadata: meta,
			})
		}
	}

	cases = append(cases, eval.Case{
		Query:            req.Query,
		ExpectedAnswer:   req.ExpectedAnswer,
		ExpectedBehavior: req.ExpectedBehavior,
		Metadata: map[string]any{
			"source":    req.Source,
			"source_id": strings.TrimSpace(req.SourceID),
			"added_at":  time.Now().UTC().Format(time.RFC3339),
		},
	})

	rows, err := eval.NormalizeCases(cases)
	if err != nil {
		writeEvalImportError(w, err)
		return
	}
	res, err := eval.PublishVersion(r.Context(), db.Pool, eval.PublishParams{
		DatasetID:   datasetID,
		PublishedBy: user.ID,
		Stage:       "traces",
		Rows:        rows,
	})
	if err != nil {
		writeEvalImportError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, evalVersionToResponse(res.Version))
}

func firstStringField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
