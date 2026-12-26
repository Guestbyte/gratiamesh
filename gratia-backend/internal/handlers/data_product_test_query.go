package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/sqlaccess"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestSQLDataProductQuery(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pid, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid data product id")
		return
	}
	var req struct {
		SQL   string `json:"sql,omitempty"`
		Limit int    `json:"limit,omitempty"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 5
	}

	q := db.New(db.Pool)
	dp, err := dataproducts.LoadPolicyDP(ctx, q, pid)
	if err != nil {
		if errors.Is(err, dataproducts.ErrPolicyRestricted) {
			httpx.WriteError(w, http.StatusForbidden, "resource restricted")
			return
		}
		httpx.WriteError(w, http.StatusNotFound, "data product not found")
		return
	}
	srcCfg, err := dataproducts.ParseSQLSourceConfig(dp)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	dsID, err := srcCfg.DatasourceUUID()
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid datasource_id in source_config")
		return
	}
	ds, err := q.GetDatasourceByID(ctx, dsID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "linked datasource not found")
		return
	}
	fullCfg, err := datasources.OpenStoredConfigRef(ctx, ds.Config, ds.ConfigSecretEnc, ds.VaultSecretID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "cannot open datasource credentials")
		return
	}

	attrSchema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	scope, serr := dataproducts.BuildRecordScope(ctx, db.Pool, q, dp, attrSchema)
	if serr != nil {
		httpx.WriteInternalError(w, "handlers/dp-test-query", serr)
		return
	}

	relKey := srcCfg.RelationKey()
	cols := make([]string, 0, len(attrSchema.Fields))
	nonBlockedCols := make([]string, 0, len(attrSchema.Fields))
	piiCols := map[string]string{}
	for _, f := range attrSchema.Fields {
		lc := strings.ToLower(f.Name)
		cols = append(cols, lc)
		h := ""
		if scope != nil {
			h = scope.MaskedCols[lc]
		}
		if h != "" {
			piiCols[lc] = h
		}
		if h != "block" {
			nonBlockedCols = append(nonBlockedCols, mysqlQuoteIdent(lc))
		}
	}

	rawSQL := strings.TrimSpace(req.SQL)
	if rawSQL == "" {
		rawSQL = defaultSQLDPPreview(srcCfg.Schema, srcCfg.Relation, nonBlockedCols, req.Limit)
	}

	sqlCfg := sqlaccess.ParseSQLAccessConfig(ds.Config)
	limits := sqlaccess.EffectiveLimits(sqlCfg, sqlaccess.AgentSQLOverride{MaxRows: req.Limit}, 0)

	var rlsProv sqlaccess.RLSProvider
	if scope != nil && scope.HasRowRules {
		rlsProv = func(rel string, startArg int) (string, []any, bool) {
			if rel != relKey {
				return "", nil, false
			}
			if srcCfg.RelationKind == "view" {
				return "", nil, true
			}
			pred, args := scope.WhereSQL(startArg)
			return pred, args, false
		}
	}

	uid, _ := auth.CurrentUserID(ctx)
	out, meta := sqlaccess.Execute(ctx, sqlaccess.ExecuteRequest{
		Mode:            sqlaccess.ModeDataProduct,
		ToolName:        "test_query",
		DatasourceID:    ds.ID,
		DatasourceName:  ds.Name,
		DecryptedConfig: fullCfg,
		RawSQL:          rawSQL,
		ValidateOpts: sqlaccess.ValidateOptions{
			AllowedSchemas:   []string{srcCfg.Schema},
			AllowedRelations: map[string]bool{relKey: true},
			TableColumns:     map[string][]string{relKey: cols},
			PIICols:          map[string]map[string]string{relKey: piiCols},
			RLSProvider:      rlsProv,
			MaxRows:          limits.MaxRows,
		},
		Limits:         limits,
		UserRateKey:    uid + ":test_query",
		DataProductIDs: []string{dp.Name},
	})

	rawJSON := out
	if idx := strings.IndexByte(out, '\n'); idx >= 0 && strings.HasPrefix(out, "[untrusted_sql_result") {
		rawJSON = out[idx+1:]
		if end := strings.LastIndex(rawJSON, "\n[/untrusted_sql_result]"); end >= 0 {
			rawJSON = rawJSON[:end]
		}
	}
	var parsed any
	_ = json.Unmarshal([]byte(rawJSON), &parsed)
	status := http.StatusOK
	if meta != nil && meta.ErrorCode != "" {
		status = http.StatusBadRequest
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"result": parsed,
		"trace":  meta,
	})
}

// mysqlQuoteIdent backtick-quotes an identifier: xwb1989/sqlparser (MySQL dialect)
// reads double quotes as string literals, so "col" would become a constant.
func mysqlQuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// defaultSQLDPPreview builds the preview query used when test-query gets no SQL.
// cols must already be quoted with mysqlQuoteIdent.
func defaultSQLDPPreview(schema, relation string, cols []string, limit int) string {
	selectList := "*"
	if len(cols) > 0 {
		selectList = strings.Join(cols, ", ")
	}
	return fmt.Sprintf("SELECT %s FROM %s.%s LIMIT %d", selectList, mysqlQuoteIdent(schema), mysqlQuoteIdent(relation), limit)
}

// QuerySQLDataProduct POST /api/v1/data-products/{id}/query
// Strictly read-only governed query over source_type='sql_query' Data Products.
func QuerySQLDataProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid data product id")
		return
	}
	var req struct {
		SQL   string `json:"sql,omitempty"`
		Limit int    `json:"limit,omitempty"`
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxRecordBodyBytes)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large (max 1 MiB)")
				return
			}
			httpx.WriteError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}
	if req.Limit <= 0 || req.Limit > 500 {
		req.Limit = 50
	}

	q := db.New(db.Pool)
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "data product not found")
		return
	}
	if !requireDPReadAccess(w, r, q, dp) || !requireDPProduction(w, dp) || !requireDPConsumptionAllowed(w, dp) {
		return
	}
	if dp.SourceType != "sql_query" {
		httpx.WriteError(w, http.StatusBadRequest, "data product is not a sql_query source")
		return
	}
	parsed, meta, status, errMsg := runSQLDataProductQuery(ctx, q, dp, req.SQL, req.Limit, "dp_query")
	if errMsg != "" {
		httpx.WriteError(w, status, errMsg)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.sql.query", ResourceType: "data_product",
		ResourceID: id.String(), Summary: "governed sql data product query",
		Detail: map[string]any{"limit": req.Limit},
	})
	httpx.WriteJSON(w, status, map[string]any{
		"result": parsed,
		"trace":  meta,
	})
}

func runSQLDataProductQuery(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct, rawSQLInput string, limit int, toolName string) (any, any, int, string) {
	srcCfg, err := dataproducts.ParseSQLSourceConfig(dp)
	if err != nil {
		return nil, nil, http.StatusBadRequest, err.Error()
	}
	dsID, err := srcCfg.DatasourceUUID()
	if err != nil {
		return nil, nil, http.StatusBadRequest, "invalid datasource_id in source_config"
	}
	ds, err := q.GetDatasourceByID(ctx, dsID)
	if err != nil {
		return nil, nil, http.StatusNotFound, "linked datasource not found"
	}
	fullCfg, err := datasources.OpenStoredConfigRef(ctx, ds.Config, ds.ConfigSecretEnc, ds.VaultSecretID)
	if err != nil {
		return nil, nil, http.StatusBadRequest, "cannot open datasource credentials"
	}
	attrSchema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	scope, serr := dataproducts.BuildRecordScope(ctx, db.Pool, q, dp, attrSchema)
	if serr != nil {
		return nil, nil, http.StatusInternalServerError, "failed to build record scope"
	}
	relKey := srcCfg.RelationKey()
	cols := make([]string, 0, len(attrSchema.Fields))
	nonBlockedCols := make([]string, 0, len(attrSchema.Fields))
	piiCols := map[string]string{}
	for _, f := range attrSchema.Fields {
		lc := strings.ToLower(f.Name)
		cols = append(cols, lc)
		h := ""
		if scope != nil {
			h = scope.MaskedCols[lc]
		}
		if h != "" {
			piiCols[lc] = h
		}
		if h != "block" {
			nonBlockedCols = append(nonBlockedCols, mysqlQuoteIdent(lc))
		}
	}
	rawSQL := strings.TrimSpace(rawSQLInput)
	if rawSQL == "" {
		rawSQL = defaultSQLDPPreview(srcCfg.Schema, srcCfg.Relation, nonBlockedCols, limit)
	}
	sqlCfg := sqlaccess.ParseSQLAccessConfig(ds.Config)
	limits := sqlaccess.EffectiveLimits(sqlCfg, sqlaccess.AgentSQLOverride{MaxRows: limit}, 0)
	var rlsProv sqlaccess.RLSProvider
	if scope != nil && scope.HasRowRules {
		rlsProv = func(rel string, startArg int) (string, []any, bool) {
			if rel != relKey {
				return "", nil, false
			}
			if srcCfg.RelationKind == "view" {
				return "", nil, true
			}
			pred, args := scope.WhereSQL(startArg)
			return pred, args, false
		}
	}
	uid, _ := auth.CurrentUserID(ctx)
	out, meta := sqlaccess.Execute(ctx, sqlaccess.ExecuteRequest{
		Mode:            sqlaccess.ModeDataProduct,
		ToolName:        toolName,
		DatasourceID:    ds.ID,
		DatasourceName:  ds.Name,
		DecryptedConfig: fullCfg,
		RawSQL:          rawSQL,
		ValidateOpts: sqlaccess.ValidateOptions{
			AllowedSchemas:   []string{srcCfg.Schema},
			AllowedRelations: map[string]bool{relKey: true},
			TableColumns:     map[string][]string{relKey: cols},
			PIICols:          map[string]map[string]string{relKey: piiCols},
			RLSProvider:      rlsProv,
			MaxRows:          limits.MaxRows,
		},
		Limits:         limits,
		UserRateKey:    uid + ":" + toolName,
		DataProductIDs: []string{dp.Name},
	})
	rawJSON := out
	if idx := strings.IndexByte(out, '\n'); idx >= 0 && strings.HasPrefix(out, "[untrusted_sql_result") {
		rawJSON = out[idx+1:]
		if end := strings.LastIndex(rawJSON, "\n[/untrusted_sql_result]"); end >= 0 {
			rawJSON = rawJSON[:end]
		}
	}
	var parsed any
	_ = json.Unmarshal([]byte(rawJSON), &parsed)
	status := http.StatusOK
	if meta != nil && meta.ErrorCode != "" {
		status = http.StatusBadRequest
	}
	return parsed, meta, status, ""
}
