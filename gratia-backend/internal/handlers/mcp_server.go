package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/build"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"
	gratiamiddleware "gratia/internal/middleware"
	"gratia/internal/rbac"
	"gratia/internal/resourceacl"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const mcpProtocolVersion = "2025-03-26"

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      any           `json:"id,omitempty"`
	Result  any           `json:"result,omitempty"`
	Error   *jsonRPCError `json:"error,omitempty"`
}

type mcpToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func writeRPCResult(w http.ResponseWriter, id, result any) {
	httpx.WriteJSON(w, http.StatusOK, jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

func writeRPCError(w http.ResponseWriter, id any, code int, msg string) {
	httpx.WriteJSON(w, http.StatusOK, jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &jsonRPCError{Code: code, Message: msg},
	})
}

func mcpTextResult(v any, isErr bool) map[string]any {
	b, _ := json.Marshal(v)
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(b)}},
		"isError": isErr,
	}
}

func mcpCanWrite(ctx context.Context, q *db.Queries, uid uuid.UUID) bool {
	if !auth.HasScope(ctx, "dp:write") {
		return false
	}
	ok, err := rbac.Shared(q).HasPermission(ctx, uid, "data_products.records_write")
	return err == nil && ok
}

func mcpCanReadDP(ctx context.Context, q *db.Queries, uid uuid.UUID) bool {
	if !auth.HasScope(ctx, "dp:read") {
		return false
	}
	ok, err := rbac.Shared(q).HasPermission(ctx, uid, "data_products.records_read")
	if err == nil && ok {
		return true
	}
	ok2, err2 := rbac.Shared(q).HasPermission(ctx, uid, "knowledge.read")
	return err2 == nil && ok2
}

func mcpCanReadGlossary(ctx context.Context, q *db.Queries, uid uuid.UUID) bool {
	if !auth.HasScope(ctx, "glossary:read") {
		return false
	}
	ok, err := rbac.Shared(q).HasPermission(ctx, uid, "knowledge.read")
	return err == nil && ok
}

func mcpDPVisible(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct) (bool, error) {
	if !auth.IsDPAllowed(ctx, dp.ID) {
		return false, nil
	}
	return resourceacl.Visible(ctx, q, resourceacl.TypeDataProduct, dp.ID, dpOwnerID(dp))
}

func mcpDPWritable(ctx context.Context, q *db.Queries, uid uuid.UUID, dp db.GratiaDataProduct) (bool, error) {
	vis, err := mcpDPVisible(ctx, q, dp)
	if err != nil || !vis {
		return false, err
	}
	hasACL, err := resourceacl.HasACL(ctx, q, resourceacl.TypeDataProduct, dp.ID)
	if err != nil {
		return false, err
	}
	if !hasACL {
		return true, nil
	}
	if owner := dpOwnerID(dp); owner != uuid.Nil && owner == uid {
		return true, nil
	}
	if ok, err := rbac.Shared(q).HasPermission(ctx, uid, "rbac.manage"); err == nil && ok {
		return true, nil
	}
	return resourceacl.CanWriteDataProduct(ctx, q, dp.ID)
}

