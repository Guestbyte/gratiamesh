package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/slugutil"
	"gratia/internal/sqlaccess"

	"github.com/google/uuid"
)

func init() {
	register("datasources.get", actionGetDatasource)
	register("datasources.create", actionCreateDatasource)
	register("datasources.update", actionUpdateDatasource)
	register("datasources.delete", actionDeleteDatasource)
	register("datasources.probe", actionProbeDatasource)
	register("datasources.discover_dp", actionDiscoverDatasourceDP)
}

func actionGetDatasource(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	ds, err := resolveDatasource(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	return encodeJSON(datasourceSummary(ds))
}

func actionCreateDatasource(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name    string          `json:"name"`
		Slug    string          `json:"slug"`
		Kind    string          `json:"kind"`
		Config    json.RawMessage `json:"config"`
		SQLAccess json.RawMessage `json:"sql_access"`
		Confirm   bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "datasources.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	kind := strings.TrimSpace(params.Kind)
	if name == "" || kind == "" {
		return "", fmt.Errorf("name and kind are required")
	}
	slug := strings.TrimSpace(params.Slug)
	if slug == "" {
		slug = slugutil.FromName(name, "datasource")
	} else {
		slug = slugutil.Normalize(slug, "datasource")
	}
	cfg := params.Config
	if len(cfg) == 0 || string(cfg) == "null" {
		cfg = []byte("{}")
	}
	publicCfg, secretEnc, serr := datasources.SaveStoredConfig(cfg)
	if serr != nil {
		return "", fmt.Errorf("cannot seal datasource credentials")
	}
	created, err := queries.CreateDatasource(ctx, db.CreateDatasourceParams{
		Name: name, Slug: slug, Kind: kind, Config: publicCfg, Status: "unknown", ConfigSecretEnc: secretEnc,
	})
	if err != nil {
		return "", fmt.Errorf("create datasource: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "datasource",
		ResourceID: created.ID.String(), ResourceName: created.Name,
		Summary: "created datasource via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"created": true, "datasource": datasourceSummary(created)})
}

func actionUpdateDatasource(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string          `json:"id"`
		Name    string          `json:"name"`
		NewName *string         `json:"new_name"`
		Slug    *string         `json:"slug"`
		Kind    *string         `json:"kind"`
		Config    json.RawMessage `json:"config"`
		SQLAccess json.RawMessage `json:"sql_access"`
		Confirm   bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "datasources.update"); err != nil {
		return "", err
	}
	existing, err := resolveDatasource(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	name := existing.Name
	if params.NewName != nil {
		n := strings.TrimSpace(*params.NewName)
		if n == "" {
			return "", fmt.Errorf("new_name cannot be empty")
		}
		name = n
	}
	kind := existing.Kind
	if params.Kind != nil && strings.TrimSpace(*params.Kind) != "" {
		kind = strings.TrimSpace(*params.Kind)
	}
	slug := existing.Slug
	if params.Slug != nil && strings.TrimSpace(*params.Slug) != "" {
		slug = slugutil.Normalize(*params.Slug, "datasource")
	}
	cfg := existing.Config
	secretEnc := existing.ConfigSecretEnc
	hasCfg := len(params.Config) > 0 && string(params.Config) != "null"
	hasSQL := len(params.SQLAccess) > 0 && string(params.SQLAccess) != "null"
	if hasCfg || hasSQL {
		opened, oerr := datasources.OpenStoredConfigRef(ctx, existing.Config, existing.ConfigSecretEnc, existing.VaultSecretID)
		if oerr != nil {
			return "", fmt.Errorf("cannot open stored credentials")
		}
		var incoming []byte
		if hasCfg {
			incoming = params.Config
		} else {
			incoming = existing.Config
		}
		if hasSQL {
			var m map[string]json.RawMessage
			if len(incoming) > 0 {
				_ = json.Unmarshal(incoming, &m)
			}
			if m == nil {
				m = map[string]json.RawMessage{}
			}
			m["sql_access"] = params.SQLAccess
			if b, err := json.Marshal(m); err == nil {
				incoming = b
			}
		}
		merged, merr := datasources.MergeSecrets(incoming, opened)
		if merr != nil {
			return "", fmt.Errorf("invalid config: %w", merr)
		}
		publicCfg, enc, serr := datasources.SaveStoredConfig(merged)
		if serr != nil {
			return "", fmt.Errorf("cannot seal datasource credentials")
		}
		cfg = publicCfg
		secretEnc = enc
	}
	updated, err := queries.UpdateDatasource(ctx, db.UpdateDatasourceParams{
		ID: existing.ID, Name: name, Slug: slug, Kind: kind, Config: cfg, Status: existing.Status, ConfigSecretEnc: secretEnc,
	})
	if err != nil {
		return "", fmt.Errorf("update datasource: %w", err)
	}
	sqlaccess.DefaultPoolManager.Invalidate(existing.ID)
	sqlaccess.DefaultSchemaCache.Invalidate(existing.ID)
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "datasource",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "updated datasource via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "datasource": datasourceSummary(updated)})
}

func actionDeleteDatasource(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "datasources.delete"); err != nil {
		return "", err
	}
	existing, err := resolveDatasource(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteDatasource(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete datasource: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "datasource",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted datasource via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"deleted": true,
		"id":      existing.ID.String(),
		"name":    existing.Name,
	})
}

func actionProbeDatasource(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "datasources.probe"); err != nil {
		return "", err
	}
	existing, err := resolveDatasource(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	probeCfg, oerr := datasources.OpenStoredConfigRef(ctx, existing.Config, existing.ConfigSecretEnc, existing.VaultSecretID)
	if oerr != nil {
		return "", fmt.Errorf("cannot open stored credentials")
	}
	result := datasources.Probe(ctx, existing.Kind, probeCfg)
	status := "ok"
	errMsg := ""
	if !result.OK {
		status = "error"
		errMsg = result.Message
	}
	_ = queries.UpdateDatasourceProbeResult(ctx, db.UpdateDatasourceProbeResultParams{
		ID:             existing.ID,
		Status:         status,
		LastProbeError: pgText(errMsg),
	})
	out := map[string]interface{}{
		"id":      existing.ID.String(),
		"name":    existing.Name,
		"kind":    existing.Kind,
		"status":  status,
		"ok":      result.OK,
		"message": result.Message,
	}
	if errMsg != "" {
		out["error"] = truncate(errMsg, 500)
	}
	return encodeJSON(out)
}


func actionDiscoverDatasourceDP(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		Schemas      []string `json:"schemas"`
		IncludeViews *bool    `json:"include_views"`
		DryRun       bool     `json:"dry_run"`
		Confirm      bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if !params.DryRun {
		if err := requireConfirm(params.Confirm, "datasources.discover_dp"); err != nil {
			return "", err
		}
	}
	existing, err := resolveDatasource(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	includeViews := true
	if params.IncludeViews != nil {
		includeViews = *params.IncludeViews
	}
	res, err := sqlaccess.DiscoverSQLDataProducts(ctx, queries, existing, sqlaccess.DiscoverSQLOptions{
		Schemas:      params.Schemas,
		IncludeViews: includeViews,
		DryRun:       params.DryRun,
	})
	if err != nil {
		return "", err
	}
	return encodeJSON(res)
}

func resolveDatasource(ctx context.Context, queries *db.Queries, idStr, name string) (db.GratiaDatasource, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return db.GratiaDatasource{}, fmt.Errorf("invalid id")
		}
		ds, err := queries.GetDatasourceByID(ctx, id)
		if err != nil {
			return db.GratiaDatasource{}, fmt.Errorf("datasource not found")
		}
		return ds, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return db.GratiaDatasource{}, fmt.Errorf("provide id or name")
	}
	rows, err := queries.ListDatasources(ctx)
	if err != nil {
		return db.GratiaDatasource{}, err
	}
	for _, d := range rows {
		if d.Name == name {
			return d, nil
		}
	}
	return db.GratiaDatasource{}, fmt.Errorf("datasource not found")
}

func datasourceSummary(ds db.GratiaDatasource) map[string]interface{} {
	out := map[string]interface{}{
		"id":     ds.ID.String(),
		"name":   ds.Name,
		"slug":   ds.Slug,
		"kind":   ds.Kind,
		"status": ds.Status,
	}
	if cfg := datasources.RedactConfigJSON(ds.Config); len(cfg) > 0 {
		var parsed interface{}
		if json.Unmarshal(cfg, &parsed) == nil {
			out["config"] = parsed
		}
	}
	if ds.LastProbeError.Valid && ds.LastProbeError.String != "" {
		out["lastProbeError"] = truncate(ds.LastProbeError.String, 500)
	}
	if ds.UpdatedAt.Valid {
		out["updatedAt"] = ds.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}
