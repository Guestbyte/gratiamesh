package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/configbundle"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type createConfigExportRequest struct {
	Scope        configbundle.Scope       `json:"scope"`
	SecretsMode  configbundle.SecretsMode `json:"secrets_mode"`
	Passphrase   string                   `json:"passphrase,omitempty"`
	Destinations *struct {
		Mirror *configbundle.MirrorSpec `json:"mirror,omitempty"`
	} `json:"destinations,omitempty"`
}

type configExportResponse struct {
	ID           string          `json:"id"`
	Status       string          `json:"status"`
	SecretsMode  string          `json:"secrets_mode"`
	Scope        json.RawMessage `json:"scope"`
	S3Key        string          `json:"s3_key,omitempty"`
	ContentType  string          `json:"content_type,omitempty"`
	ByteSize     *int64          `json:"byte_size,omitempty"`
	SHA256       string          `json:"sha256,omitempty"`
	ErrorMessage string          `json:"error_message,omitempty"`
	MirrorMeta   json.RawMessage `json:"mirror_meta,omitempty"`
	JobID        *int64          `json:"job_id,omitempty"`
	CreatedAt    string          `json:"created_at"`
	UpdatedAt    string          `json:"updated_at"`
	CompletedAt  string          `json:"completed_at,omitempty"`
}

func configExportToResponse(row db.GratiaConfigExport) configExportResponse {
	out := configExportResponse{
		ID:          row.ID.String(),
		Status:      row.Status,
		SecretsMode: row.SecretsMode,
		Scope:       json.RawMessage(row.Scope),
		CreatedAt:   row.CreatedAt.Time.UTC().Format(timeRFC3339),
		UpdatedAt:   row.UpdatedAt.Time.UTC().Format(timeRFC3339),
	}
	if len(out.Scope) == 0 {
		out.Scope = json.RawMessage(`{}`)
	}
	if row.S3Key.Valid {
		out.S3Key = row.S3Key.String
	}
	if row.ContentType.Valid {
		out.ContentType = row.ContentType.String
	}
	if row.ByteSize.Valid {
		v := row.ByteSize.Int64
		out.ByteSize = &v
	}
	if row.Sha256.Valid {
		out.SHA256 = row.Sha256.String
	}
	if row.ErrorMessage.Valid {
		out.ErrorMessage = row.ErrorMessage.String
	}
	if len(row.MirrorMeta) > 0 {
		out.MirrorMeta = json.RawMessage(row.MirrorMeta)
	}
	if row.JobID.Valid {
		v := row.JobID.Int64
		out.JobID = &v
	}
	if row.CompletedAt.Valid {
		out.CompletedAt = row.CompletedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}

const timeRFC3339 = "2006-01-02T15:04:05Z07:00"

// CreateConfigExport POST /api/v1/admin/config-exports
func CreateConfigExport(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	user, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}
	var req createConfigExportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	mode := req.SecretsMode
	if mode == "" {
		mode = configbundle.SecretsOmit
	}
	if mode != configbundle.SecretsOmit && mode != configbundle.SecretsEncrypted {
		httpx.WriteError(w, http.StatusBadRequest, "secrets_mode must be omit or encrypted_payload")
		return
	}
	if mode == configbundle.SecretsEncrypted && strings.TrimSpace(req.Passphrase) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "passphrase required for encrypted_payload")
		return
	}
	if _, err := configbundle.NormalizeScope(req.Scope); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	scopeJSON, err := json.Marshal(req.Scope)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid scope")
		return
	}

	mirrorMeta := []byte("{}")
	if req.Destinations != nil && req.Destinations.Mirror != nil && strings.TrimSpace(req.Destinations.Mirror.DatasourceName) != "" {
		mirrorMeta = configbundle.MarshalMirrorMeta(configbundle.MirrorMeta{
			Requested: *req.Destinations.Mirror,
			Status:    "pending",
		})
	}

	row, err := queries.CreateConfigExport(r.Context(), db.CreateConfigExportParams{
		ActorUserID: uuid.NullUUID{UUID: user.ID, Valid: true},
		SecretsMode: string(mode),
		Scope:       scopeJSON,
		MirrorMeta:  mirrorMeta,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_exports", err)
		return
	}

	audit.Record(r.Context(), queries, audit.Event{
		Action:       "config_export.created",
		ResourceType: "config_export",
		ResourceID:   row.ID.String(),
		Summary:      "config export requested",
		Detail: map[string]interface{}{
			"secrets_mode": string(mode),
		},
	})

	if mode == configbundle.SecretsEncrypted {
		// D10: passphrase stays in-process; run on this API pod (not worker).
		configbundle.RememberPassphrase(row.ID.String(), req.Passphrase)
		_, _ = queries.UpdateConfigExportRunning(r.Context(), db.UpdateConfigExportRunningParams{ID: row.ID})
		if err := jobs.RunConfigExport(r.Context(), queries, row); err != nil {
			_, _ = queries.UpdateConfigExportFailed(r.Context(), db.UpdateConfigExportFailedParams{
				ID:           row.ID,
				ErrorMessage: pgtype.Text{String: err.Error(), Valid: true},
			})
			row, _ = queries.GetConfigExportByID(r.Context(), row.ID)
			httpx.WriteJSON(w, http.StatusOK, configExportToResponse(row))
			return
		}
		row, _ = queries.GetConfigExportByID(r.Context(), row.ID)
		audit.Record(r.Context(), queries, audit.Event{
			Action:       "config_export.completed",
			ResourceType: "config_export",
			ResourceID:   row.ID.String(),
			Summary:      "encrypted config export completed",
		})
		httpx.WriteJSON(w, http.StatusCreated, configExportToResponse(row))
		return
	}

	if err := jobs.Enqueue(r.Context(), queries, jobs.KindExportConfig, jobs.ExportConfigJobArgs{
		ExportID: row.ID.String(),
	}, 3); err != nil {
		_, _ = queries.UpdateConfigExportFailed(r.Context(), db.UpdateConfigExportFailedParams{
			ID:           row.ID,
			ErrorMessage: pgtype.Text{String: "enqueue failed: " + err.Error(), Valid: true},
		})
		httpx.WriteError(w, http.StatusInternalServerError, "could not enqueue export job")
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, configExportToResponse(row))
}