func mcpToolCatalog(canReadDP, canWriteDP, canReadGlossary bool) []mcpToolDef {
	tools := []mcpToolDef{}
	if canReadDP {
		tools = append(tools,
			mcpToolDef{
				Name:        "list_data_products",
				Description: "List Data Products visible to the caller.",
				InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			},
			mcpToolDef{
				Name:        "describe_data_product",
				Description: "Return schema, metric contract, effective PII rules, linked Knowledge sources, and linked glossary terms for a Data Product.",
				InputSchema: map[string]any{
					"type":       "object",
					"properties": map[string]any{"data_product_id": map[string]any{"type": "string"}},
					"required":   []string{"data_product_id"},
				},
			},
			mcpToolDef{
				Name:        "list_records",
				Description: "List governed records of a materialized Data Product (keyset pagination, typed filters, RLS & PII masking).",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"data_product_id": map[string]any{"type": "string"},
						"limit":           map[string]any{"type": "integer"},
						"cursor":          map[string]any{"type": "string"},
						"search":          map[string]any{"type": "string"},
						"filters":         map[string]any{"type": "object"},
					},
					"required": []string{"data_product_id"},
				},
			},
			mcpToolDef{
				Name:        "get_record",
				Description: "Get a single record by id or external_key from a materialized Data Product.",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"data_product_id": map[string]any{"type": "string"},
						"record_id":       map[string]any{"type": "string"},
					},
					"required": []string{"data_product_id", "record_id"},
				},
			},
			mcpToolDef{
				Name:        "aggregate_records",
				Description: "Run governed count/sum/avg/min/max aggregation over a materialized Data Product.",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"data_product_id": map[string]any{"type": "string"},
						"op":              map[string]any{"type": "string"},
						"field":           map[string]any{"type": "string"},
						"group_by":        map[string]any{"type": "string"},
						"filters":         map[string]any{"type": "object"},
						"search":          map[string]any{"type": "string"},
						"limit":           map[string]any{"type": "integer"},
					},
					"required": []string{"data_product_id"},
				},
			},
			mcpToolDef{
				Name:        "search_data_product",
				Description: "Search Knowledge collections linked to a production Data Product (hybrid vector + lexical search, ACL-filtered). Optionally run a governed read-only SQL query on a sql_query Data Product.",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"data_product_id": map[string]any{"type": "string"},
						"query":           map[string]any{"type": "string"},
						"top_k":           map[string]any{"type": "integer", "description": "Default 10, max 50"},
						"sql":             map[string]any{"type": "string"},
						"limit":           map[string]any{"type": "integer"},
					},
					"required": []string{"data_product_id", "query"},
				},
			},
			mcpToolDef{
				Name:        "query_sql_data_product",
				Description: "Execute a governed read-only SQL query against a sql_query Data Product.",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"data_product_id": map[string]any{"type": "string"},
						"sql":             map[string]any{"type": "string"},
						"limit":           map[string]any{"type": "integer"},
					},
					"required": []string{"data_product_id"},
				},
			},
		)
	}
	if canReadGlossary {
		tools = append(tools,
			mcpToolDef{
				Name:        "list_glossary",
				Description: "List published Gold glossary terms.",
				InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			},
			mcpToolDef{
				Name:        "lookup_glossary",
				Description: "Lookup a certified glossary term or synonym.",
				InputSchema: map[string]any{
					"type":       "object",
					"properties": map[string]any{"term": map[string]any{"type": "string"}},
					"required":   []string{"term"},
				},
			},
		)
	}
	if canWriteDP {
		tools = append(tools,
			mcpToolDef{
				Name:        "upsert_record",
				Description: "Insert or update a record in a production materialized Data Product (enforces schema, RLS, and blocks masked PII writes).",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"data_product_id": map[string]any{"type": "string"},
						"external_key":    map[string]any{"type": "string"},
						"values":          map[string]any{"type": "object"},
						"if_match":        map[string]any{"type": "string"},
					},
					"required": []string{"data_product_id", "values"},
				},
			},
			mcpToolDef{
				Name:        "patch_record",
				Description: "Partially update an existing alive record in a production materialized Data Product.",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"data_product_id": map[string]any{"type": "string"},
						"record_id":       map[string]any{"type": "string"},
						"values":          map[string]any{"type": "object"},
						"if_match":        map[string]any{"type": "string"},
					},
					"required": []string{"data_product_id", "record_id", "values"},
				},
			},
			mcpToolDef{
				Name:        "delete_record",
				Description: "Soft-delete a record in a production materialized Data Product.",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"data_product_id": map[string]any{"type": "string"},
						"record_id":       map[string]any{"type": "string"},
					},
					"required": []string{"data_product_id", "record_id"},
				},
			},
		)
	}
	return tools
}

