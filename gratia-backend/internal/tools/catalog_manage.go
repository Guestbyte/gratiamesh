package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/knowledgesvc"
	"gratia/internal/resourceacl"
	"gratia/internal/slugutil"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// CatalogManageToolNames are the system tools for creating and managing tabular data products.
var CatalogManageToolNames = []string{
	"create_data_product",
	"extend_data_product",
	"alter_data_product_column",
	"delete_data_product_column",
}

// IsCatalogManageToolName reports whether name is one of the system DP management tools.
func IsCatalogManageToolName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, candidate := range CatalogManageToolNames {
		if candidate == n {
			return true
		}
	}
	return false
}

// CatalogManageToolByName builds one system data product management tool bound to deps.
func CatalogManageToolByName(name string, deps CatalogToolDeps) (agents.Tool, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "create_data_product":
		return createDataProductTool(deps), true
	case "extend_data_product":
		return extendDataProductTool(deps), true
	case "alter_data_product_column":
		return alterDataProductColumnTool(deps), true
	case "delete_data_product_column":
		return deleteDataProductColumnTool(deps), true
	default:
		return agents.Tool{}, false
	}
}

// AutonomousCatalogTools returns all system DP management tools when enabled on deps.
func AutonomousCatalogTools(deps CatalogToolDeps) []agents.Tool {
	if !deps.autonomousCatalogEnabled() {
		return nil
	}
	return []agents.Tool{
		createDataProductTool(deps),
		extendDataProductTool(deps),
		alterDataProductColumnTool(deps),
		deleteDataProductColumnTool(deps),
	}
}

type agentDPColumnInput struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

func normalizeAgentColumnType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "string", "varchar", "str":
		return "text"
	case "float", "double", "decimal", "numeric", "money", "currency":
		return "number"
	case "int", "int64":
		return "integer"
	case "bool":
		return "boolean"
	case "datetime":
		return "timestamp"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func sanitizeIdent(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevUnderscore := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return ""
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "c_" + out
	}
	if len(out) > 63 {
		out = strings.TrimRight(out[:63], "_")
	}
	return out
}

