package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/guardrails"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RecordTools returns list/get/aggregate_records for bound data products, plus
// upsert/delete_record only when deps.AllowRecordWrite is set.
func RecordTools(deps CatalogToolDeps) []agents.Tool {
	if len(deps.dpIDs()) == 0 && !deps.autonomousCatalogEnabled() {
		return nil
	}
	out := []agents.Tool{
		listRecordsTool(deps),
		getRecordTool(deps),
		aggregateRecordsTool(deps),
	}
	if deps.hasWritableDP() || deps.autonomousCatalogEnabled() {
		out = append(out, upsertRecordTool(deps), deleteRecordTool(deps))
	}
	for i := range out {
		out[i] = withDPResolution(out[i])
	}
	return out
}

func canWriteDP(deps CatalogToolDeps, id uuid.UUID) bool {
	return deps.canWrite(id)
}

func resolveBoundDP(ctx context.Context, deps CatalogToolDeps, idOrName string) (db.GratiaDataProduct, error) {
	if deps.Queries == nil {
		return db.GratiaDataProduct{}, fmt.Errorf("catalog queries not configured")
	}
	boundIDs := deps.dpIDs()
	if len(boundIDs) == 0 {
		return db.GratiaDataProduct{}, fmt.Errorf("data product %q not bound or not found; no data products available to this agent", strings.TrimSpace(idOrName))
	}
	dps, err := deps.Queries.ListDataProductsByIDs(ctx, boundIDs)
	if err != nil {
		return db.GratiaDataProduct{}, err
	}
	idOrName = strings.TrimSpace(idOrName)
	for _, dp := range dps {
		if dp.ID.String() == idOrName || strings.EqualFold(dp.Name, idOrName) {
			return dp, nil
		}
	}

	var matches []db.GratiaDataProduct
	want := normalizeDPName(idOrName)
	if want != "" {
		for _, dp := range dps {
			if normalizeDPName(dp.Name) == want || normalizeDPName(dpNameSuffix.ReplaceAllString(dp.Name, "")) == want {
				matches = append(matches, dp)
			}
		}
	}
	if len(matches) == 1 {
		if note, ok := ctx.Value(dpResolutionKey{}).(*dpResolution); ok {
			note.Requested = idOrName
			note.Resolved = matches[0].Name
		}
		return matches[0], nil
	}

	listed := dps
	reason := fmt.Errorf("data product %q not bound or not found", idOrName)
	if len(matches) > 1 {
		listed = matches
		reason = fmt.Errorf("data product %q is ambiguous", idOrName)
	}
	var names []string
	for _, dp := range listed {
		if auth.IsDPAllowed(ctx, dp.ID) {
			if len(names) == 20 {
				names = append(names, "...")
				break
			}
			names = append(names, dp.Name)
		}
	}
	if len(names) == 0 {
		return db.GratiaDataProduct{}, fmt.Errorf("%w; no data products available to this agent", reason)
	}
	return db.GratiaDataProduct{}, fmt.Errorf("%w; retry with one of these exact names: %s", reason, strings.Join(names, ", "))
}

// Discovery appends the first 8 hex characters of the finding id to data product names.
var dpNameSuffix = regexp.MustCompile(`-[0-9a-fA-F]{8}$`)

func normalizeDPName(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return r == '-' || r == '_' || r == ' '
	}), "_")
}

type dpResolutionKey struct{}

type dpResolution struct {
	Requested string `json:"requested"`
	Resolved  string `json:"resolved"`
}

func withDPResolution(t agents.Tool) agents.Tool {
	run := t.Run
	t.Run = func(ctx context.Context, args json.RawMessage) (string, error) {
		var note dpResolution
		out, err := run(context.WithValue(ctx, dpResolutionKey{}, &note), args)
		if note.Resolved == "" {
			return out, err
		}
		if err != nil {
			return out, fmt.Errorf("%w (requested data product %q, resolved to %q)", err, note.Requested, note.Resolved)
		}
		out = strings.TrimSpace(out)
		if strings.HasPrefix(out, "{") && json.Valid([]byte(out)) {
			b, _ := json.Marshal(note)
			rest := strings.TrimSpace(out[1:])
			sep := ","
			if rest == "}" {
				sep = ""
			}
			// First field so the note survives truncated evidence.
			return "{\"name_resolution\":" + string(b) + sep + rest, nil
		}
		return out, nil
	}
	return t
}