// GovernedMCPServerHandler POST /api/v1/mcp (stateless Streamable HTTP JSON-RPC 2.0, 2025-03-26).
func GovernedMCPServerHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Anti-DNS-rebinding: if a browser Origin header is present, it MUST be in the explicit allowlist.
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if !gratiamiddleware.IsOriginAllowed(ctx, origin) {
			httpx.WriteError(w, http.StatusForbidden, "origin not allowed")
			return
		}
	}
	if !auth.HasScope(ctx, "mcp") {
		httpx.WriteError(w, http.StatusForbidden, "insufficient_scope: mcp")
		return
	}
	uidStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	uid, err := uuid.Parse(uidStr)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid user")
		return
	}

	var req jsonRPCRequest
	if !decodeRecordJSON(w, r, &req) {
		return
	}
	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		writeRPCError(w, req.ID, -32600, "invalid jsonrpc version")
		return
	}

	q := db.New(db.Pool)
	canReadDP := mcpCanReadDP(ctx, q, uid)
	canWriteDP := mcpCanWrite(ctx, q, uid)
	canReadGlossary := mcpCanReadGlossary(ctx, q, uid)

	switch req.Method {
	case "initialize":
		writeRPCResult(w, req.ID, map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"serverInfo":      map[string]any{"name": "gratiamesh", "version": build.ReleaseVersion()},
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
			},
		})
	case "notifications/initialized":
		w.WriteHeader(http.StatusAccepted)
	case "ping":
		writeRPCResult(w, req.ID, map[string]any{})
	case "tools/list":
		writeRPCResult(w, req.ID, map[string]any{
			"tools": mcpToolCatalog(canReadDP, canWriteDP, canReadGlossary),
		})
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.Name) == "" {
			writeRPCError(w, req.ID, -32602, "invalid tools/call params")
			return
		}
		res, isErr := executeMCPTool(ctx, q, uid, p.Name, p.Arguments, canReadDP, canWriteDP, canReadGlossary)
		audit.Record(ctx, q, audit.Event{
			Action: "mcp.tool.call", ResourceType: "mcp",
			ResourceID: p.Name, Summary: "mcp tool call: " + p.Name,
			Detail: map[string]any{"channel": "mcp", "tool": p.Name, "is_error": isErr},
		})
		writeRPCResult(w, req.ID, mcpTextResult(res, isErr))
	case "resources/list":
		resources := []map[string]any{}
		if canReadDP {
			if dps, err := q.ListAllDataProducts(ctx); err == nil {
				for _, dp := range dps {
					if vis, _ := mcpDPVisible(ctx, q, dp); vis {
						resources = append(resources, map[string]any{
							"uri":      "gratia://data-products/" + dp.ID.String() + "/schema",
							"name":     dp.Name + " schema",
							"mimeType": "application/json",
						})
					}
				}
			}
		}
		if canReadGlossary {
			if terms, err := q.ListProductionGlossary(ctx); err == nil {
				for _, g := range terms {
					resources = append(resources, map[string]any{
						"uri":      "gratia://glossary/" + url.PathEscape(g.Term),
						"name":     g.Term,
						"mimeType": "application/json",
					})
				}
			}
		}
		writeRPCResult(w, req.ID, map[string]any{"resources": resources})
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.URI == "" {
			writeRPCError(w, req.ID, -32602, "uri required")
			return
		}
		data, rerr := readMCPResource(ctx, q, p.URI, canReadDP, canReadGlossary)
		if rerr != nil {
			writeRPCError(w, req.ID, -32002, rerr.Error())
			return
		}
		b, _ := json.Marshal(data)
		writeRPCResult(w, req.ID, map[string]any{
			"contents": []map[string]any{{
				"uri":      p.URI,
				"mimeType": "application/json",
				"text":     string(b),
			}},
		})
	default:
		writeRPCError(w, req.ID, -32601, "method not found: "+req.Method)
	}
}

func strArg(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return strings.TrimSpace(v)
}

func intArg(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return 0
	}
}

func strMapArg(m map[string]any, key string) map[string]string {
	raw, ok := m[key].(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		out[k] = fmt.Sprint(v)
	}
	return out
}

func loadMCPDP(ctx context.Context, q *db.Queries, rawID string) (db.GratiaDataProduct, error) {
	id, err := uuid.Parse(strings.TrimSpace(rawID))
	if err != nil {
		return db.GratiaDataProduct{}, fmt.Errorf("invalid data_product_id")
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		return db.GratiaDataProduct{}, fmt.Errorf("data product not found")
	}
	vis, err := mcpDPVisible(ctx, q, dp)
	if err != nil || !vis {
		return db.GratiaDataProduct{}, fmt.Errorf("access denied to data product")
	}
	return dp, nil
}

