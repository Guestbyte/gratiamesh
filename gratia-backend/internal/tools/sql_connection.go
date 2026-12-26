package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/sqlaccess"

	"github.com/google/uuid"
)

// DirectSQLToolDeps configures Mode B (direct SQL connections) for an agent.
type DirectSQLToolDeps struct {
	Queries       *db.Queries
	AgentID       uuid.UUID
	PIIPolicy     string
	ContextPolicy *contextpolicy.Policy
	HasModeA      bool
}

// DirectSQLTools registers inspect_sql_schema_<slug> and query_sql_connection_<slug>
// for every valid sql_connections binding in ContextPolicy.
func DirectSQLTools(ctx context.Context, deps DirectSQLToolDeps) []agents.Tool {
	if deps.Queries == nil || deps.ContextPolicy == nil || len(deps.ContextPolicy.SQLConnections) == 0 {
		return nil
	}
	var out []agents.Tool
	for _, binding := range deps.ContextPolicy.SQLConnections {
		dsID, err := uuid.Parse(strings.TrimSpace(binding.DatasourceID))
		if err != nil {
			continue
		}
		ds, err := deps.Queries.GetDatasourceByID(ctx, dsID)
		if err != nil || (ds.Kind != "postgres" && ds.Kind != "postgresql") {
			continue
		}
		sqlCfg := sqlaccess.ParseSQLAccessConfig(ds.Config)
		if !sqlCfg.Enabled || len(sqlCfg.AllowedSchemas) == 0 {
			continue
		}
		effectiveSchemas := intersectSchemas(binding.Schemas, sqlCfg.AllowedSchemas)
		if len(effectiveSchemas) == 0 {
			continue
		}
		suffix := sanitizeToolSuffix(ds.Slug)
		if suffix == "" {
			suffix = ds.ID.String()[:8]
		}

		bCopy := binding
		dsCopy := ds
		cfgCopy := sqlCfg
		schemasCopy := effectiveSchemas

		inspectName := "inspect_sql_schema_" + suffix
		queryName := "query_sql_connection_" + suffix

		out = append(out, agents.Tool{
			Name: inspectName,
			Description: fmt.Sprintf("Inspect tables, views, columns, primary/foreign keys, and comments on SQL connection %q (allowed schemas: %s).",
				dsCopy.Name, strings.Join(schemasCopy, ", ")),
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":        "string",
						"description": "Optional schema filter within allowed schemas",
					},
				},
			},
			Run: func(runCtx context.Context, args json.RawMessage) (string, error) {
				var params struct {
					Schema string `json:"schema"`
				}
				_ = json.Unmarshal(args, &params)
				return runInspectSQLSchema(runCtx, dsCopy, cfgCopy, bCopy, schemasCopy, params.Schema), nil
			},
		})

		preferHint := ""
		if deps.HasModeA {
			preferHint = " Prefer query_data_products when the needed data is already available in a certified Data Product."
		}
		out = append(out, agents.Tool{
			Name: queryName,
			Description: fmt.Sprintf("Run a read-only SQL SELECT query directly against SQL connection %q (allowed schemas: %s).%s "+
				"Supports standard SELECT, JOIN, subqueries, GROUP BY, ORDER BY, UNION, LIKE, CAST(... AS ...). "+
				"Does NOT support CTE (WITH), ILIKE, ::cast, comments, or write statements.",
				dsCopy.Name, strings.Join(schemasCopy, ", "), preferHint),
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"sql": map[string]interface{}{
						"type":        "string",
						"description": "Read-only SQL SELECT query within allowed schemas",
					},
				},
				"required": []string{"sql"},
			},
			Run: func(runCtx context.Context, args json.RawMessage) (string, error) {
				var params struct {
					SQL string `json:"sql"`
				}
				if err := json.Unmarshal(args, &params); err != nil {
					return `{"ok":false,"error":{"code":"sql_parse_error","message":"invalid tool arguments"}}`, nil
				}
				return runQuerySQLConnection(runCtx, deps, dsCopy, cfgCopy, bCopy, schemasCopy, queryName, params.SQL), nil
			},
		})
	}
	return out
}

