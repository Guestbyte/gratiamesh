package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/audit"
	"gratia/internal/configbundle"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type createConfigImportRequest struct {
	DryRun       bool                       `json:"dry_run"`
	SecretsMode  configbundle.SecretsMode   `json:"secrets_mode,omitempty"`
	Passphrase   string                     `json:"passphrase,omitempty"`
	Strategy     string                     `json:"strategy,omitempty"`
	Replacements []configbundle.Replacement `json:"replacements,omitempty"`
	S3Key        string                     `json:"s3_key,omitempty"`
}

type configImportResponse struct {
	ID           string          `json:"id"`
	Status       string          `json:"status"`
	SecretsMode  string          `json:"secrets_mode"`
	DryRun       bool            `json:"dry_run"`
	Strategy     string          `json:"strategy"`
	Replacements json.RawMessage `json:"replacements"`
	Plan         json.RawMessage `json:"plan,omitempty"`
	SourceS3Key  string          `json:"source_s3_key,omitempty"`
	SourceSHA256 string          `json:"source_sha256,omitempty"`
	ByteSize     *int64          `json:"byte_size,omitempty"`
	ErrorMessage string          `json:"error_message,omitempty"`
	Applied      bool            `json:"applied,omitempty"`
	CreatedAt    string          `json:"created_at"`
	UpdatedAt    string          `json:"updated_at"`
	CompletedAt  string          `json:"completed_at,omitempty"`
}