func executeMCPTool(ctx context.Context, q *db.Queries, uid uuid.UUID, name string, args map[string]any, canReadDP, canWriteDP, canReadGlossary bool) (any, bool) {
	if args == nil {
		args = map[string]any{}
	}
	switch name {
	case "list_data_products":
		if !canReadDP {
			return map[string]any{"error": "forbidden: dp:read required"}, true
		}
		all, err := q.ListAllDataProducts(ctx)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		items := []map[string]any{}
		for _, dp := range all {
			if vis, _ := mcpDPVisible(ctx, q, dp); vis {
				items = append(items, map[string]any{
					"id":              dp.ID.String(),
					"name":            dp.Name,
					"status":          dp.Status,
					"source_type":     dp.SourceType,
					"records_enabled": dp.RecordsEnabled,
					"description":     dp.Description,
				})
			}
		}
		return map[string]any{"items": items, "count": len(items)}, false

	case "describe_data_product":
		if !canReadDP {
			return map[string]any{"error": "forbidden: dp:read required"}, true
		}
		dp, err := loadMCPDP(ctx, q, strArg(args, "data_product_id"))
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
		pii, _ := dataproducts.GetDPMergedPII(ctx, db.Pool, q, dp.ID)
		sources, err := dataproducts.DPKnowledgeSources(ctx, q, dp.ID)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		out := map[string]any{
			"knowledge_sources":  sources,
			"id":                 dp.ID.String(),
			"name":               dp.Name,
			"status":             dp.Status,
			"source_type":        dp.SourceType,
			"records_enabled":    dp.RecordsEnabled,
			"consumption_policy": dp.ConsumptionPolicy,
			"validation_status":  dp.ValidationStatus,
			"attribute_schema":   schema,
			"pii":                pii,
		}
		if canReadGlossary {
			terms, err := q.ListProductionGlossary(ctx)
			if err != nil {
				return map[string]any{"error": err.Error()}, true
			}
			linked := []map[string]any{}
			for _, g := range terms {
				if g.DataProductID.Valid && g.DataProductID.UUID == dp.ID {
					linked = append(linked, map[string]any{"id": g.ID.String(), "term": g.Term, "definition": g.Definition})
				}
			}
			out["glossary_terms"] = linked
		}
		return out, false

	case "list_records":
		if !canReadDP {
			return map[string]any{"error": "forbidden: dp:read required"}, true
		}
		dp, err := loadMCPDP(ctx, q, strArg(args, "data_product_id"))
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		if !dataproducts.IsProductionStatus(dp.Status) {
			return map[string]any{"error": "data product not in production", "code": "data_product_not_in_production"}, true
		}
		if allow, code := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy); !allow {
			return map[string]any{"error": "data contract failing", "code": code}, true
		}
		store, err := recordStoreForScoped(ctx, q, dp)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		res, err := store.ListRecordsKeyset(ctx, dataproducts.ListRecordsOpts{
			Limit:         intArg(args, "limit"),
			Cursor:        strArg(args, "cursor"),
			Search:        strArg(args, "search"),
			Filters:       strMapArg(args, "filters"),
			StrictFilters: true,
		})
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		return map[string]any{"items": res.Items, "count": len(res.Items), "has_more": res.HasMore, "next_cursor": res.NextCursor}, false

	case "get_record":
		if !canReadDP {
			return map[string]any{"error": "forbidden: dp:read required"}, true
		}
		dp, err := loadMCPDP(ctx, q, strArg(args, "data_product_id"))
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		if !dataproducts.IsProductionStatus(dp.Status) {
			return map[string]any{"error": "data product not in production", "code": "data_product_not_in_production"}, true
		}
		if allow, code := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy); !allow {
			return map[string]any{"error": "data contract failing", "code": code}, true
		}
		store, err := recordStoreForScoped(ctx, q, dp)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		row, err := store.GetRecord(ctx, strArg(args, "record_id"), false)
		if err == pgx.ErrNoRows {
			return map[string]any{"error": "record not found"}, true
		}
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		return map[string]any{"record": row, "etag": dataproducts.RecordETag(row)}, false

	case "aggregate_records":
		if !canReadDP {
			return map[string]any{"error": "forbidden: dp:read required"}, true
		}
		dp, err := loadMCPDP(ctx, q, strArg(args, "data_product_id"))
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		if !dataproducts.IsProductionStatus(dp.Status) {
			return map[string]any{"error": "data product not in production", "code": "data_product_not_in_production"}, true
		}
		if allow, code := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy); !allow {
			return map[string]any{"error": "data contract failing", "code": code}, true
		}
		store, err := recordStoreForScoped(ctx, q, dp)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		rows, err := store.AggregateRecords(ctx, strArg(args, "op"), strArg(args, "field"), strArg(args, "group_by"), strMapArg(args, "filters"), strArg(args, "search"), intArg(args, "limit"))
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		return map[string]any{"items": rows, "count": len(rows)}, false

	case "query_sql_data_product":
		if !canReadDP {
			return map[string]any{"error": "forbidden: dp:read required"}, true
		}
		dp, err := loadMCPDP(ctx, q, strArg(args, "data_product_id"))
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		if !dataproducts.IsProductionStatus(dp.Status) {
			return map[string]any{"error": "data product not in production", "code": "data_product_not_in_production"}, true
		}
		if allow, code := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy); !allow {
			return map[string]any{"error": "data contract failing", "code": code}, true
		}
		if dp.SourceType != "sql_query" {
			return map[string]any{"error": "data product is not a sql_query source"}, true
		}
		lim := intArg(args, "limit")
		if lim <= 0 || lim > 200 {
			lim = 50
		}
		parsed, meta, status, errMsg := runSQLDataProductQuery(ctx, q, dp, strArg(args, "sql"), lim, "mcp_sql_query")
		if errMsg != "" || status >= 400 {
			return map[string]any{"error": errMsg, "result": parsed, "trace": meta}, true
		}
		return map[string]any{"result": parsed, "trace": meta}, false

	case "search_data_product":
		if !canReadDP {
			return map[string]any{"error": "forbidden: dp:read required"}, true
		}
		dp, err := loadMCPDP(ctx, q, strArg(args, "data_product_id"))
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		if !dataproducts.IsProductionStatus(dp.Status) {
			return map[string]any{"error": "data product not in production", "code": "data_product_not_in_production"}, true
		}
		if allow, code := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy); !allow {
			return map[string]any{"error": "data contract failing", "code": code}, true
		}
		out, status := runDPSearch(ctx, q, dp, dpSearchRequest{
			Query: strArg(args, "query"), TopK: intArg(args, "top_k"),
			SQL: strArg(args, "sql"), Limit: intArg(args, "limit"),
		}, "mcp")
		return out, status >= 400

	case "list_glossary":
		if !canReadGlossary {
			return map[string]any{"error": "forbidden: glossary:read required"}, true
		}
		terms, err := q.ListProductionGlossary(ctx)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		items := make([]map[string]any, 0, len(terms))
		for _, g := range terms {
			items = append(items, map[string]any{
				"id":         g.ID.String(),
				"term":       g.Term,
				"definition": g.Definition,
				"synonyms":   g.Synonyms,
				"status":     g.Status,
			})
		}
		return map[string]any{"items": items, "count": len(items)}, false

	case "lookup_glossary":
		if !canReadGlossary {
			return map[string]any{"error": "forbidden: glossary:read required"}, true
		}
		term := strArg(args, "term")
		if term == "" {
			return map[string]any{"error": "term required"}, true
		}
		terms, err := q.ListProductionGlossary(ctx)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		lt := strings.ToLower(term)
		matches := []map[string]any{}
		for _, g := range terms {
			matched := strings.EqualFold(g.Term, term) || strings.Contains(strings.ToLower(g.Term), lt)
			if !matched {
				for _, syn := range g.Synonyms {
					if strings.EqualFold(syn, term) || strings.Contains(strings.ToLower(syn), lt) {
						matched = true
						break
					}
				}
			}
			if matched {
				matches = append(matches, map[string]any{
					"id":         g.ID.String(),
					"term":       g.Term,
					"definition": g.Definition,
					"synonyms":   g.Synonyms,
				})
			}
		}
		return map[string]any{"items": matches, "count": len(matches)}, false

	case "upsert_record", "patch_record", "delete_record":
		if !canWriteDP {
			return map[string]any{"error": "forbidden: dp:write scope and data_products.records_write permission required"}, true
		}
		dp, err := loadMCPDP(ctx, q, strArg(args, "data_product_id"))
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		if !dataproducts.IsProductionStatus(dp.Status) {
			return map[string]any{"error": "data product not in production"}, true
		}
		writable, err := mcpDPWritable(ctx, q, uid, dp)
		if err != nil || !writable {
			return map[string]any{"error": "data product write restricted"}, true
		}
		store, err := recordStoreForScoped(ctx, q, dp)
		if err != nil {
			return map[string]any{"error": err.Error()}, true
		}
		if name == "delete_record" {
			if err := store.SoftDelete(ctx, strArg(args, "record_id")); err != nil {
				return map[string]any{"error": err.Error()}, true
			}
			return map[string]any{"deleted": true}, false
		}
		vals, _ := args["values"].(map[string]any)
		norm := map[string]any{}
		for k, v := range vals {
			norm[strings.ToLower(k)] = v
		}
		ek := strArg(args, "external_key")
		noResurrect := false
		if name == "patch_record" {
			existing, err := store.GetRecord(ctx, strArg(args, "record_id"), false)
			if err != nil {
				return map[string]any{"error": "record not found"}, true
			}
			ek, _ = existing["external_key"].(string)
			noResurrect = true
		} else if ek == "" {
			ek = dataproducts.ExternalKeyFromValues(store.Schema, norm, "", 0)
		}
		row, err := store.UpsertRecordWithOpts(ctx, ek, norm, "api", nil, &uid, dataproducts.UpsertOpts{
			IfMatch:      strArg(args, "if_match"),
			NoResurrect:  noResurrect,
			StrictSchema: true,
		})
		if err != nil {
			code := ""
			if errors.Is(err, dataproducts.ErrMaskedColumnWrite) {
				code = "masked_column_write_forbidden"
			}
			return map[string]any{"error": err.Error(), "code": code}, true
		}
		return map[string]any{"record": row, "etag": dataproducts.RecordETag(row)}, false

	default:
		return map[string]any{"error": "unknown tool: " + name}, true
	}
}

