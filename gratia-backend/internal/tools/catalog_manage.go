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
	"gratia/internal/knowledgesvc"
	"gratia/internal/resourceacl"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// AutonomousCatalogTools returns create_data_product and extend_data_product
// only when the agent explicitly enabled context_policy.autonomous_catalog.
func AutonomousCatalogTools(deps CatalogToolDeps) []agents.Tool {
	if !deps.autonomousCatalogEnabled() {
		return nil
	}
	return []agents.Tool{
		createDataProductTool(deps),
		extendDataProductTool(deps),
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

func createDataProductTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name: "create_data_product",
		Description: "Create a new tabular data product (Postgres table) bound to this agent with write access for the current user. " +
			"Always call list_certified_objects first and reuse an existing data product if it fits.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"name":         map[string]interface{}{"type": "string", "description": "Short snake_case identifier (e.g. car_maintenance, invoices)"},
				"display_name": map[string]interface{}{"type": "string", "description": "Human-readable title"},
				"description":  map[string]interface{}{"type": "string", "description": "What documents/records belong in this table"},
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
					"description": "Optional list of column names that uniquely identify a record to avoid duplicates",
				},
			},
			"required": []string{"name", "description", "columns"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			if deps.Queries == nil || db.Pool == nil {
				return "", fmt.Errorf("catalog storage not configured")
			}
			if deps.AgentID == uuid.Nil {
				return "", fmt.Errorf("agent context required")
			}
			userID, err := currentCallerUUID(ctx)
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
			rawName := strings.TrimSpace(p.Name)
			if rawName == "" {
				return "", fmt.Errorf("name is required")
			}
			slug := sanitizeIdent(rawName)
			if slug == "" {
				return "", fmt.Errorf("invalid name %q", rawName)
			}
			displayName := strings.TrimSpace(p.DisplayName)
			if displayName == "" {
				displayName = rawName
			}
			desc := strings.TrimSpace(p.Description)
			if desc == "" {
				return "", fmt.Errorf("description is required")
			}

			fields, err := buildAgentFields(p.Columns)
			if err != nil {
				return "", err
			}
			if maxC := maxAgentCols(deps.AutonomousCatalog); len(fields) > maxC {
				return "", fmt.Errorf("too many columns (%d > max %d)", len(fields), maxC)
			}
			var natKey []string
			for _, nk := range p.NaturalKey {
				snk := sanitizeIdent(nk)
				if snk != "" {
					natKey = append(natKey, snk)
				}
			}
			schema := dataproducts.AttributeSchema{Fields: fields, NaturalKey: natKey}
			if err := dataproducts.ValidateAttributeSchema(schema); err != nil {
				return "", err
			}

			// Enforce per-agent DP limit and avoid duplicating an already-bound DP name.
			boundIDs := deps.dpIDs()
			if len(boundIDs) > 0 {
				existing, err := deps.Queries.ListDataProductsByIDs(ctx, boundIDs)
				if err != nil {
					return "", err
				}
				agentCount := 0
				for _, dp := range existing {
					if strings.EqualFold(dp.Name, slug) || normalizeDPName(dp.Name) == normalizeDPName(slug) {
						return "", fmt.Errorf("data product %q already exists for this agent; reuse it or call extend_data_product", dp.Name)
					}
					if isAgentCreatedDP(dp.SourceConfig, deps.AgentID) {
						agentCount++
					}
				}
				if maxD := maxAgentDPs(deps.AutonomousCatalog); agentCount >= maxD {
					return "", fmt.Errorf("agent data product limit reached (%d/%d)", agentCount, maxD)
				}
			}

			srcCfg, _ := json.Marshal(map[string]any{
				"created_by_agent": true,
				"agent_id":         deps.AgentID.String(),
				"agent_name":       deps.AgentName,
			})
			owner := "agent"
			if strings.TrimSpace(deps.AgentName) != "" {
				owner = "agent:" + strings.TrimSpace(deps.AgentName)
			}
			piiHandling := pgtype.Text{String: "allow", Valid: true}
			if strings.EqualFold(strings.TrimSpace(deps.PIIPolicy), "deny") {
				piiHandling = pgtype.Text{String: "mask", Valid: true}
			}

			row, err := deps.Queries.InsertDataProduct(ctx, db.InsertDataProductParams{
				Name:          slug,
				DisplayName:   displayName,
				Description:   pgtype.Text{String: desc, Valid: true},
				Version:       "1.0.0",
				Status:        "draft",
				Kind:          "tabular",
				OwnerFunction: pgtype.Text{String: owner, Valid: true},
				SourceType:    "knowledge",
				SourceConfig:  srcCfg,
				PiiHandling:   piiHandling,
				QualityRules:  []byte("[]"),
			})
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					// Disambiguate global name collision with a short agent suffix.
					slug = sanitizeIdent(slug + "_" + deps.AgentID.String()[:6])
					row, err = deps.Queries.InsertDataProduct(ctx, db.InsertDataProductParams{
						Name:          slug,
						DisplayName:   displayName,
						Description:   pgtype.Text{String: desc, Valid: true},
						Version:       "1.0.0",
						Status:        "draft",
						Kind:          "tabular",
						OwnerFunction: pgtype.Text{String: owner, Valid: true},
						SourceType:    "knowledge",
						SourceConfig:  srcCfg,
						PiiHandling:   piiHandling,
						QualityRules:  []byte("[]"),
					})
				}
				if err != nil {
					return "", fmt.Errorf("create data product: %w", err)
				}
			}

			schemaRaw, err := dataproducts.MarshalAttributeSchema(schema)
			if err != nil {
				return "", err
			}
			if _, err := deps.Queries.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
				ID:              row.ID,
				AttributeSchema: schemaRaw,
				RecordsEnabled:  pgtype.Bool{Bool: true, Valid: true},
			}); err != nil {
				return "", fmt.Errorf("save attribute schema: %w", err)
			}

			relName := dataproducts.SanitizeRelationName(row.Name)
			if exists, _ := dataproducts.RelationExists(ctx, db.Pool, relName); exists {
				relName = dataproducts.SanitizeRelationName(row.Name + "_" + row.ID.String()[:8])
			}
			if err := dataproducts.CreateRecordsTable(ctx, db.Pool, relName, schema); err != nil {
				return "", err
			}
			fullRel := "gratia_records." + relName
			up, err := deps.Queries.UpdateDataProductRecordsRelation(ctx, db.UpdateDataProductRecordsRelationParams{
				ID:              row.ID,
				RecordsRelation: pgtype.Text{String: fullRel, Valid: true},
				Status:          pgtype.Text{String: "production", Valid: true},
			})
			if err != nil {
				return "", fmt.Errorf("activate records table: %w", err)
			}

			// Grant exclusive write ACL to the chatting user before binding.
			if err := deps.Queries.InsertResourceACL(ctx, db.InsertResourceACLParams{
				ResourceType: resourceacl.TypeDataProduct,
				ResourceID:   up.ID,
				SubjectType:  "user",
				SubjectID:    userID,
				AccessLevel:  resourceacl.LevelWrite,
			}); err != nil {
				return "", fmt.Errorf("grant write acl: %w", err)
			}
			resourceacl.InvalidateResourceACL(resourceacl.TypeDataProduct, up.ID)

			// Bind the new DP to the agent so future turns see it.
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

			// Make the new DP visible and writable in the remainder of this turn.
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
		Description: "Add new columns to a tabular data product previously created by this agent.",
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
			if deps.Queries == nil || db.Pool == nil {
				return "", fmt.Errorf("catalog storage not configured")
			}
			var p struct {
				DataProduct string               `json:"data_product"`
				AddColumns  []agentDPColumnInput `json:"add_columns"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			dp, err := resolveBoundDP(ctx, deps, p.DataProduct)
			if err != nil {
				return "", err
			}
			if !canWriteDP(deps, dp.ID) {
				return "", fmt.Errorf("write access denied for data product %q", dp.Name)
			}
			if !isAgentCreatedDP(dp.SourceConfig, deps.AgentID) {
				return "", fmt.Errorf("data product %q was not created by this agent and cannot be altered", dp.Name)
			}
			if !dp.RecordsRelation.Valid || dp.RecordsRelation.String == "" {
				return "", fmt.Errorf("data product %q has no records table", dp.Name)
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

			rel := dp.RecordsRelation.String
			if i := strings.LastIndex(rel, "."); i >= 0 {
				rel = rel[i+1:]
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

type archivedAttachment struct {
	DocumentID  uuid.UUID
	StorageKey  string
	DownloadURL string
}

// archiveChatAttachment copies a chat attachment from the ephemeral chat/ prefix
// into durable S3 storage (knowledge collection if configured, otherwise userdocs/)
// and returns the linked document_id / storage_key.
func archiveChatAttachment(ctx context.Context, deps CatalogToolDeps, attachmentIDStr string) (*archivedAttachment, error) {
	if deps.Queries == nil {
		return nil, fmt.Errorf("queries not configured")
	}
	if !storage.Default().Enabled() {
		return nil, fmt.Errorf("object storage (S3) is not enabled")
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

	// Preferred path: register as a document in the archive knowledge collection (durable S3 + OCR + downloadable).
	if deps.ArchiveKnowledgeID != uuid.Nil {
		sourceURI := "chat-attachment://" + att.ID.String()
		if existing, err := deps.Queries.GetKnowledgeDocumentBySourceURI(ctx, db.GetKnowledgeDocumentBySourceURIParams{
			KnowledgeID: deps.ArchiveKnowledgeID,
			SourceURI:   pgtype.Text{String: sourceURI, Valid: true},
		}); err == nil {
			return &archivedAttachment{
				DocumentID:  existing.ID,
				StorageKey:  existing.StorageKey.String,
				DownloadURL: fmt.Sprintf("/api/v1/knowledge/%s/documents/%s/file", deps.ArchiveKnowledgeID, existing.ID),
			}, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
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
		docID := uuid.New()
		objectKey := storage.Key(storage.PrefixKnowledge, deps.ArchiveKnowledgeID.String()+"/"+docID.String(), att.FileName)
		if err := storage.Default().Put(ctx, objectKey, ct, raw); err != nil {
			return nil, fmt.Errorf("archive file to S3: %w", err)
		}
		doc, err := deps.Queries.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
			KnowledgeID:   deps.ArchiveKnowledgeID,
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
			return nil, fmt.Errorf("register archived document: %w", err)
		}
		// Best-effort ingest/OCR; keep the archived file even if job enqueue fails.
		_ = knowledgesvc.EnqueueDocumentIngest(ctx, deps.Queries, doc.ID)
		return &archivedAttachment{
			DocumentID:  doc.ID,
			StorageKey:  objectKey,
			DownloadURL: fmt.Sprintf("/api/v1/knowledge/%s/documents/%s/file", deps.ArchiveKnowledgeID, doc.ID),
		}, nil
	}

	// Fallback path: durable copy under userdocs/ prefix in S3 (independent of chat lifecycle).
	raw, ct, err := storage.Default().Get(ctx, att.StorageKey)
	if err != nil {
		return nil, fmt.Errorf("read chat attachment from storage: %w", err)
	}
	if ct == "" {
		ct = att.ContentType
	}
	ownerPrefix := "anonymous"
	if uid, err := currentCallerUUID(ctx); err == nil {
		ownerPrefix = uid.String()
	}
	objectKey := storage.Key(storage.PrefixUserDocs, ownerPrefix+"/"+att.ID.String(), att.FileName)
	if err := storage.Default().Put(ctx, objectKey, ct, raw); err != nil {
		return nil, fmt.Errorf("archive file to S3: %w", err)
	}
	return &archivedAttachment{StorageKey: objectKey}, nil
}