func runInspectSQLSchema(ctx context.Context, ds db.GratiaDatasource, sqlCfg sqlaccess.SQLAccessConfig, binding contextpolicy.SQLConnectionBinding, allowedSchemas []string, schemaFilter string) string {
	targetSchemas := allowedSchemas
	if sf := strings.ToLower(strings.TrimSpace(schemaFilter)); sf != "" {
		found := false
		for _, s := range allowedSchemas {
			if s == sf {
				found = true
				break
			}
		}
		if !found {
			return `{"ok":false,"error":{"code":"sql_schema_not_allowed","message":"requested schema is not allowed"}}`
		}
		targetSchemas = []string{sf}
	}
	introspected, err := loadOrIntrospectSchema(ctx, ds, sqlCfg, targetSchemas)
	if err != nil {
		return `{"ok":false,"error":{"code":"sql_connection_unavailable","message":"failed to inspect SQL schema"}}`
	}
	tableAllow := buildModeBTableAllowlist(binding, allowedSchemas)
	var rels []sqlaccess.IntrospectedRelation
	for _, r := range introspected.Relations {
		if tableAllow != nil && !tableAllow[r.Key()] {
			continue
		}
		rels = append(rels, r)
	}
	b, _ := json.Marshal(map[string]any{
		"datasource": ds.Name,
		"schemas":    targetSchemas,
		"relations":  rels,
	})
	return string(b)
}

func runQuerySQLConnection(ctx context.Context, deps DirectSQLToolDeps, ds db.GratiaDatasource, sqlCfg sqlaccess.SQLAccessConfig, binding contextpolicy.SQLConnectionBinding, allowedSchemas []string, toolName, rawSQL string) string {
	fullCfg, err := datasources.OpenStoredConfigRef(ctx, ds.Config, ds.ConfigSecretEnc, ds.VaultSecretID)
	if err != nil {
		return `{"ok":false,"error":{"code":"sql_connection_unavailable","message":"cannot open datasource credentials"}}`
	}

	introspected, err := loadOrIntrospectSchema(ctx, ds, sqlCfg, allowedSchemas)
	if err != nil {
		return `{"ok":false,"error":{"code":"sql_connection_unavailable","message":"failed to load schema metadata"}}`
	}
	tableCols := introspected.ColumnMap()

	// Governance inheritance (§5.4): load certified sql_query DPs on this Connection
	// so Mode B cannot bypass Mode A PII or RLS.
	certScopeByRel := map[string]*dataproducts.RecordScope{}
	certSchemaByRel := map[string]dataproducts.AttributeSchema{}
	if allDPs, derr := deps.Queries.ListDataProductsFiltered(ctx, db.ListDataProductsFilteredParams{}); derr == nil {
		for _, dp := range allDPs {
			if !dataproducts.IsProductionStatus(dp.Status) || !dataproducts.IsSQLDataProduct(dp) {
				continue
			}
			sc, perr := dataproducts.ParseSQLSourceConfig(dp)
			if perr != nil || sc.DatasourceID != ds.ID.String() {
				continue
			}
			attrSchema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
			scope, serr := dataproducts.BuildRecordScope(ctx, db.Pool, deps.Queries, dp, attrSchema)
			if serr != nil {
				return `{"ok":false,"error":{"code":"sql_rls_unavailable","message":"failed to load inherited data product policy"}}`
			}
			relKey := sc.RelationKey()
			certScopeByRel[relKey] = scope
			certSchemaByRel[relKey] = attrSchema
		}
	}

	denyAllPII := strings.EqualFold(strings.TrimSpace(deps.PIIPolicy), "deny")
	heuristicOn := sqlCfg.HeuristicPIIEnabled()
	piiCols := map[string]map[string]string{}

	for _, rel := range introspected.Relations {
		rk := rel.Key()
		m := map[string]string{}
		if scope, hasCert := certScopeByRel[rk]; hasCert {
			if scope != nil {
				for c, h := range scope.MaskedCols {
					m[c] = h
				}
			}
			if denyAllPII {
				for _, f := range certSchemaByRel[rk].Fields {
					if h := strings.ToLower(strings.TrimSpace(f.PIIHandling)); h == "mask" || h == "redact" || h == "block" {
						if m[strings.ToLower(f.Name)] == "" {
							m[strings.ToLower(f.Name)] = h
						}
					}
				}
			}
		} else if heuristicOn {
			for _, col := range rel.Columns {
				if col.SuggestedPII != "" {
					m[strings.ToLower(col.Name)] = col.SuggestedPII
				}
			}
		}
		if len(m) > 0 {
			piiCols[rk] = m
		}
	}
	// Inherit base-table PII onto views via pg_depend.
	for _, rel := range introspected.Relations {
		if rel.Kind != "view" {
			continue
		}
		rk := rel.Key()
		for _, dep := range rel.DependsOn {
			if basePII, ok := piiCols[dep]; ok {
				if piiCols[rk] == nil {
					piiCols[rk] = map[string]string{}
				}
				for c, h := range basePII {
					if piiCols[rk][c] == "" {
						piiCols[rk][c] = h
					}
				}
			}
		}
	}

	rlsProv := func(relKey string, startArg int) (string, []any, bool) {
		rel, ok := introspected.RelationByKey(relKey)
		if ok && rel.Kind == "view" {
			if sc := certScopeByRel[relKey]; sc != nil && sc.HasRowRules {
				return "", nil, true
			}
			for _, dep := range rel.DependsOn {
				if depSc := certScopeByRel[dep]; depSc != nil && depSc.HasRowRules {
					return "", nil, true
				}
			}
			return "", nil, false
		}
		sc := certScopeByRel[relKey]
		if sc == nil || !sc.HasRowRules {
			return "", nil, false
		}
		pred, args := sc.WhereSQL(startArg)
		return pred, args, false
	}

	agentOv := sqlaccess.AgentSQLOverride{
		StatementTimeoutMs: binding.StatementTimeoutMs,
		MaxRows:            binding.MaxRows,
		MaxResponseBytes:   binding.MaxResponseBytes,
		RatePerMin:         binding.RatePerMin,
	}
	if agentOv.RatePerMin == 0 && deps.ContextPolicy != nil {
		agentOv.RatePerMin = deps.ContextPolicy.SQLRatePerMin
	}
	maxToolChars := 0
	if deps.ContextPolicy != nil {
		agentOv.MaxCallsPerTurn = deps.ContextPolicy.SQLMaxCallsPerTurn
		maxToolChars = deps.ContextPolicy.MaxToolResultChars
	}
	limits := sqlaccess.EffectiveLimits(sqlCfg, agentOv, maxToolChars)
	uid, _ := auth.CurrentUserID(ctx)

	out, _ := sqlaccess.Execute(ctx, sqlaccess.ExecuteRequest{
		Mode:            sqlaccess.ModeDirectConnection,
		ToolName:        toolName,
		DatasourceID:    ds.ID,
		DatasourceName:  ds.Name,
		DecryptedConfig: fullCfg,
		RawSQL:          rawSQL,
		ValidateOpts: sqlaccess.ValidateOptions{
			AllowedSchemas:   allowedSchemas,
			AllowedRelations: buildModeBTableAllowlist(binding, allowedSchemas),
			TableColumns:     tableCols,
			PIICols:          piiCols,
			RLSProvider:      rlsProv,
			MaxRows:          limits.MaxRows,
		},
		Limits:      limits,
		UserRateKey: uid + ":" + deps.AgentID.String(),
		Queries:     deps.Queries,
	})
	return out
}