func readMCPResource(ctx context.Context, q *db.Queries, uri string, canReadDP, canReadGlossary bool) (any, error) {
	if strings.HasPrefix(uri, "gratia://data-products/") && strings.HasSuffix(uri, "/schema") {
		if !canReadDP {
			return nil, fmt.Errorf("forbidden")
		}
		rawID := strings.TrimSuffix(strings.TrimPrefix(uri, "gratia://data-products/"), "/schema")
		dp, err := loadMCPDP(ctx, q, rawID)
		if err != nil {
			return nil, err
		}
		schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
		pii, _ := dataproducts.GetDPMergedPII(ctx, db.Pool, q, dp.ID)
		return map[string]any{
			"id":               dp.ID.String(),
			"name":             dp.Name,
			"attribute_schema": schema,
			"pii":              pii,
		}, nil
	}
	if strings.HasPrefix(uri, "gratia://glossary/") {
		if !canReadGlossary {
			return nil, fmt.Errorf("forbidden")
		}
		term, _ := url.PathUnescape(strings.TrimPrefix(uri, "gratia://glossary/"))
		terms, err := q.ListProductionGlossary(ctx)
		if err != nil {
			return nil, err
		}
		for _, g := range terms {
			if strings.EqualFold(g.Term, term) {
				return map[string]any{
					"id":         g.ID.String(),
					"term":       g.Term,
					"definition": g.Definition,
					"synonyms":   g.Synonyms,
					"status":     g.Status,
				}, nil
			}
		}
		return nil, fmt.Errorf("glossary term not found")
	}
	return nil, fmt.Errorf("unsupported resource uri")
}
