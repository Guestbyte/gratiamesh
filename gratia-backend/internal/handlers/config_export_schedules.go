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
	"gratia/internal/knowledgesvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type configExportScheduleRequest struct {
	Name           string                   `json:"name"`
	Enabled        *bool                    `json:"enabled,omitempty"`
	SchedulePreset string                   `json:"schedule_preset"`
	SecretsMode    configbundle.SecretsMode `json:"secrets_mode"`
	Scope          configbundle.Scope       `json:"scope"`
	Mirror         *configbundle.MirrorSpec `json:"mirror,omitempty"`
}

type configExportScheduleResponse struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Enabled        bool            `json:"enabled"`
	SchedulePreset string          `json:"schedule_preset"`
	SecretsMode    string          `json:"secrets_mode"`
	Scope          json.RawMessage `json:"scope"`
	Mirror         json.RawMessage `json:"mirror"`
	NextRunAt      string          `json:"next_run_at,omitempty"`
	LastRunAt      string          `json:"last_run_at,omitempty"`
	LastExportID   string          `json:"last_export_id,omitempty"`
	LastError      string          `json:"last_error,omitempty"`
	CreatedAt      string          `json:"created_at"`
	UpdatedAt      string          `json:"updated_at"`
}

func configExportScheduleToResponse(row db.GratiaConfigExportSchedule) configExportScheduleResponse {
	out := configExportScheduleResponse{
		ID:             row.ID.String(),
		Name:           row.Name,
		Enabled:        row.Enabled,
		SchedulePreset: row.SchedulePreset,
		SecretsMode:    row.SecretsMode,
		Scope:          json.RawMessage(row.Scope),
		Mirror:         json.RawMessage(row.Mirror),
		CreatedAt:      row.CreatedAt.Time.UTC().Format(timeRFC3339),
		UpdatedAt:      row.UpdatedAt.Time.UTC().Format(timeRFC3339),
	}
	if len(out.Scope) == 0 {
		out.Scope = json.RawMessage(`{}`)
	}
	if len(out.Mirror) == 0 {
		out.Mirror = json.RawMessage(`{}`)
	}
	if row.NextRunAt.Valid {
		out.NextRunAt = row.NextRunAt.Time.UTC().Format(timeRFC3339)
	}
	if row.LastRunAt.Valid {
		out.LastRunAt = row.LastRunAt.Time.UTC().Format(timeRFC3339)
	}
	if row.LastExportID.Valid {
		out.LastExportID = row.LastExportID.UUID.String()
	}
	if row.LastError.Valid {
		out.LastError = row.LastError.String
	}
	return out
}

func validateSchedulePreset(p string) bool {
	switch p {
	case "15m", "1h", "6h", "24h":
		return true
	default:
		return false
	}
}

