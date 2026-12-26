package tools

import (
	"context"
	"encoding/json"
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

// SQLDataProductToolDeps configures Mode A (query_data_products) for an agent.
type SQLDataProductToolDeps struct {
	Queries        *db.Queries
	AgentID        uuid.UUID
	DataProductIDs []uuid.UUID
	PIIPolicy      string // allow | deny
	ContextPolicy  *contextpolicy.Policy
}

type boundSQLDP struct {
	dp     db.GratiaDataProduct
	srcCfg dataproducts.SQLSourceConfig
	dsID   uuid.UUID
	schema dataproducts.AttributeSchema
}

// SQLDataProductTools returns query_data_products when the agent has at least one
// visible certified (production|published) sql_query data product.
func SQLDataProductTools(ctx context.Context, deps SQLDataProductToolDeps) []agents.Tool {
	if deps.Queries == nil || len(deps.DataProductIDs) == 0 {
		return nil
	}
	dps, err := deps.Queries.ListDataProductsByIDs(ctx, deps.DataProductIDs)
	if err != nil || len(dps) == 0 {
		return nil
	}
	var sqlDPs []boundSQLDP
	for _, dp := range dps {
		if !dataproducts.IsProductionStatus(dp.Status) || !dataproducts.IsSQLDataProduct(dp) {
			continue
		}
		srcCfg, err := dataproducts.ParseSQLSourceConfig(dp)
		if err != nil {
			continue
		}
		dsID, err := srcCfg.DatasourceUUID()
		if err != nil {
			continue
		}
		attrSchema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
		sqlDPs = append(sqlDPs, boundSQLDP{dp: dp, srcCfg: srcCfg, dsID: dsID, schema: attrSchema})
	}
	if len(sqlDPs) == 0 {
		return nil
	}

	relNames := make([]string, 0, len(sqlDPs))
	for _, b := range sqlDPs {
		relNames = append(relNames, b.srcCfg.RelationKey())
	}
	sort.Strings(relNames)

	return []agents.Tool{{
		Name: "query_data_products",
		Description: "Run a read-only SQL SELECT query against certified SQL Data Products bound to this agent " +
			"(allowed relations: " + strings.Join(relNames, ", ") + "). " +
			"Call list_certified_objects first to inspect exact columns, glossary terms, and foreign keys. " +
			"Supports standard SELECT, JOIN, subqueries, GROUP BY, ORDER BY, UNION, LIKE, CAST(... AS ...). " +
			"Does NOT support CTE (WITH), ILIKE, ::cast, comments, or write statements.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"sql": map[string]interface{}{
					"type":        "string",
					"description": "Read-only SQL SELECT query referencing only certified data product relations",
				},
				"datasource_id": map[string]interface{}{
					"type":        "string",
					"description": "Optional datasource UUID when bound SQL data products span multiple connections",
				},
			},
			"required": []string{"sql"},
		},
		Run: func(runCtx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				SQL          string `json:"sql"`
				DatasourceID string `json:"datasource_id"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return `{"ok":false,"error":{"code":"sql_parse_error","message":"invalid tool arguments"}}`, nil
			}
			return runQueryDataProducts(runCtx, deps, sqlDPs, params.SQL, params.DatasourceID), nil
		},
	}}
}

func runQueryDataProducts(ctx context.Context, deps SQLDataProductToolDeps, allBound []boundSQLDP, rawSQL, requestedDS string) string {
	// Group bound DPs by datasource_id (a single SQL query runs against one Connection).
	byDS := map[uuid.UUID][]boundSQLDP{}
	for _, b := range allBound {
		if refusal, ok := contractRefusal(b.dp, "query_data_products"); ok {
			return refusal
		}
		byDS[b.dsID] = append(byDS[b.dsID], b)
	}

	var targetDS uuid.UUID
	if requestedDS != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(requestedDS))
		if err != nil || len(byDS[parsed]) == 0 {
			return `{"ok":false,"error":{"code":"sql_connection_unavailable","message":"requested datasource has no bound certified SQL data products"}}`
		}
		targetDS = parsed
	} else if len(byDS) == 1 {
		for id := range byDS {
			targetDS = id
		}
	} else {
		// Pick the datasource whose relation names appear in rawSQL.
		lowerSQL := strings.ToLower(rawSQL)
		var matched []uuid.UUID
		for id, list := range byDS {
			for _, b := range list {
				if strings.Contains(lowerSQL, b.srcCfg.Relation) {
					matched = append(matched, id)
					break
				}
			}
		}
		if len(matched) == 1 {
			targetDS = matched[0]
		} else {
			return `{"ok":false,"error":{"code":"sql_connection_unavailable","message":"multiple SQL connections are bound; specify datasource_id or query one connection at a time"}}`
		}
	}

	ds, err := deps.Queries.GetDatasourceByID(ctx, targetDS)
	if err != nil {
		return `{"ok":false,"error":{"code":"sql_connection_unavailable","message":"linked SQL connection not found"}}`
	}
	fullCfg, err := datasources.OpenStoredConfigRef(ctx, ds.Config, ds.ConfigSecretEnc, ds.VaultSecretID)
	if err != nil {
		return `{"ok":false,"error":{"code":"sql_connection_unavailable","message":"cannot open datasource credentials"}}`
	}

	group := byDS[targetDS]
	allowedSchemasMap := map[string]bool{}
	allowedRels := map[string]bool{}
	tableCols := map[string][]string{}
	piiCols := map[string]map[string]string{}
	scopesByRel := map[string]*dataproducts.RecordScope{}
	boundByRel := map[string]boundSQLDP{}
	dpNames := make([]string, 0, len(group))

	denyAllPII := strings.EqualFold(strings.TrimSpace(deps.PIIPolicy), "deny")
	for _, b := range group {
		relKey := b.srcCfg.RelationKey()
		allowedSchemasMap[b.srcCfg.Schema] = true
		allowedRels[relKey] = true
		boundByRel[relKey] = b
		dpNames = append(dpNames, b.dp.Name)

		cols := make([]string, 0, len(b.schema.Fields))
		for _, f := range b.schema.Fields {
			cols = append(cols, strings.ToLower(f.Name))
		}
		tableCols[relKey] = cols

		scope, serr := dataproducts.BuildRecordScope(ctx, db.Pool, deps.Queries, b.dp, b.schema)
		if serr != nil {
			return `{"ok":false,"error":{"code":"sql_rls_unavailable","message":"failed to compile data product security policy"}}`
		}
		scopesByRel[relKey] = scope
		relPII := map[string]string{}
		if scope != nil {
			for c, h := range scope.MaskedCols {
				relPII[c] = h
			}
		}
		if denyAllPII {
			for _, f := range b.schema.Fields {
				if h := strings.ToLower(strings.TrimSpace(f.PIIHandling)); h == "mask" || h == "redact" || h == "block" {
					if relPII[strings.ToLower(f.Name)] == "" {
						relPII[strings.ToLower(f.Name)] = h
					}
				}
			}
		}
		if len(relPII) > 0 {
			piiCols[relKey] = relPII
		}
	}

	// View PII inheritance from base tables via depends_on (§9.2).
	for relKey, b := range boundByRel {
		if b.srcCfg.RelationKind != "view" {
			continue
		}
		for _, dep := range b.srcCfg.DependsOn {
			if basePII, ok := piiCols[strings.ToLower(dep)]; ok {
				if piiCols[relKey] == nil {
					piiCols[relKey] = map[string]string{}
				}
				for c, h := range basePII {
					if piiCols[relKey][c] == "" {
						piiCols[relKey][c] = h
					}
				}
			}
		}
	}

	rlsProv := func(rel string, startArg int) (string, []any, bool) {
		b, ok := boundByRel[rel]
		if !ok {
			return "", nil, false
		}
		scope := scopesByRel[rel]
		if b.srcCfg.RelationKind == "view" {
			// Fail closed if view itself or any base table has active RLS for caller.
			if scope != nil && scope.HasRowRules {
				return "", nil, true
			}
			for _, dep := range b.srcCfg.DependsOn {
				if depScope := scopesByRel[strings.ToLower(dep)]; depScope != nil && depScope.HasRowRules {
					return "", nil, true
				}
			}
			return "", nil, false
		}
		if scope == nil || !scope.HasRowRules {
			return "", nil, false
		}
		pred, args := scope.WhereSQL(startArg)
		return pred, args, false
	}

	allowedSchemas := make([]string, 0, len(allowedSchemasMap))
	for s := range allowedSchemasMap {
		allowedSchemas = append(allowedSchemas, s)
	}
	sort.Strings(allowedSchemas)

	sqlCfg := sqlaccess.ParseSQLAccessConfig(ds.Config)
	var agentOv sqlaccess.AgentSQLOverride
	maxToolChars := 0
	if deps.ContextPolicy != nil {
		agentOv.RatePerMin = deps.ContextPolicy.SQLRatePerMin
		agentOv.MaxCallsPerTurn = deps.ContextPolicy.SQLMaxCallsPerTurn
		maxToolChars = deps.ContextPolicy.MaxToolResultChars
	}
	limits := sqlaccess.EffectiveLimits(sqlCfg, agentOv, maxToolChars)
	uid, _ := auth.CurrentUserID(ctx)

	out, _ := sqlaccess.Execute(ctx, sqlaccess.ExecuteRequest{
		Mode:            sqlaccess.ModeDataProduct,
		ToolName:        "query_data_products",
		DatasourceID:    ds.ID,
		DatasourceName:  ds.Name,
		DecryptedConfig: fullCfg,
		RawSQL:          rawSQL,
		ValidateOpts: sqlaccess.ValidateOptions{
			AllowedSchemas:   allowedSchemas,
			AllowedRelations: allowedRels,
			TableColumns:     tableCols,
			PIICols:          piiCols,
			RLSProvider:      rlsProv,
			MaxRows:          limits.MaxRows,
		},
		Limits:         limits,
		UserRateKey:    uid + ":" + deps.AgentID.String(),
		DataProductIDs: dpNames,
		Queries:        deps.Queries,
	})
	return out
}