func buildAgentFields(cols []agentDPColumnInput) ([]dataproducts.AttributeField, error) {
	if len(cols) == 0 {
		return nil, fmt.Errorf("at least one column is required")
	}
	out := make([]dataproducts.AttributeField, 0, len(cols))
	seen := map[string]bool{}
	for _, c := range cols {
		name := sanitizeIdent(c.Name)
		if name == "" {
			return nil, fmt.Errorf("invalid column name %q", c.Name)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		ft := normalizeAgentColumnType(c.Type)
		canon, _, err := dataproducts.NormalizeType(ft)
		if err != nil {
			return nil, fmt.Errorf("column %q: %w", c.Name, err)
		}
		out = append(out, dataproducts.AttributeField{
			Name:        name,
			Type:        canon,
			Description: strings.TrimSpace(c.Description),
			Required:    c.Required,
		})
	}
	return out, nil
}

func isAgentCreatedDP(sourceConfig []byte, agentID uuid.UUID) bool {
	if len(sourceConfig) == 0 {
		return false
	}
	var cfg struct {
		CreatedByAgent bool   `json:"created_by_agent"`
		AgentID        string `json:"agent_id"`
	}
	if err := json.Unmarshal(sourceConfig, &cfg); err != nil || !cfg.CreatedByAgent {
		return false
	}
	if agentID != uuid.Nil && cfg.AgentID != agentID.String() {
		return false
	}
	return true
}

func maxAgentDPs(cfg *contextpolicy.AutonomousCatalog) int {
	if cfg != nil && cfg.MaxDataProducts > 0 {
		return cfg.MaxDataProducts
	}
	return contextpolicy.DefaultMaxAgentDataProducts
}

func maxAgentCols(cfg *contextpolicy.AutonomousCatalog) int {
	if cfg != nil && cfg.MaxColumns > 0 {
		return cfg.MaxColumns
	}
	return contextpolicy.DefaultMaxAgentDPColumns
}

func currentCallerUUID(ctx context.Context) (uuid.UUID, error) {
	raw, err := auth.CurrentUserID(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("authenticated user required")
	}
	uid, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || uid == uuid.Nil {
		return uuid.Nil, fmt.Errorf("authenticated user required")
	}
	return uid, nil
}

// resolveWritableDP finds a tabular data product (bound or accessible in catalog)
// and verifies the current caller has write permission on it.
func resolveWritableDP(ctx context.Context, deps CatalogToolDeps, idOrName string) (db.GratiaDataProduct, string, error) {
	if deps.Queries == nil || db.Pool == nil {
		return db.GratiaDataProduct{}, "", fmt.Errorf("catalog storage not configured")
	}
	ref := strings.TrimSpace(idOrName)
	if ref == "" {
		return db.GratiaDataProduct{}, "", fmt.Errorf("data_product is required")
	}
	var dp db.GratiaDataProduct
	var found bool
	if bound, err := resolveBoundDP(ctx, deps, ref); err == nil {
		dp = bound
		found = true
	} else {
		if uid, perr := uuid.Parse(ref); perr == nil {
			if row, gerr := deps.Queries.GetDataProductByID(ctx, uid); gerr == nil {
				dp = row
				found = true
			}
		} else {
			var foundID uuid.UUID
			if err := db.Pool.QueryRow(ctx, `SELECT id FROM gratia.data_products WHERE LOWER(name) = LOWER($1) OR LOWER(name) = LOWER($2) LIMIT 1`, ref, sanitizeIdent(ref)).Scan(&foundID); err == nil && foundID != uuid.Nil {
				if row, gerr := deps.Queries.GetDataProductByID(ctx, foundID); gerr == nil {
					dp = row
					found = true
				}
			}
		}
	}
	if !found {
		return db.GratiaDataProduct{}, "", fmt.Errorf("data product %q not found", ref)
	}
	writable := canWriteDP(deps, dp.ID)
	if !writable {
		if wmap, err := resourceacl.WritableDataProductIDs(ctx, deps.Queries, []uuid.UUID{dp.ID}); err == nil && wmap[dp.ID] {
			writable = true
		}
	}
	if !writable {
		return db.GratiaDataProduct{}, "", fmt.Errorf("write access denied for data product %q", dp.Name)
	}
	if !dp.RecordsRelation.Valid || dp.RecordsRelation.String == "" {
		return db.GratiaDataProduct{}, "", fmt.Errorf("data product %q has no records table", dp.Name)
	}
	rel := dp.RecordsRelation.String
	if i := strings.LastIndex(rel, "."); i >= 0 {
		rel = rel[i+1:]
	}
	return dp, rel, nil
}

func countAgentCreatedDPs(ctx context.Context, _ *db.Queries, agentID uuid.UUID) (int, error) {
	if agentID == uuid.Nil || db.Pool == nil {
		return 0, nil
	}
	var n int
	err := db.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM gratia.data_products
		WHERE source_config->>'created_by_agent' = 'true'
		  AND source_config->>'agent_id' = $1`, agentID.String()).Scan(&n)
	return n, err
}

func createDataProductTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name: "create_data_product",
		Description: "Create a new structured tabular data product (Postgres table) when no existing data product fits the user's document or data type. " +
			"Always check list_certified_objects first to avoid creating duplicates. Requires explicit user confirmation.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"name":         map[string]interface{}{"type": "string", "description": "Short descriptive name (e.g. 'mantenimiento_coche' or 'facturas_hogar')"},
				"display_name": map[string]interface{}{"type": "string", "description": "Human-friendly title (e.g. 'Mantenimiento del coche')"},
				"description":  map[string]interface{}{"type": "string", "description": "What records this table stores"},
				"columns": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"name":        map[string]interface{}{"type": "string"},
							"type":        map[string]interface{}{"type": "string", "enum": []string{"text", "number", "integer", "date", "timestamp", "boolean"}},
							"description": map[string]interface{}{"type": "string"},
							"required":    map[string]interface{}{"type": "boolean"},
						},
						"required": []string{"name", "type"},
					},
				},
				"natural_key": map[string]interface{}{
					"type":        "array",
					"items":       map[string]interface{}{"type": "string"},
					"description": "Optional column names that uniquely identify a row (used to avoid duplicates)",
				},
			},
			"required": []string{"name", "columns"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			if deps.Queries == nil || db.Pool == nil {
				return "", fmt.Errorf("catalog storage not configured")
			}
			callerID, err := currentCallerUUID(ctx)
			if err != nil {
				return "", err
			}
			var p struct {
				Name        string               `json:"name"`
				DisplayName string               `json:"display_name"`
				Description string               `json:"description"`
				Columns     []agentDPColumnInput `json:"columns"`
				NaturalKey  []string             `json:"natural_key"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			slug := sanitizeIdent(p.Name)
			if slug == "" {
				return "", fmt.Errorf("invalid data product name %q", p.Name)
			}
			fields, err := buildAgentFields(p.Columns)
			if err != nil {
				return "", err
			}
			if maxC := maxAgentCols(deps.AutonomousCatalog); len(fields) > maxC {
				return "", fmt.Errorf("too many columns (%d > max %d)", len(fields), maxC)
			}

			// Enforce per-agent creation cap (default 25).
			if deps.AgentID != uuid.Nil {
				existingCount, err := countAgentCreatedDPs(ctx, deps.Queries, deps.AgentID)
				if err != nil {
					return "", fmt.Errorf("count agent data products: %w", err)
				}
				if capDPs := maxAgentDPs(deps.AutonomousCatalog); existingCount >= capDPs {
					return "", fmt.Errorf("agent has reached the maximum of %d created data products", capDPs)
				}
			}

			// Reuse check: if a DP with the same name is already bound to this agent, return it instead of duplicating.
			if existing, err := resolveBoundDP(ctx, deps, slug); err == nil {
				out, _ := json.Marshal(map[string]any{
					"created": false,
					"reused":  true,
					"id":      existing.ID.String(),
					"name":    existing.Name,
					"note":    "data product already bound to this agent; reuse it with upsert_record or extend_data_product",
				})
				return string(out), nil
			}

			fieldSet := map[string]bool{}
			for _, f := range fields {
				fieldSet[f.Name] = true
			}
			var natKey []string
			for _, k := range p.NaturalKey {
				nk := sanitizeIdent(k)
				if nk != "" && fieldSet[nk] {
					natKey = append(natKey, nk)
				}
			}
			schema := dataproducts.AttributeSchema{
				NaturalKey: natKey,
				Fields:     fields,
			}
			if err := dataproducts.ValidateAttributeSchema(schema); err != nil {
				return "", err
			}
			schemaRaw, err := dataproducts.MarshalAttributeSchema(schema)
			if err != nil {
				return "", err
			}

			displayName := strings.TrimSpace(p.DisplayName)
			if displayName == "" {
				displayName = strings.TrimSpace(p.Name)
			}
			desc := strings.TrimSpace(p.Description)
			sourceCfg, _ := json.Marshal(map[string]any{
				"created_by_agent": true,
				"agent_id":         deps.AgentID.String(),
				"agent_name":       deps.AgentName,
				"created_by_user":  callerID.String(),
			})
			owner := "agent"
			if strings.TrimSpace(deps.AgentName) != "" {
				owner = "agent:" + strings.TrimSpace(deps.AgentName)
			}
			piiHandling := pgtype.Text{String: "allow", Valid: true}
			if strings.EqualFold(strings.TrimSpace(deps.PIIPolicy), "deny") {
				piiHandling = pgtype.Text{String: "mask", Valid: true}
			}

			dpName := slug
			dp, err := deps.Queries.InsertDataProduct(ctx, db.InsertDataProductParams{
				Name:          dpName,
				DisplayName:   displayName,
				Description:   pgtype.Text{String: desc, Valid: desc != ""},
				Version:       "1.0.0",
				Status:        "draft",
				Kind:          "tabular",
				OwnerFunction: pgtype.Text{String: owner, Valid: true},
				SourceType:    "knowledge",
				SourceConfig:  sourceCfg,
				PiiHandling:   piiHandling,
				QualityRules:  []byte("[]"),
			})
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					suffix := uuid.NewString()[:6]
					dpName = sanitizeIdent(slug + "_" + suffix)
					dp, err = deps.Queries.InsertDataProduct(ctx, db.InsertDataProductParams{
						Name:          dpName,
						DisplayName:   displayName,
						Description:   pgtype.Text{String: desc, Valid: desc != ""},
						Version:       "1.0.0",
						Status:        "draft",
						Kind:          "tabular",
						OwnerFunction: pgtype.Text{String: owner, Valid: true},
						SourceType:    "knowledge",
						SourceConfig:  sourceCfg,
						PiiHandling:   piiHandling,
						QualityRules:  []byte("[]"),
					})
				}
				if err != nil {
					return "", fmt.Errorf("create data product: %w", err)
				}
			}
			if _, err := deps.Queries.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
				ID:              dp.ID,
				AttributeSchema: schemaRaw,
				RecordsEnabled:  pgtype.Bool{Bool: true, Valid: true},
			}); err != nil {
				return "", fmt.Errorf("save attribute schema: %w", err)
			}

			rel := dataproducts.SanitizeRelationName(dp.Name)
			if exists, _ := dataproducts.RelationExists(ctx, db.Pool, rel); exists {
				rel = dataproducts.SanitizeRelationName(dp.Name + "_" + dp.ID.String()[:8])
			}
			if err := dataproducts.CreateRecordsTable(ctx, db.Pool, rel, schema); err != nil {
				return "", fmt.Errorf("create records table: %w", err)
			}
			up, err := deps.Queries.UpdateDataProductRecordsRelation(ctx, db.UpdateDataProductRecordsRelationParams{
				ID:              dp.ID,
				RecordsRelation: pgtype.Text{String: "gratia_records." + rel, Valid: true},
				Status:          pgtype.Text{String: "production", Valid: true},
			})
			if err != nil {
				return "", fmt.Errorf("activate records table: %w", err)
			}

			// Grant write ACL exclusively to the requesting user.
			if err := deps.Queries.InsertResourceACL(ctx, db.InsertResourceACLParams{
				ResourceType: resourceacl.TypeDataProduct,
				ResourceID:   up.ID,
				SubjectType:  "user",
				SubjectID:    callerID,
				AccessLevel:  resourceacl.LevelWrite,
			}); err != nil {
				return "", fmt.Errorf("grant write acl: %w", err)
			}
			resourceacl.InvalidateResourceACL(resourceacl.TypeDataProduct, up.ID)

			// Bind the new DP to the agent so future turns see it.
			if deps.AgentID != uuid.Nil {
				agentRow, err := deps.Queries.GetAgentByID(ctx, deps.AgentID)
				if err != nil {
					return "", fmt.Errorf("load agent for binding: %w", err)
				}
				nextDPIDs := append([]uuid.UUID(nil), agentRow.DataProductIds...)
				alreadyBound := false
				for _, id := range nextDPIDs {
					if id == up.ID {
						alreadyBound = true
						break
					}
				}
				if !alreadyBound {
					nextDPIDs = append(nextDPIDs, up.ID)
				}
				if _, err := deps.Queries.UpdateAgentCatalogBindings(ctx, db.UpdateAgentCatalogBindingsParams{
					ID:             deps.AgentID,
					DataProductIds: nextDPIDs,
					GlossaryIds:    agentRow.GlossaryIds,
				}); err != nil {
					return "", fmt.Errorf("bind data product to agent: %w", err)
				}
			}

			deps.addBoundDP(up.ID, true)

			audit.Record(ctx, deps.Queries, audit.Event{
				Action:       "data_product.agent_create",
				ResourceType: "data_product",
				ResourceID:   up.ID.String(),
				ResourceName: up.Name,
				Summary:      "agent created tabular data product",
				Detail: map[string]any{
					"agent_id":     deps.AgentID.String(),
					"column_count": len(fields),
				},
			})

			colsOut := make([]map[string]string, 0, len(fields))
			for _, f := range fields {
				colsOut = append(colsOut, map[string]string{"name": f.Name, "type": f.Type})
			}
			out, _ := json.Marshal(map[string]any{
				"created":          true,
				"id":               up.ID.String(),
				"name":             up.Name,
				"display_name":     up.DisplayName,
				"columns":          colsOut,
				"natural_key":      schema.NaturalKey,
				"created_by_agent": true,
			})
			return string(out), nil
		},
	}
}

func extendDataProductTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "extend_data_product",
		Description: "Add new columns to a tabular data product where the user has write permission.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product": map[string]interface{}{"type": "string", "description": "Name or ID of the data product to extend"},
				"add_columns": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"name":        map[string]interface{}{"type": "string"},
							"type":        map[string]interface{}{"type": "string", "enum": []string{"text", "number", "integer", "date", "timestamp", "boolean"}},
							"description": map[string]interface{}{"type": "string"},
							"required":    map[string]interface{}{"type": "boolean"},
						},
						"required": []string{"name", "type"},
					},
				},
			},
			"required": []string{"data_product", "add_columns"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct string               `json:"data_product"`
				AddColumns  []agentDPColumnInput `json:"add_columns"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			dp, rel, err := resolveWritableDP(ctx, deps, p.DataProduct)
			if err != nil {
				return "", err
			}

			newFields, err := buildAgentFields(p.AddColumns)
			if err != nil {
				return "", err
			}
			schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
			if err != nil {
				return "", err
			}
			existingNames := map[string]bool{}
			for _, f := range schema.Fields {
				existingNames[strings.ToLower(f.Name)] = true
			}
			var added []dataproducts.AttributeField
			for _, f := range newFields {
				if existingNames[f.Name] {
					continue
				}
				existingNames[f.Name] = true
				schema.Fields = append(schema.Fields, f)
				added = append(added, f)
			}
			if len(added) == 0 {
				out, _ := json.Marshal(map[string]any{
					"id":            dp.ID.String(),
					"name":          dp.Name,
					"added_columns": []string{},
					"note":          "all requested columns already exist",
				})
				return string(out), nil
			}
			if maxC := maxAgentCols(deps.AutonomousCatalog); len(schema.Fields) > maxC {
				return "", fmt.Errorf("too many columns (%d > max %d)", len(schema.Fields), maxC)
			}
			if err := dataproducts.ValidateAttributeSchema(schema); err != nil {
				return "", err
			}
			for _, f := range added {
				if err := dataproducts.AddColumn(ctx, db.Pool, rel, f.Name, f.Type); err != nil {
					return "", err
				}
			}
			schemaRaw, err := dataproducts.MarshalAttributeSchema(schema)
			if err != nil {
				return "", err
			}
			if _, err := deps.Queries.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
				ID:              dp.ID,
				AttributeSchema: schemaRaw,
				RecordsEnabled:  pgtype.Bool{Bool: true, Valid: true},
			}); err != nil {
				return "", fmt.Errorf("update attribute schema: %w", err)
			}

			addedNames := make([]string, 0, len(added))
			for _, f := range added {
				addedNames = append(addedNames, f.Name)
			}
			audit.Record(ctx, deps.Queries, audit.Event{
				Action:       "data_product.agent_extend",
				ResourceType: "data_product",
				ResourceID:   dp.ID.String(),
				ResourceName: dp.Name,
				Summary:      "agent extended tabular data product schema",
				Detail: map[string]any{
					"agent_id":      deps.AgentID.String(),
					"added_columns": addedNames,
				},
			})

			out, _ := json.Marshal(map[string]any{
				"id":            dp.ID.String(),
				"name":          dp.Name,
				"added_columns": addedNames,
				"total_columns": len(schema.Fields),
			})
			return string(out), nil
		},
	}
}

func alterDataProductColumnTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name: "alter_data_product_column",
		Description: "Rename a column, change its type (only if all existing values convert losslessly), or update its description/required flag " +
			"on a tabular data product where the user has write permission.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product": map[string]interface{}{"type": "string", "description": "Name or ID of the data product"},
				"column":       map[string]interface{}{"type": "string", "description": "Existing column name"},
				"new_name":     map[string]interface{}{"type": "string", "description": "Optional new column name"},
				"new_type":     map[string]interface{}{"type": "string", "enum": []string{"text", "number", "integer", "date", "timestamp", "boolean"}, "description": "Optional new column type (validated for lossless conversion)"},
				"description":  map[string]interface{}{"type": "string", "description": "Optional updated column description"},
				"required":     map[string]interface{}{"type": "boolean", "description": "Optional required flag"},
			},
			"required": []string{"data_product", "column"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct string  `json:"data_product"`
				Column      string  `json:"column"`
				NewName     string  `json:"new_name"`
				NewType     string  `json:"new_type"`
				Description *string `json:"description"`
				Required    *bool   `json:"required"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			dp, rel, err := resolveWritableDP(ctx, deps, p.DataProduct)
			if err != nil {
				return "", err
			}
			schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
			if err != nil {
				return "", err
			}
			targetName := strings.ToLower(strings.TrimSpace(p.Column))
			idx := -1
			for i, f := range schema.Fields {
				if strings.EqualFold(f.Name, targetName) {
					idx = i
					break
				}
			}
			if idx < 0 {
				return "", fmt.Errorf("column %q not found in data product %q", p.Column, dp.Name)
			}

			field := schema.Fields[idx]
			oldName := field.Name
			oldType := field.Type
			changed := map[string]any{}

			if strings.TrimSpace(p.NewName) != "" {
				nextName := sanitizeIdent(p.NewName)
				if nextName == "" {
					return "", fmt.Errorf("invalid new column name %q", p.NewName)
				}
				if nextName != oldName {
					for i, f := range schema.Fields {
						if i != idx && strings.EqualFold(f.Name, nextName) {
							return "", fmt.Errorf("column %q already exists in data product %q", nextName, dp.Name)
						}
					}
					if err := dataproducts.RenameColumn(ctx, db.Pool, rel, oldName, nextName); err != nil {
						return "", err
					}
					field.Name = nextName
					for ki, nk := range schema.NaturalKey {
						if strings.EqualFold(nk, oldName) {
							schema.NaturalKey[ki] = nextName
						}
					}
					changed["renamed_from"] = oldName
					changed["renamed_to"] = nextName
				}
			}

			if strings.TrimSpace(p.NewType) != "" {
				canon, _, err := dataproducts.NormalizeType(normalizeAgentColumnType(p.NewType))
				if err != nil {
					return "", err
				}
				if canon != field.Type {
					if err := dataproducts.ChangeColumnType(ctx, db.Pool, rel, field.Name, canon); err != nil {
						return "", err
					}
					field.Type = canon
					changed["type_from"] = oldType
					changed["type_to"] = canon
				}
			}

			if p.Description != nil {
				field.Description = strings.TrimSpace(*p.Description)
				changed["description"] = field.Description
			}
			if p.Required != nil {
				field.Required = *p.Required
				changed["required"] = field.Required
			}
			if len(changed) == 0 {
				return "", fmt.Errorf("no changes specified for column %q", p.Column)
			}

			schema.Fields[idx] = field
			if err := dataproducts.ValidateAttributeSchema(schema); err != nil {
				return "", err
			}
			schemaRaw, err := dataproducts.MarshalAttributeSchema(schema)
			if err != nil {
				return "", err
			}
			if _, err := deps.Queries.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
				ID:              dp.ID,
				AttributeSchema: schemaRaw,
				RecordsEnabled:  pgtype.Bool{Bool: true, Valid: true},
			}); err != nil {
				return "", fmt.Errorf("update attribute schema: %w", err)
			}

			audit.Record(ctx, deps.Queries, audit.Event{
				Action:       "data_product.alter_column",
				ResourceType: "data_product",
				ResourceID:   dp.ID.String(),
				ResourceName: dp.Name,
				Summary:      "altered tabular data product column",
				Detail: map[string]any{
					"agent_id": deps.AgentID.String(),
					"column":   field.Name,
					"changes":  changed,
				},
			})

			out, _ := json.Marshal(map[string]any{
				"id":      dp.ID.String(),
				"name":    dp.Name,
				"column":  field.Name,
				"type":    field.Type,
				"changes": changed,
			})
			return string(out), nil
		},
	}
}

func deleteDataProductColumnTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "delete_data_product_column",
		Description: "Permanently remove a column and its values from a tabular data product where the user has write permission. Always requires explicit confirmation.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product": map[string]interface{}{"type": "string", "description": "Name or ID of the data product"},
				"column":       map[string]interface{}{"type": "string", "description": "Name of the column to delete"},
			},
			"required": []string{"data_product", "column"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct string `json:"data_product"`
				Column      string `json:"column"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			dp, rel, err := resolveWritableDP(ctx, deps, p.DataProduct)
			if err != nil {
				return "", err
			}
			schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
			if err != nil {
				return "", err
			}
			target := strings.ToLower(strings.TrimSpace(p.Column))
			idx := -1
			for i, f := range schema.Fields {
				if strings.EqualFold(f.Name, target) {
					idx = i
					break
				}
			}
			if idx < 0 {
				return "", fmt.Errorf("column %q not found in data product %q", p.Column, dp.Name)
			}
			if len(schema.Fields) <= 1 {
				return "", fmt.Errorf("cannot delete the last remaining column of data product %q", dp.Name)
			}
			colName := schema.Fields[idx].Name
			if err := dataproducts.DropColumn(ctx, db.Pool, rel, colName); err != nil {
				return "", err
			}
			schema.Fields = append(schema.Fields[:idx], schema.Fields[idx+1:]...)
			nextNK := make([]string, 0, len(schema.NaturalKey))
			for _, nk := range schema.NaturalKey {
				if !strings.EqualFold(nk, colName) {
					nextNK = append(nextNK, nk)
				}
			}
			schema.NaturalKey = nextNK
			if err := dataproducts.ValidateAttributeSchema(schema); err != nil {
				return "", err
			}
			schemaRaw, err := dataproducts.MarshalAttributeSchema(schema)
			if err != nil {
				return "", err
			}
			if _, err := deps.Queries.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
				ID:              dp.ID,
				AttributeSchema: schemaRaw,
				RecordsEnabled:  pgtype.Bool{Bool: true, Valid: true},
			}); err != nil {
				return "", fmt.Errorf("update attribute schema: %w", err)
			}

			audit.Record(ctx, deps.Queries, audit.Event{
				Action:       "data_product.delete_column",
				ResourceType: "data_product",
				ResourceID:   dp.ID.String(),
				ResourceName: dp.Name,
				Summary:      "deleted tabular data product column",
				Detail: map[string]any{
					"agent_id": deps.AgentID.String(),
					"column":   colName,
				},
			})

			out, _ := json.Marshal(map[string]any{
				"id":                dp.ID.String(),
				"name":              dp.Name,
				"deleted_column":    colName,
				"remaining_columns": len(schema.Fields),
			})
			return string(out), nil
		},
	}
}

type archivedAttachment struct {
	DocumentID  uuid.UUID
	StorageKey  string
	PreviewURL  string
	DownloadURL string
}

// archiveChatAttachment copies a chat attachment from the ephemeral chat/ prefix
// into the caller's My Documents (userdocs/ in S3 + owner_user_id knowledge row)
// so it persists independently of the conversation and appears in My Documents.
func archiveChatAttachment(ctx context.Context, deps CatalogToolDeps, attachmentIDStr string) (*archivedAttachment, error) {
	if deps.Queries == nil || db.Pool == nil {
		return nil, fmt.Errorf("queries not configured")
	}
	if !storage.Default().Enabled() {
		return nil, fmt.Errorf("object storage (S3) is not enabled")
	}
	ownerID, err := currentCallerUUID(ctx)
	if err != nil {
		return nil, err
	}
	scope, ok := agents.ToolInvocationScopeFromContext(ctx)
	if !ok || scope.SessionID == uuid.Nil {
		return nil, fmt.Errorf("chat session context required to archive attachment")
	}

	var att db.GratiaChatAttachment
	if trimmed := strings.TrimSpace(attachmentIDStr); trimmed != "" {
		attID, err := uuid.Parse(trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid attachment_id %q", trimmed)
		}
		att, err = deps.Queries.GetChatAttachmentForSession(ctx, db.GetChatAttachmentForSessionParams{
			ID:        attID,
			SessionID: scope.SessionID,
		})
		if err != nil {
			return nil, fmt.Errorf("attachment not found in this chat session")
		}
	} else {
		atts, err := deps.Queries.ListChatAttachmentsBySession(ctx, scope.SessionID)
		if err != nil || len(atts) == 0 {
			return nil, fmt.Errorf("no attachments found in this chat session")
		}
		att = atts[len(atts)-1]
	}
	return archiveChatAttachmentFor(ctx, deps.Queries, ownerID, att)
}

// archiveChatAttachmentFor copies att into ownerID's My Documents (userdocs/ in S3 +
// owner_user_id knowledge row), reusing the existing copy for the same attachment
// (source_uri chat-attachment://<id>). Used by upsert_record, chat uploads and backfill.
func archiveChatAttachmentFor(ctx context.Context, q *db.Queries, ownerID uuid.UUID, att db.GratiaChatAttachment) (*archivedAttachment, error) {
	if q == nil || db.Pool == nil {
		return nil, fmt.Errorf("queries not configured")
	}
	if !storage.Default().Enabled() {
		return nil, fmt.Errorf("object storage (S3) is not enabled")
	}

	// Deduplicate: reuse existing My Documents entry for this chat attachment.
	sourceURI := "chat-attachment://" + att.ID.String()
	var existingKID uuid.UUID
	var existingKey pgtype.Text
	err := db.Pool.QueryRow(ctx, `
		SELECT k.id, d.storage_key
		FROM gratia.knowledge k
		JOIN gratia.knowledge_documents d ON d.knowledge_id = k.id
		WHERE k.owner_user_id = $1 AND d.source_uri = $2
		LIMIT 1`, ownerID, sourceURI).Scan(&existingKID, &existingKey)
	if err == nil && existingKID != uuid.Nil {
		return &archivedAttachment{
			DocumentID:  existingKID,
			StorageKey:  existingKey.String,
			PreviewURL:  "/api/v1/chat/my-documents/" + existingKID.String() + "/file",
			DownloadURL: "/api/v1/chat/my-documents/" + existingKID.String() + "/file?download=1",
		}, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("check archived document: %w", err)
	}

	raw, ct, err := storage.Default().Get(ctx, att.StorageKey)
	if err != nil {
		return nil, fmt.Errorf("read chat attachment from storage: %w", err)
	}
	if ct == "" {
		ct = att.ContentType
	}
	if ct == "" {
		ct = "application/octet-stream"
	}

	embeddingLLMID, err := embedding.DefaultLLMID(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("resolve my-document embedding: %w", err)
	}
	k, err := q.CreateKnowledgeForOwner(ctx, db.CreateKnowledgeForOwnerParams{
		EmbeddingLLMID: embeddingLLMID,
		Name:           att.FileName,
		Slug:           slugutil.FromName(att.FileName, "mydoc") + "-" + att.ID.String()[:8],
		Description:    pgtype.Text{String: "Archived from chat", Valid: true},
		ContentType:    pgtype.Text{String: ct, Valid: true},
		FileName:       pgtype.Text{String: att.FileName, Valid: true},
		FileSize:       pgtype.Int8{Int64: int64(len(raw)), Valid: true},
		SourceType:     "files",
		S3Prefix:       pgtype.Text{},
		S3Bucket:       pgtype.Text{},
		OwnerUserID:    uuid.NullUUID{UUID: ownerID, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("create my-document entry: %w", err)
	}

	if _, err := db.Pool.Exec(ctx, "INSERT INTO gratia.knowledge_personal (knowledge_id) VALUES ($1) ON CONFLICT DO NOTHING", k.ID); err != nil {
		_, _ = q.DeleteKnowledgeByOwner(ctx, db.DeleteKnowledgeByOwnerParams{ID: k.ID, OwnerUserID: uuid.NullUUID{UUID: ownerID, Valid: true}})
		return nil, fmt.Errorf("mark my-document personal: %w", err)
	}

	objectKey := storage.Key(storage.PrefixUserDocs, ownerID.String()+"/"+k.ID.String(), att.FileName)
	if err := storage.Default().Put(ctx, objectKey, ct, raw); err != nil {
		_, _ = q.DeleteKnowledgeByOwner(ctx, db.DeleteKnowledgeByOwnerParams{
			ID:          k.ID,
			OwnerUserID: uuid.NullUUID{UUID: ownerID, Valid: true},
		})
		return nil, fmt.Errorf("archive file to S3: %w", err)
	}

	doc, err := q.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
		KnowledgeID:   k.ID,
		FileName:      att.FileName,
		ContentType:   pgtype.Text{String: ct, Valid: true},
		FileSize:      pgtype.Int8{Int64: int64(len(raw)), Valid: true},
		StorageKey:    pgtype.Text{String: objectKey, Valid: true},
		ExtractedText: pgtype.Text{},
		Status:        "pending",
		SourceURI:     pgtype.Text{String: sourceURI, Valid: true},
	})
	if err != nil {
		_ = storage.Default().Delete(ctx, objectKey)
		_, _ = q.DeleteKnowledgeByOwner(ctx, db.DeleteKnowledgeByOwnerParams{
			ID:          k.ID,
			OwnerUserID: uuid.NullUUID{UUID: ownerID, Valid: true},
		})
		return nil, fmt.Errorf("register my-document file: %w", err)
	}
	// Best-effort ingest/OCR; keep the archived file even if job enqueue fails.
	_ = knowledgesvc.EnqueueDocumentIngest(ctx, q, doc.ID)

	return &archivedAttachment{
		DocumentID:  k.ID,
		StorageKey:  objectKey,
		PreviewURL:  "/api/v1/chat/my-documents/" + k.ID.String() + "/file",
		DownloadURL: "/api/v1/chat/my-documents/" + k.ID.String() + "/file?download=1",
	}, nil
}