// ListConfigExports GET /api/v1/admin/config-exports
func ListConfigExports(w http.ResponseWriter, r *http.Request) {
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
	rows, err := queries.ListConfigExports(r.Context(), db.ListConfigExportsParams{Limit: limit, Offset: offset})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_exports", err)
		return
	}
	total, _ := queries.CountConfigExports(r.Context())
	items := make([]configExportResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, configExportToResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{
		"exports": items,
		"total":   total,
		"limit":   limit,
		"offset":  offset,
	})
}

// GetConfigExport GET /api/v1/admin/config-exports/{id}
func GetConfigExport(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetConfigExportByID(r.Context(), id)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "export not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/config_exports", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, configExportToResponse(row))
}

// DownloadConfigExport GET /api/v1/admin/config-exports/{id}/download
// Mode C: streams the encrypted blob as stored (D10 — no server-side decrypt).
func DownloadConfigExport(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetConfigExportByID(r.Context(), id)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "export not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/config_exports", err)
		return
	}
	if row.Status != "completed" || !row.S3Key.Valid {
		httpx.WriteError(w, http.StatusConflict, "export not ready")
		return
	}
	store := storage.Default()
	if !store.Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage disabled")
		return
	}
	body, ct, err := store.Get(r.Context(), row.S3Key.String)
	if err != nil {
		httpx.WriteError(w, http.StatusBadGateway, "could not read export object")
		return
	}
	if ct == "" {
		if row.ContentType.Valid {
			ct = row.ContentType.String
		} else {
			ct = "application/octet-stream"
		}
	}
	filename := "gratia-export.tar.gz"
	if row.SecretsMode == string(configbundle.SecretsEncrypted) {
		filename = "gratia-export.tar.gz.enc"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if row.Sha256.Valid {
		w.Header().Set("X-Content-SHA256", row.Sha256.String)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

type remirrorConfigExportRequest struct {
	DatasourceName string `json:"datasource_name,omitempty"`
	Prefix         string `json:"prefix,omitempty"`
}

// RemirrorConfigExport POST /api/v1/admin/config-exports/{id}/remirror
func RemirrorConfigExport(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetConfigExportByID(r.Context(), id)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "export not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/config_exports", err)
		return
	}
	if row.Status != "completed" || !row.S3Key.Valid {
		httpx.WriteError(w, http.StatusConflict, "export not ready")
		return
	}
	var req remirrorConfigExportRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	meta := configbundle.ParseMirrorMeta(row.MirrorMeta)
	dsName := strings.TrimSpace(req.DatasourceName)
	prefix := strings.TrimSpace(req.Prefix)
	if dsName == "" {
		dsName = meta.Requested.DatasourceName
	}
	if prefix == "" {
		prefix = meta.Requested.Prefix
	}
	if dsName == "" {
		httpx.WriteError(w, http.StatusBadRequest, "datasource_name required")
		return
	}
	store := storage.Default()
	if !store.Enabled() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage disabled")
		return
	}
	body, ct, err := store.Get(r.Context(), row.S3Key.String)
	if err != nil {
		httpx.WriteError(w, http.StatusBadGateway, "could not read export object")
		return
	}
	filename := "bundle.tar.gz"
	if row.SecretsMode == string(configbundle.SecretsEncrypted) {
		filename = "bundle.tar.gz.enc"
	}
	objName := row.ID.String() + "/" + filename
	mKey, merr := configbundle.MirrorExportArtifact(r.Context(), queries, dsName, prefix, objName, body, ct)
	meta.Requested = configbundle.MirrorSpec{DatasourceName: dsName, Prefix: prefix}
	if merr != nil {
		meta.Status = "failed"
		meta.Error = merr.Error()
	} else {
		meta.Status = "ok"
		meta.Key = mKey
		meta.Error = ""
	}
	row, err = queries.UpdateConfigExportMirrorMeta(r.Context(), db.UpdateConfigExportMirrorMetaParams{
		ID:         row.ID,
		MirrorMeta: configbundle.MarshalMirrorMeta(meta),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_exports", err)
		return
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action:       "config_export.remirror",
		ResourceType: "config_export",
		ResourceID:   row.ID.String(),
		Summary:      "config export remirror",
		Detail:       map[string]interface{}{"status": meta.Status},
	})
	httpx.WriteJSON(w, http.StatusOK, configExportToResponse(row))
}