func storeForDP(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct, piiPolicy string) (dataproducts.RecordStore, error) {
	if !dp.RecordsRelation.Valid || dp.RecordsRelation.String == "" {
		return dataproducts.RecordStore{}, fmt.Errorf("data product has no records table")
	}
	rel := dp.RecordsRelation.String
	if i := strings.LastIndex(rel, "."); i >= 0 {
		rel = rel[i+1:]
	}
	schema, err := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	if err != nil {
		return dataproducts.RecordStore{}, err
	}
	scope, err := dataproducts.BuildRecordScope(ctx, db.Pool, q, dp, schema)
	if err != nil {
		return dataproducts.RecordStore{}, err
	}
	if guardrails.NormalizePIIPolicy(piiPolicy) == "deny" {
		scope, err = dataproducts.ForceMaskPII(ctx, db.Pool, dp, schema, scope)
		if err != nil {
			return dataproducts.RecordStore{}, err
		}
	}
	return dataproducts.RecordStore{Pool: db.Pool, Relation: rel, Schema: schema, Scope: scope}, nil
}

func listRecordsTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name: "list_records",
		Description: "List records of a bound data product (excludes soft-deleted). Use filters for exact field matches " +
			"(e.g. {\"policy_number\": \"COM-0000053\"}), search for partial text across columns, offset to paginate. " +
			"Returns total (real matching count), count, offset and compact items. Default limit 20, max 100.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product":     map[string]interface{}{"type": "string", "description": "DP id or name"},
				"filters":          map[string]interface{}{"type": "object", "description": "Exact match per column, e.g. {\"status\": \"active\"}"},
				"search":           map[string]interface{}{"type": "string", "description": "Partial, case-insensitive text match across columns"},
				"external_key":     map[string]interface{}{"type": "string"},
				"limit":            map[string]interface{}{"type": "integer", "description": "Default 20, max 100"},
				"offset":           map[string]interface{}{"type": "integer"},
				"fields":           map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Columns to return"},
				"include_metadata": map[string]interface{}{"type": "boolean", "description": "Include internal columns (source, timestamps, ...)"},
			},
			"required": []string{"data_product"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct     string         `json:"data_product"`
				Filters         map[string]any `json:"filters"`
				Search          string         `json:"search"`
				ExternalKey     string         `json:"external_key"`
				Limit           int            `json:"limit"`
				Offset          int            `json:"offset"`
				Fields          []string       `json:"fields"`
				IncludeMetadata bool           `json:"include_metadata"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			dp, err := resolveBoundDP(ctx, deps, p.DataProduct)
			if err != nil {
				return "", err
			}
			if refusal, refused := contractRefusal(dp, "list_records"); refused {
				return refusal, nil
			}
			store, err := storeForDP(ctx, deps.Queries, dp, deps.PIIPolicy)
			if err != nil {
				return "", err
			}
			filters := stringFilters(p.Filters)
			if p.ExternalKey != "" {
				filters["external_key"] = p.ExternalKey
			}
			if p.Limit <= 0 {
				p.Limit = 20
			} else if p.Limit > 100 {
				p.Limit = 100
			}
			if p.Offset < 0 {
				p.Offset = 0
			}
			rows, total, err := store.ListRecordsPage(ctx, p.Limit, p.Offset, filters, p.Search)
			if err != nil {
				return "", err
			}
			items, err := compactRows(rows, p.Fields, p.IncludeMetadata)
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(map[string]any{"total": total, "count": len(items), "offset": p.Offset, "items": items})
			return string(out), nil
		},
	}
}

func getRecordTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "get_record",
		Description: "Get one record from a bound data product by id, external_key, or its natural key value (e.g. policy_number).",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product":     map[string]interface{}{"type": "string"},
				"id":               map[string]interface{}{"type": "string", "description": "Record id, external_key or natural key value"},
				"include_metadata": map[string]interface{}{"type": "boolean"},
			},
			"required": []string{"data_product", "id"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct     string `json:"data_product"`
				ID              string `json:"id"`
				IncludeMetadata bool   `json:"include_metadata"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			dp, err := resolveBoundDP(ctx, deps, p.DataProduct)
			if err != nil {
				return "", err
			}
			if refusal, refused := contractRefusal(dp, "get_record"); refused {
				return refusal, nil
			}
			store, err := storeForDP(ctx, deps.Queries, dp, deps.PIIPolicy)
			if err != nil {
				return "", err
			}
			row, err := store.GetRecordByKey(ctx, p.ID, false)
			if err == pgx.ErrNoRows {
				out, _ := json.Marshal(map[string]any{"found": false})
				return string(out), nil
			}
			if err != nil {
				return "", err
			}
			rec, err := dataproducts.CompactRecord(row, nil, p.IncludeMetadata)
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(map[string]any{"found": true, "record": rec})
			return string(out), nil
		},
	}
}

func aggregateRecordsTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name: "aggregate_records",
		Description: "Aggregate records of a bound data product: op=count (default), sum, avg, min, max over a numeric field; " +
			"optional group_by column, filters and search. Use it for \"how many\" and totals instead of listing rows.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product": map[string]interface{}{"type": "string", "description": "DP id or name"},
				"op":           map[string]interface{}{"type": "string", "enum": []string{"count", "sum", "avg", "min", "max"}},
				"field":        map[string]interface{}{"type": "string", "description": "Numeric column (required for sum, avg, min, max)"},
				"group_by":     map[string]interface{}{"type": "string"},
				"filters":      map[string]interface{}{"type": "object"},
				"search":       map[string]interface{}{"type": "string"},
				"limit":        map[string]interface{}{"type": "integer", "description": "Max groups; default 50, max 200"},
			},
			"required": []string{"data_product"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct string         `json:"data_product"`
				Op          string         `json:"op"`
				Field       string         `json:"field"`
				GroupBy     string         `json:"group_by"`
				Filters     map[string]any `json:"filters"`
				Search      string         `json:"search"`
				Limit       int            `json:"limit"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			dp, err := resolveBoundDP(ctx, deps, p.DataProduct)
			if err != nil {
				return "", err
			}
			if refusal, refused := contractRefusal(dp, "aggregate_records"); refused {
				return refusal, nil
			}
			store, err := storeForDP(ctx, deps.Queries, dp, deps.PIIPolicy)
			if err != nil {
				return "", err
			}
			rows, err := store.AggregateRecords(ctx, p.Op, p.Field, p.GroupBy, stringFilters(p.Filters), p.Search, p.Limit)
			if err != nil {
				return "", err
			}
			op := strings.ToLower(strings.TrimSpace(p.Op))
			if op == "" {
				op = "count"
			}
			res := map[string]any{"op": op}
			if p.Field != "" && op != "count" {
				res["field"] = strings.ToLower(p.Field)
			}
			if strings.TrimSpace(p.GroupBy) != "" {
				res["group_by"] = strings.ToLower(strings.TrimSpace(p.GroupBy))
				res["groups"] = rows
			} else if len(rows) == 1 {
				res["value"] = rows[0]["value"]
			}
			out, _ := json.Marshal(res)
			return string(out), nil
		},
	}
}

// stringFilters converts JSON filter values to strings (numbers and booleans included).
func stringFilters(in map[string]any) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		if v != nil {
			out[k] = fmt.Sprint(v)
		}
	}
	return out
}

func compactRows(rows []map[string]any, fields []string, includeMetadata bool) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		c, err := dataproducts.CompactRecord(r, fields, includeMetadata)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func upsertRecordTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name: "upsert_record",
		Description: "Insert or update a record on a bound data product. Marks fields as agent overrides. " +
			"Pass attachment_id (from the user's attached image/PDF note) or archive_attachment=true to durably archive the original file in My Documents (S3) and link it to this record.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product":       map[string]interface{}{"type": "string"},
				"external_key":       map[string]interface{}{"type": "string"},
				"values":             map[string]interface{}{"type": "object"},
				"attachment_id":      map[string]interface{}{"type": "string", "description": "Optional chat attachment UUID to durably archive in S3 and link via document_id"},
				"archive_attachment": map[string]interface{}{"type": "boolean", "description": "If true and attachment_id is omitted, archives the latest attachment from this chat session"},
			},
			"required": []string{"data_product", "values"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct       string         `json:"data_product"`
				ExternalKey       string         `json:"external_key"`
				Values            map[string]any `json:"values"`
				AttachmentID      string         `json:"attachment_id"`
				ArchiveAttachment bool           `json:"archive_attachment"`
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
			if refusal, refused := contractRefusal(dp, "upsert_record"); refused {
				return refusal, nil
			}
			store, err := storeForDP(ctx, deps.Queries, dp, deps.PIIPolicy)
			if err != nil {
				return "", err
			}
			var archived *archivedAttachment
			if strings.TrimSpace(p.AttachmentID) != "" || p.ArchiveAttachment {
				archived, err = archiveChatAttachment(ctx, deps, p.AttachmentID)
				if err != nil {
					return "", err
				}
			}
			norm := map[string]any{}
			for k, v := range p.Values {
				norm[strings.ToLower(k)] = v
			}
			ek := strings.TrimSpace(p.ExternalKey)
			if ek == "" {
				ek = dataproducts.ExternalKeyFromValues(store.Schema, norm, "", 0)
			}
			var docIDPtr *uuid.UUID
			if archived != nil && archived.DocumentID != uuid.Nil {
				id := archived.DocumentID
				docIDPtr = &id
			}
			var createdByPtr *uuid.UUID
			if rawUID, err := auth.CurrentUserID(ctx); err == nil {
				if uid, err := uuid.Parse(strings.TrimSpace(rawUID)); err == nil && uid != uuid.Nil {
					createdByPtr = &uid
				}
			}
			row, err := store.UpsertRecord(ctx, ek, norm, "agent", docIDPtr, createdByPtr)
			if err != nil {
				return "", err
			}
			if archived != nil {
				if archived.DocumentID != uuid.Nil {
					row["archived_document_id"] = archived.DocumentID.String()
				}
				if archived.StorageKey != "" {
					row["archived_storage_key"] = archived.StorageKey
				}
				if archived.PreviewURL != "" {
					row["preview_url"] = archived.PreviewURL
				}
				if archived.DownloadURL != "" {
					row["download_url"] = archived.DownloadURL
				}
			}
			out, _ := json.Marshal(row)
			return string(out), nil
		},
	}
}

func deleteRecordTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "delete_record",
		Description: "Soft-delete a record (sets deleted_at) on a bound data product.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product": map[string]interface{}{"type": "string"},
				"id":           map[string]interface{}{"type": "string"},
			},
			"required": []string{"data_product", "id"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct string `json:"data_product"`
				ID          string `json:"id"`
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
			if refusal, refused := contractRefusal(dp, "delete_record"); refused {
				return refusal, nil
			}
			store, err := storeForDP(ctx, deps.Queries, dp, deps.PIIPolicy)
			if err != nil {
				return "", err
			}
			if err := store.SoftDelete(ctx, p.ID); err == pgx.ErrNoRows {
				return `{"deleted":false}`, nil
			} else if err != nil {
				return "", err
			}
			return `{"deleted":true}`, nil
		},
	}
}
