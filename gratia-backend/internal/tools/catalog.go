package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// CatalogRuntimeState shares bound/writable DP IDs across tools within a single
// agent turn so a DP created by create_data_product is immediately usable by
// list_certified_objects and upsert_record.
type CatalogRuntimeState struct {
	mu       sync.RWMutex
	dpIDs    []uuid.UUID
	writable map[uuid.UUID]bool
}

// NewCatalogRuntimeState snapshots the initial bound and writable data product IDs.
func NewCatalogRuntimeState(dpIDs []uuid.UUID, writable map[uuid.UUID]bool) *CatalogRuntimeState {
	ids := make([]uuid.UUID, len(dpIDs))
	copy(ids, dpIDs)
	w := make(map[uuid.UUID]bool, len(writable))
	for k, v := range writable {
		if v {
			w[k] = true
		}
	}
	return &CatalogRuntimeState{dpIDs: ids, writable: w}
}

func (s *CatalogRuntimeState) listIDs() []uuid.UUID {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]uuid.UUID, len(s.dpIDs))
	copy(out, s.dpIDs)
	return out
}

func (s *CatalogRuntimeState) canWrite(id uuid.UUID) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.writable[id]
}

func (s *CatalogRuntimeState) hasWritable() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.writable) > 0
}

func (s *CatalogRuntimeState) add(id uuid.UUID, writable bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, existing := range s.dpIDs {
		if existing == id {
			found = true
			break
		}
	}
	if !found {
		s.dpIDs = append(s.dpIDs, id)
	}
	if writable {
		s.writable[id] = true
	}
}

// CatalogToolDeps wires Gold catalog tools (glossary + certified data products).
type CatalogToolDeps struct {
	Queries        *db.Queries
	DataProductIDs []uuid.UUID
	GlossaryIDs    []uuid.UUID
	// AllowRecordWrite exposes upsert_record/delete_record for all bound DPs (tests/override; off by default).
	AllowRecordWrite bool
	// WritableDataProductIDs grants upsert_record/delete_record per data product from resource_acl access_level='write'.
	WritableDataProductIDs map[uuid.UUID]bool
	// PIIPolicy is the agent-level PII policy ("allow" | "deny"). When "deny", PII columns are masked even for admins.
	PIIPolicy string
	// AgentID and AgentName identify the running agent for autonomous DP creation.
	AgentID   uuid.UUID
	AgentName string
	// CatalogManageEnabled is true when the agent has system data product management tools assigned.
	CatalogManageEnabled bool
	// AutonomousCatalog holds optional per-agent limits (max_data_products, max_columns).
	AutonomousCatalog *contextpolicy.AutonomousCatalog
	// State, when set, tracks DPs created mid-turn across catalog and record tools.
	State *CatalogRuntimeState
}

func (d CatalogToolDeps) autonomousCatalogEnabled() bool {
	return d.CatalogManageEnabled || (d.AutonomousCatalog != nil && d.AutonomousCatalog.Enabled)
}

func (d CatalogToolDeps) dpIDs() []uuid.UUID {
	if d.State != nil {
		return d.State.listIDs()
	}
	return d.DataProductIDs
}

func (d CatalogToolDeps) hasWritableDP() bool {
	if d.AllowRecordWrite {
		return true
	}
	if d.State != nil {
		return d.State.hasWritable()
	}
	return len(d.WritableDataProductIDs) > 0
}

func (d CatalogToolDeps) canWrite(id uuid.UUID) bool {
	if d.AllowRecordWrite {
		return true
	}
	if d.State != nil {
		return d.State.canWrite(id)
	}
	return d.WritableDataProductIDs[id]
}

func (d CatalogToolDeps) addBoundDP(id uuid.UUID, writable bool) {
	if d.State != nil {
		d.State.add(id, writable)
	}
}

// CatalogTools returns lookup_definition and list_certified_objects when the
// agent is bound to at least one production glossary term or data product,
// or when autonomous catalog creation is enabled.
func CatalogTools(deps CatalogToolDeps) []agents.Tool {
	if len(deps.dpIDs()) == 0 && len(deps.GlossaryIDs) == 0 && !deps.autonomousCatalogEnabled() {
		return nil
	}
	return []agents.Tool{
		lookupDefinitionTool(deps),
		listCertifiedObjectsTool(deps),
	}
}

// contractRefusal returns the structured refusal when dp's consumption policy blocks its current
// validation_status; tool is the caller name used for the Prometheus label.
func contractRefusal(dp db.GratiaDataProduct, tool string) (string, bool) {
	if allow, _ := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy); allow {
		return "", false
	}
	metrics.IncDataContractRefused(tool, dp.ValidationStatus)
	return dataproducts.RefusalJSON(dp.Name, dp.ValidationStatus), true
}

func lookupDefinitionTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name: "lookup_definition",
		Description: "Look up a certified glossary term (production only). " +
			"Returns found=false when the term is not modeled — declare the gap, do not invent a definition. " +
			"When linked to a production metric data product, includes formula, grain, and anchors.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"term": map[string]interface{}{
					"type":        "string",
					"description": "Term or synonym to resolve",
				},
			},
			"required": []string{"term"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				Term string `json:"term"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return "", err
			}
			term := strings.TrimSpace(params.Term)
			if term == "" {
				return "", fmt.Errorf("term required")
			}
			if len(deps.GlossaryIDs) == 0 {
				out, _ := json.Marshal(map[string]any{
					"found":  false,
					"term":   term,
					"reason": "no_glossary_bound",
				})
				return string(out), nil
			}
			if deps.Queries == nil {
				return "", fmt.Errorf("catalog queries not configured")
			}
			rows, err := deps.Queries.LookupGlossaryTerm(ctx, db.LookupGlossaryTermParams{
				Ids:  deps.GlossaryIDs,
				Term: term,
			})
			if err != nil {
				return "", fmt.Errorf("lookup glossary: %w", err)
			}
			if len(rows) == 0 {
				out, _ := json.Marshal(map[string]any{
					"found":  false,
					"term":   term,
					"reason": "not_modeled",
				})
				return string(out), nil
			}
			g := rows[0]
			payload := map[string]any{
				"found":           true,
				"id":              g.ID,
				"term":            g.Term,
				"definition":      g.Definition,
				"synonyms":        g.Synonyms,
				"context":         pgTextOrEmpty(g.Context),
				"owner_function":  pgTextOrEmpty(g.OwnerFunction),
				"status":          g.Status,
				"data_product_id": nullUUIDString(g.DataProductID),
			}
			if g.DataProductID.Valid {
				if dp, err := deps.Queries.GetDataProductByID(ctx, g.DataProductID.UUID); err == nil {
					if refusal, refused := contractRefusal(dp, "lookup_definition"); refused {
						var r map[string]any
						_ = json.Unmarshal([]byte(refusal), &r)
						payload["metric_error"] = r["error"]
					} else if m := metricContractMap(dp); m != nil {
						payload["metric"] = m
					}
				}
			}
			out, _ := json.Marshal(payload)
			return string(out), nil
		},
	}
}

func listCertifiedObjectsTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name: "list_certified_objects",
		Description: "List certified (production) data products and/or glossary terms bound to this agent. " +
			"Optional kind filter: entity|event|tabular|document|metric|relationship|rule|glossary (tabular = SQL tables; omit kind to list all). " +
			"Metric data products include formula, grain, and anchors.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"kind": map[string]interface{}{
					"type":        "string",
					"description": "Optional filter: entity, event, tabular, document, metric, relationship, rule, or glossary. Omit to list all",
				},
			},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				Kind string `json:"kind"`
			}
			_ = json.Unmarshal(args, &params)
			kind := strings.ToLower(strings.TrimSpace(params.Kind))

			items := make([]map[string]any, 0, 16)
			refused := make([]json.RawMessage, 0)
			includeDP := kind == "" || (kind != "glossary")
			includeGloss := kind == "" || kind == "glossary"

			boundDPIDs := deps.dpIDs()
			if includeDP && len(boundDPIDs) > 0 {
				if deps.Queries == nil {
					return "", fmt.Errorf("catalog queries not configured")
				}
				dps, err := deps.Queries.ListDataProductsByIDs(ctx, boundDPIDs)
				if err != nil {
					return "", fmt.Errorf("list data products: %w", err)
				}
				for _, dp := range dps {
					if !dataproducts.IsProductionStatus(dp.Status) {
						continue
					}
					if kind != "" && kind != "glossary" && !strings.EqualFold(dp.Kind, kind) {
						continue
					}
					if refusal, ok := contractRefusal(dp, "list_certified_objects"); ok {
						refused = append(refused, json.RawMessage(refusal))
						continue
					}
					item := map[string]any{
						"type":              "data_product",
						"id":                dp.ID,
						"name":              dp.Name,
						"display_name":      dp.DisplayName,
						"kind":              dp.Kind,
						"status":            dp.Status,
						"owner_function":    pgTextOrEmpty(dp.OwnerFunction),
						"validation_status": dp.ValidationStatus,
						"description":       pgTextOrEmpty(dp.Description),
						"formula":           pgTextOrEmpty(dp.Formula),
						"grain":             pgTextOrEmpty(dp.Grain),
						"anchors":           decodeAnchors(dp.Anchors),
					}
					if m := metricContractMap(dp); m != nil {
						item["metric"] = m
					}
					if isAgentCreatedDP(dp.SourceConfig, uuid.Nil) {
						item["created_by_agent"] = true
					}
					sources, err := dataproducts.DPKnowledgeSources(ctx, deps.Queries, dp.ID)
					if err != nil {
						return "", err
					}
					item["knowledge_sources"] = sources
					for k, v := range recordSchemaSummary(dp) {
						item[k] = v
					}
					for k, v := range sqlSchemaSummary(dp) {
						item[k] = v
					}
					items = append(items, item)
				}
			}

			if includeGloss && len(deps.GlossaryIDs) > 0 {
				gloss, err := deps.Queries.ListGlossaryByIDs(ctx, deps.GlossaryIDs)
				if err != nil {
					return "", fmt.Errorf("list glossary: %w", err)
				}
				for _, g := range gloss {
					items = append(items, map[string]any{
						"type":            "glossary",
						"id":              g.ID,
						"term":            g.Term,
						"definition":      g.Definition,
						"synonyms":        g.Synonyms,
						"owner_function":  pgTextOrEmpty(g.OwnerFunction),
						"status":          g.Status,
						"data_product_id": nullUUIDString(g.DataProductID),
					})
				}
			}

			res := map[string]any{"count": len(items), "items": items}
			if len(refused) > 0 {
				res["refused"] = refused
				if len(items) == 0 {
					res["ok"] = false
					res["error"] = map[string]any{"code": dataproducts.CodeContractFailed}
				}
			}
			out, _ := json.Marshal(res)
			return string(out), nil
		},
	}
}

// recordSchemaSummary exposes has_records, natural_key and compact {name,type} columns of a DP records table.
func recordSchemaSummary(dp db.GratiaDataProduct) map[string]any {
	if !dp.RecordsRelation.Valid || dp.RecordsRelation.String == "" {
		return nil
	}
	out := map[string]any{"has_records": true}
	schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	if err != nil {
		return out
	}
	if len(schema.NaturalKey) > 0 {
		out["natural_key"] = schema.NaturalKey
	}
	cols := make([]map[string]string, 0, len(schema.Fields))
	for _, f := range dataproducts.UserFieldsExcludingSystem(schema) {
		cols = append(cols, map[string]string{"name": strings.ToLower(f.Name), "type": f.Type})
	}
	out["columns"] = cols
	return out
}

func metricContractMap(dp db.GratiaDataProduct) map[string]any {
	if !strings.EqualFold(dp.Kind, "metric") || !dataproducts.IsProductionStatus(dp.Status) {
		return nil
	}
	return map[string]any{
		"name":           dp.Name,
		"display_name":   dp.DisplayName,
		"formula":        pgTextOrEmpty(dp.Formula),
		"grain":          pgTextOrEmpty(dp.Grain),
		"anchors":        decodeAnchors(dp.Anchors),
		"owner_function": pgTextOrEmpty(dp.OwnerFunction),
	}
}

func decodeAnchors(raw []byte) any {
	if len(raw) == 0 {
		return []any{}
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil || v == nil {
		return []any{}
	}
	return v
}

func pgTextOrEmpty(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

func nullUUIDString(id uuid.NullUUID) any {
	if id.Valid {
		return id.UUID.String()
	}
	return nil
}

// sqlSchemaSummary exposes live SQL relation metadata, columns, glossary links, and FKs for sql_query DPs.
func sqlSchemaSummary(dp db.GratiaDataProduct) map[string]any {
	srcCfg, err := dataproducts.ParseSQLSourceConfig(dp)
	if err != nil {
		return nil
	}
	out := map[string]any{
		"source_type":   "sql_query",
		"datasource_id": srcCfg.DatasourceID,
		"relation":      srcCfg.RelationKey(),
		"relation_kind": srcCfg.RelationKind,
	}
	schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	if err != nil {
		return out
	}
	if len(schema.PrimaryKey) > 0 {
		out["primary_key"] = schema.PrimaryKey
	}
	cols := make([]map[string]any, 0, len(schema.Fields))
	for _, f := range schema.Fields {
		c := map[string]any{"name": strings.ToLower(f.Name), "type": f.Type}
		if f.Description != "" {
			c["description"] = f.Description
		}
		if f.PIIHandling != "" {
			c["pii_handling"] = f.PIIHandling
		}
		if f.GlossaryTerm != "" {
			c["glossary_term"] = f.GlossaryTerm
		}
		if f.Ref != "" {
			c["ref"] = f.Ref
		}
		cols = append(cols, c)
	}
	out["columns"] = cols
	return out
}