func configImportToResponse(row db.GratiaConfigImport, applied bool) configImportResponse {
	out := configImportResponse{
		ID:          row.ID.String(),
		Status:      row.Status,
		SecretsMode: row.SecretsMode,
		DryRun:      row.DryRun,
		Strategy:    row.Strategy,
		Applied:     applied,
		CreatedAt:   row.CreatedAt.Time.UTC().Format(timeRFC3339),
		UpdatedAt:   row.UpdatedAt.Time.UTC().Format(timeRFC3339),
	}
	if len(row.Replacements) > 0 {
		out.Replacements = json.RawMessage(row.Replacements)
	} else {
		out.Replacements = json.RawMessage(`[]`)
	}
	if len(row.Plan) > 0 {
		out.Plan = json.RawMessage(row.Plan)
	}
	if row.SourceS3Key.Valid {
		out.SourceS3Key = row.SourceS3Key.String
	}
	if row.SourceSha256.Valid {
		out.SourceSHA256 = row.SourceSha256.String
	}
	if row.ByteSize.Valid {
		v := row.ByteSize.Int64
		out.ByteSize = &v
	}
	if row.ErrorMessage.Valid {
		out.ErrorMessage = row.ErrorMessage.String
	}
	if row.CompletedAt.Valid {
		out.CompletedAt = row.CompletedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}

const (
	maxConfigImportBytes        = 64 << 20 // 64 MiB artifact limit
	maxConfigImportRequestBytes = maxConfigImportBytes + 1<<20
	maxConfigImportFormMemory   = 0 // file parts spill to disk; Go reserves up to 10 MiB for non-file fields.
)

func parseConfigImportMultipart(w http.ResponseWriter, r *http.Request, maxRequestBytes, maxMemory int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	return r.ParseMultipartForm(maxMemory)
}

// CreateConfigImport POST /api/v1/admin/config-imports
// Multipart field "file" OR JSON body with s3_key. Passphrase only in-memory (D10).
func CreateConfigImport(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	user, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}

	var (
		req      createConfigImportRequest
		artifact []byte
		s3Key    string
	)
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := parseConfigImportMultipart(w, r, maxConfigImportRequestBytes, maxConfigImportFormMemory); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "multipart request too large")
			} else {
				httpx.WriteError(w, http.StatusBadRequest, "invalid multipart")
			}
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		req.DryRun = r.FormValue("dry_run") == "true" || r.FormValue("dry_run") == "1"
		req.SecretsMode = configbundle.SecretsMode(r.FormValue("secrets_mode"))
		req.Passphrase = r.FormValue("passphrase")
		req.Strategy = r.FormValue("strategy")
		req.S3Key = strings.TrimSpace(r.FormValue("s3_key"))
		if reps := r.FormValue("replacements"); reps != "" {
			if err := json.Unmarshal([]byte(reps), &req.Replacements); err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid replacements json")
				return
			}
		}
		if f, _, err := r.FormFile("file"); err == nil {
			defer f.Close()
			artifact, err = io.ReadAll(io.LimitReader(f, maxConfigImportBytes+1))
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "could not read file")
				return
			}
			if len(artifact) > maxConfigImportBytes {
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "file too large")
				return
			}
		}
		s3Key = req.S3Key
	} else {
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid body")
			return
		}
		s3Key = strings.TrimSpace(req.S3Key)
	}

	if req.Strategy == "" {
		req.Strategy = "merge"
	}
	if req.Strategy != "merge" && req.Strategy != "fail_on_conflict" {
		httpx.WriteError(w, http.StatusBadRequest, "strategy must be merge or fail_on_conflict")
		return
	}

	var ifUnmod *time.Time
	if raw := strings.TrimSpace(r.Header.Get("If-Unmodified-Since")); raw != "" {
		// Prefer RFC3339; also accept HTTP-date.
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			ifUnmod = &t
		} else if t, err := http.ParseTime(raw); err == nil {
			ifUnmod = &t
		} else {
			httpx.WriteError(w, http.StatusBadRequest, "If-Unmodified-Since must be RFC3339 or HTTP-date")
			return
		}
	}

	if len(artifact) == 0 {
		if s3Key == "" {
			httpx.WriteError(w, http.StatusBadRequest, "file or s3_key required")
			return
		}
		store := storage.Default()
		if !store.Enabled() {
			httpx.WriteError(w, http.StatusServiceUnavailable, "object storage disabled")
			return
		}
		var body []byte
		var err error
		if limited, ok := store.(interface {
			GetLimited(context.Context, string, int64) ([]byte, string, error)
		}); ok {
			body, _, err = limited.GetLimited(r.Context(), s3Key, maxConfigImportBytes)
		} else {
			body, _, err = store.Get(r.Context(), s3Key)
			if err == nil && int64(len(body)) > maxConfigImportBytes {
				err = storage.ErrObjectTooLarge
			}
		}
		if errors.Is(err, storage.ErrObjectTooLarge) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "s3 object too large")
			return
		}
		if err != nil {
			httpx.WriteError(w, http.StatusBadGateway, "could not read s3 object")
			return
		}
		artifact = body
	}

	if configbundle.IsEncryptedBundle(artifact) {
		if strings.TrimSpace(req.Passphrase) == "" {
			httpx.WriteError(w, http.StatusBadRequest, "passphrase required for encrypted bundle")
			return
		}
		if req.SecretsMode == "" {
			req.SecretsMode = configbundle.SecretsEncrypted
		}
	}
	if req.SecretsMode == "" {
		req.SecretsMode = configbundle.SecretsOmit
	}
	if req.SecretsMode != configbundle.SecretsOmit && req.SecretsMode != configbundle.SecretsEncrypted {
		httpx.WriteError(w, http.StatusBadRequest, "secrets_mode must be omit or encrypted_payload")
		return
	}

	sum := sha256.Sum256(artifact)
	shaHex := hex.EncodeToString(sum[:])
	repsJSON, err := json.Marshal(req.Replacements)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid replacements")
		return
	}

	status := "running"
	row, err := queries.CreateConfigImport(r.Context(), db.CreateConfigImportParams{
		ActorUserID:  uuid.NullUUID{UUID: user.ID, Valid: true},
		Status:       status,
		SecretsMode:  string(req.SecretsMode),
		DryRun:       req.DryRun,
		Strategy:     req.Strategy,
		Replacements: repsJSON,
		SourceS3Key:  pgtype.Text{String: s3Key, Valid: s3Key != ""},
		SourceSha256: pgtype.Text{String: shaHex, Valid: true},
		ByteSize:     pgtype.Int8{Int64: int64(len(artifact)), Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_imports", err)
		return
	}

	audit.Record(r.Context(), queries, audit.Event{
		Action:       "config_import.started",
		ResourceType: "config_import",
		ResourceID:   row.ID.String(),
		Summary:      "config import requested",
		Detail: map[string]interface{}{
			"dry_run":      req.DryRun,
			"secrets_mode": string(req.SecretsMode),
		},
	})

	result, err := configbundle.RunImport(r.Context(), queries, artifact, configbundle.ImportOptions{
		DryRun:            req.DryRun,
		SecretsMode:       req.SecretsMode,
		Replacements:      req.Replacements,
		Passphrase:        req.Passphrase,
		Strategy:          configbundle.Strategy(req.Strategy),
		IfUnmodifiedSince: ifUnmod,
	})
	if err != nil {
		planBytes, _ := json.Marshal(map[string]string{"error": err.Error()})
		if result != nil && result.Plan != nil {
			planBytes, _ = json.Marshal(result.Plan)
		}
		_, _ = queries.UpdateConfigImportFailed(r.Context(), db.UpdateConfigImportFailedParams{
			ID:           row.ID,
			ErrorMessage: pgtype.Text{String: err.Error(), Valid: true},
			Plan:         planBytes,
		})
		row, _ = queries.GetConfigImportByID(r.Context(), row.ID)
		audit.Record(r.Context(), queries, audit.Event{
			Action:       "config_import.failed",
			ResourceType: "config_import",
			ResourceID:   row.ID.String(),
			Summary:      "config import failed",
		})
		alerts.MaybeConfigImportFailed(r.Context(), queries, row.ID, err.Error())
		status := http.StatusOK
		switch {
		case errors.Is(err, configbundle.ErrImportConflict):
			status = http.StatusConflict
		case errors.Is(err, configbundle.ErrImportPrecondition):
			status = http.StatusPreconditionFailed
		}
		httpx.WriteJSON(w, status, configImportToResponse(row, false))
		return
	}

	finalStatus := "completed"
	if req.DryRun {
		finalStatus = "dry_run"
	}
	planBytes, _ := json.Marshal(result.Plan)
	row, err = queries.UpdateConfigImportCompleted(r.Context(), db.UpdateConfigImportCompletedParams{
		ID:     row.ID,
		Status: finalStatus,
		Plan:   planBytes,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_imports", err)
		return
	}

	action := "config_import.dry_run"
	summary := "config import dry-run completed"
	if result.Applied {
		action = "config_import.completed"
		summary = "config import applied"
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action:       action,
		ResourceType: "config_import",
		ResourceID:   row.ID.String(),
		Summary:      summary,
	})

	code := http.StatusOK
	if result.Applied {
		code = http.StatusCreated
	}
	httpx.WriteJSON(w, code, configImportToResponse(row, result.Applied))
}

// ListConfigImports GET /api/v1/admin/config-imports
func ListConfigImports(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	limit := int32(50)
	offset := int32(0)
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = int32(n)
		}
	}
	rows, err := queries.ListConfigImports(r.Context(), db.ListConfigImportsParams{Limit: limit, Offset: offset})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_imports", err)
		return
	}
	total, _ := queries.CountConfigImports(r.Context())
	items := make([]configImportResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, configImportToResponse(row, row.Status == "completed" && !row.DryRun))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{
		"imports": items,
		"total":   total,
		"limit":   limit,
		"offset":  offset,
	})
}

// GetConfigImport GET /api/v1/admin/config-imports/{id}
func GetConfigImport(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetConfigImportByID(r.Context(), id)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "import not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/config_imports", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, configImportToResponse(row, row.Status == "completed" && !row.DryRun))
}