func loadOrIntrospectSchema(ctx context.Context, ds db.GratiaDatasource, sqlCfg sqlaccess.SQLAccessConfig, schemas []string) (*sqlaccess.IntrospectedSchema, error) {
	if cached, ok := sqlaccess.DefaultSchemaCache.Get(ds.ID, schemas, true); ok {
		return cached, nil
	}
	fullCfg, err := datasources.OpenStoredConfigRef(ctx, ds.Config, ds.ConfigSecretEnc, ds.VaultSecretID)
	if err != nil {
		return nil, err
	}
	limits := sqlaccess.EffectiveLimits(sqlCfg, sqlaccess.AgentSQLOverride{}, 0)
	pool, err := sqlaccess.DefaultPoolManager.GetOrCreate(ctx, ds.ID, fullCfg, limits)
	if err != nil {
		return nil, err
	}
	introspected, err := sqlaccess.IntrospectPostgres(ctx, pool, schemas, true)
	if err != nil {
		return nil, err
	}
	sqlaccess.DefaultSchemaCache.Set(ds.ID, schemas, true, introspected)
	return introspected, nil
}

func intersectSchemas(bindingSchemas, connAllowed []string) []string {
	connSet := map[string]bool{}
	for _, s := range connAllowed {
		connSet[strings.ToLower(strings.TrimSpace(s))] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, s := range bindingSchemas {
		ns := strings.ToLower(strings.TrimSpace(s))
		if ns != "" && connSet[ns] && !seen[ns] && !datasources.IsForbiddenSystemSchema(ns) {
			seen[ns] = true
			out = append(out, ns)
		}
	}
	sort.Strings(out)
	return out
}

func buildModeBTableAllowlist(binding contextpolicy.SQLConnectionBinding, allowedSchemas []string) map[string]bool {
	if len(binding.Tables) == 0 {
		return nil
	}
	out := map[string]bool{}
	for _, t := range binding.Tables {
		nt := strings.ToLower(strings.TrimSpace(t))
		if nt == "" {
			continue
		}
		if strings.Contains(nt, ".") {
			out[nt] = true
		} else {
			for _, s := range allowedSchemas {
				out[s+"."+nt] = true
			}
		}
	}
	return out
}

func sanitizeToolSuffix(slug string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(slug)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == '-' || r == '_' {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}