// CreateConfigExportSchedule POST /api/v1/admin/config-export-schedules
func CreateConfigExportSchedule(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	user, ok := requireAdmin(w, r, queries)
	if !ok {
		return
	}
	var req configExportScheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	if !validateSchedulePreset(req.SchedulePreset) {
		httpx.WriteError(w, http.StatusBadRequest, "schedule_preset must be 15m, 1h, 6h, or 24h")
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
	if mode == configbundle.SecretsEncrypted && configbundle.ScheduleEncryptionPassphrase() == "" {
		httpx.WriteError(w, http.StatusBadRequest, "encrypted schedules require GRATIA_EXPORT_PASSPHRASE on the server")
		return
	}
	if _, err := configbundle.NormalizeScope(req.Scope); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	scopeJSON, _ := json.Marshal(req.Scope)
	mirrorJSON := []byte("{}")
	if req.Mirror != nil {
		mirrorJSON, _ = json.Marshal(req.Mirror)
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	next := knowledgesvc.ComputeNextSyncAt(req.SchedulePreset)
	row, err := queries.CreateConfigExportSchedule(r.Context(), db.CreateConfigExportScheduleParams{
		Name:           req.Name,
		Enabled:        enabled,
		SchedulePreset: req.SchedulePreset,
		SecretsMode:    string(mode),
		Scope:          scopeJSON,
		Mirror:         mirrorJSON,
		NextRunAt:      next,
		ActorUserID:    uuid.NullUUID{UUID: user.ID, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_export_schedules", err)
		return
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action:       "config_export_schedule.created",
		ResourceType: "config_export_schedule",
		ResourceID:   row.ID.String(),
		Summary:      "config export schedule created",
	})
	httpx.WriteJSON(w, http.StatusCreated, configExportScheduleToResponse(row))
}

// ListConfigExportSchedules GET /api/v1/admin/config-export-schedules
func ListConfigExportSchedules(w http.ResponseWriter, r *http.Request) {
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
	rows, err := queries.ListConfigExportSchedules(r.Context(), db.ListConfigExportSchedulesParams{Limit: limit, Offset: offset})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_export_schedules", err)
		return
	}
	total, _ := queries.CountConfigExportSchedules(r.Context())
	items := make([]configExportScheduleResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, configExportScheduleToResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]interface{}{
		"schedules": items,
		"total":     total,
		"limit":     limit,
		"offset":    offset,
	})
}

// GetConfigExportSchedule GET /api/v1/admin/config-export-schedules/{id}
func GetConfigExportSchedule(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := queries.GetConfigExportScheduleByID(r.Context(), id)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "schedule not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/config_export_schedules", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, configExportScheduleToResponse(row))
}

// UpdateConfigExportSchedule PATCH /api/v1/admin/config-export-schedules/{id}
func UpdateConfigExportSchedule(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := queries.GetConfigExportScheduleByID(r.Context(), id)
	if err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteError(w, http.StatusNotFound, "schedule not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/config_export_schedules", err)
		return
	}
	var req configExportScheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = existing.Name
	}
	preset := req.SchedulePreset
	if preset == "" {
		preset = existing.SchedulePreset
	}
	if !validateSchedulePreset(preset) {
		httpx.WriteError(w, http.StatusBadRequest, "schedule_preset must be 15m, 1h, 6h, or 24h")
		return
	}
	mode := req.SecretsMode
	if mode == "" {
		mode = configbundle.SecretsMode(existing.SecretsMode)
	}
	if mode == configbundle.SecretsEncrypted && configbundle.ScheduleEncryptionPassphrase() == "" {
		httpx.WriteError(w, http.StatusBadRequest, "encrypted schedules require GRATIA_EXPORT_PASSPHRASE on the server")
		return
	}
	scopeJSON := existing.Scope
	if len(req.Scope.Include) > 0 || len(req.Scope.Exclude) > 0 || req.Scope.Filters != nil {
		if _, err := configbundle.NormalizeScope(req.Scope); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		scopeJSON, _ = json.Marshal(req.Scope)
	}
	mirrorJSON := existing.Mirror
	if req.Mirror != nil {
		mirrorJSON, _ = json.Marshal(req.Mirror)
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	next := existing.NextRunAt
	if preset != existing.SchedulePreset || (req.Enabled != nil && *req.Enabled && !existing.Enabled) {
		next = knowledgesvc.ComputeNextSyncAt(preset)
	}
	if !enabled {
		next = pgtype.Timestamptz{}
	}
	row, err := queries.UpdateConfigExportSchedule(r.Context(), db.UpdateConfigExportScheduleParams{
		ID:             id,
		Name:           name,
		Enabled:        enabled,
		SchedulePreset: preset,
		SecretsMode:    string(mode),
		Scope:          scopeJSON,
		Mirror:         mirrorJSON,
		NextRunAt:      next,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/config_export_schedules", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, configExportScheduleToResponse(row))
}

// DeleteConfigExportSchedule DELETE /api/v1/admin/config-export-schedules/{id}
func DeleteConfigExportSchedule(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := queries.DeleteConfigExportSchedule(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/config_export_schedules", err)
		return
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action:       "config_export_schedule.deleted",
		ResourceType: "config_export_schedule",
		ResourceID:   id.String(),
		Summary:      "config export schedule deleted",
	})
	w.WriteHeader(http.StatusNoContent)
}
