package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/audit"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/metrics"
	"gratia/internal/slugutil"
	"gratia/internal/sqlaccess"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CreateDatasourceRequest struct {
	Name   string          `json:"name"`
	Slug   string          `json:"slug,omitempty"`
	Kind   string          `json:"kind"`
	Config json.RawMessage `json:"config,omitempty"`
}

func ListDatasources(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	rows, err := queries.ListDatasources(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/datasources", err)
		return
	}

	writeDatasourcesJSON(w, rows)
}

func CreateDatasource(w http.ResponseWriter, r *http.Request) {
	var req CreateDatasourceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	publicCfg, secretEnc, serr := datasources.SaveStoredConfig(req.Config)
	if serr != nil {
		httpx.WriteError(w, http.StatusBadRequest, "cannot seal datasource credentials")
		return
	}
	ds, err := queries.CreateDatasource(ctx, db.CreateDatasourceParams{
		Name:            req.Name,
		Slug:            resolveDatasourceSlug(req.Slug, req.Name),
		Kind:            req.Kind,
		Config:          publicCfg,
		Status:          "unknown",
		ConfigSecretEnc: secretEnc,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/datasources", err)
		return
	}

	writeDatasourceJSON(w, http.StatusCreated, ds)
}

func GetDatasource(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	ds, err := queries.GetDatasourceByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	writeDatasourceJSON(w, http.StatusOK, ds)
}

func UpdateDatasource(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req CreateDatasourceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	existing, err := queries.GetDatasourceByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	existingFull, oerr := datasources.OpenStoredConfigRef(r.Context(), existing.Config, existing.ConfigSecretEnc, existing.VaultSecretID)
	if oerr != nil {
		httpx.WriteError(w, http.StatusBadRequest, "cannot open stored credentials")
		return
	}
	merged, err := datasources.MergeSecrets(req.Config, existingFull)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid config")
		return
	}
	publicCfg, secretEnc, serr := datasources.SaveStoredConfig(merged)
	if serr != nil {
		httpx.WriteError(w, http.StatusBadRequest, "cannot seal datasource credentials")
		return
	}

	kind := req.Kind
	if kind == "" {
		kind = existing.Kind
	}

	slug := existing.Slug
	if s := strings.TrimSpace(req.Slug); s != "" {
		slug = slugutil.Normalize(s, "datasource")
	}

	ds, err := queries.UpdateDatasource(ctx, db.UpdateDatasourceParams{
		ID:              id,
		Name:            req.Name,
		Slug:            slug,
		Kind:            kind,
		Config:          publicCfg,
		Status:          existing.Status,
		ConfigSecretEnc: secretEnc,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/datasources", err)
		return
	}

	sqlaccess.DefaultPoolManager.Invalidate(id)
	sqlaccess.DefaultSchemaCache.Invalidate(id)
	oldSQL := sqlaccess.ParseSQLAccessConfig(existing.Config)
	newSQL := sqlaccess.ParseSQLAccessConfig(ds.Config)
	if oldSQL.Enabled != newSQL.Enabled || strings.Join(oldSQL.AllowedSchemas, ",") != strings.Join(newSQL.AllowedSchemas, ",") || oldSQL.MaxRows != newSQL.MaxRows || oldSQL.RatePerMin != newSQL.RatePerMin {
		audit.Record(ctx, queries, audit.Event{
			Action:       "datasource.sql_access_updated",
			ResourceType: "datasource",
			ResourceID:   id.String(),
			ResourceName: ds.Name,
			Summary:      "Updated datasource SQL access settings",
			Detail: map[string]interface{}{
				"enabled":         newSQL.Enabled,
				"allowed_schemas": newSQL.AllowedSchemas,
				"max_rows":        newSQL.MaxRows,
				"rate_per_min":    newSQL.RatePerMin,
			},
		})
	}
	writeDatasourceJSON(w, http.StatusOK, ds)
}

func DeleteDatasource(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	if err := queries.DeleteDatasource(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/datasources", err)
		return
	}

	sqlaccess.DefaultPoolManager.Invalidate(id)
	sqlaccess.DefaultSchemaCache.Invalidate(id)
	w.WriteHeader(http.StatusNoContent)
}

func ProbeDatasource(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	ds, err := queries.GetDatasourceByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	start := time.Now()
	probeCfg, oerr := datasources.OpenStoredConfigRef(r.Context(), ds.Config, ds.ConfigSecretEnc, ds.VaultSecretID)
	if oerr != nil {
		httpx.WriteError(w, http.StatusBadRequest, "cannot open stored credentials")
		return
	}
	sqlaccess.DefaultSchemaCache.Invalidate(id)
	result := datasources.Probe(ctx, ds.Kind, probeCfg)
	metrics.ObserveDatasourceProbe(ds.Kind, result.OK, time.Since(start))
	status := "connected"
	if !result.OK {
		status = "error"
	}
	msg := pgtype.Text{String: result.Message, Valid: result.Message != ""}
	if !result.OK {
		msg = pgtype.Text{String: result.Message, Valid: true}
	}
	_ = queries.UpdateDatasourceProbeResult(ctx, db.UpdateDatasourceProbeResultParams{
		ID: id, Status: status, LastProbeError: msg,
	})
	if !result.OK {
		alerts.MaybeDatasourceProbeFailed(ctx, queries, id, ds.Name, ds.Kind, result.Message)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func resolveDatasourceSlug(explicit, name string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return slugutil.Normalize(s, "datasource")
	}
	return slugutil.FromName(name, "datasource")
}
