package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RecordTools returns list/get/upsert/delete_record for bound data products.
func RecordTools(deps CatalogToolDeps) []agents.Tool {
	if len(deps.DataProductIDs) == 0 {
		return nil
	}
	return []agents.Tool{
		listRecordsTool(deps),
		getRecordTool(deps),
		upsertRecordTool(deps),
		deleteRecordTool(deps),
	}
}

func resolveBoundDP(ctx context.Context, deps CatalogToolDeps, idOrName string) (db.GratiaDataProduct, error) {
	if deps.Queries == nil {
		return db.GratiaDataProduct{}, fmt.Errorf("catalog queries not configured")
	}
	dps, err := deps.Queries.ListDataProductsByIDs(ctx, deps.DataProductIDs)
	if err != nil {
		return db.GratiaDataProduct{}, err
	}
	idOrName = strings.TrimSpace(idOrName)
	for _, dp := range dps {
		if dp.ID.String() == idOrName || strings.EqualFold(dp.Name, idOrName) {
			return dp, nil
		}
	}
	return db.GratiaDataProduct{}, fmt.Errorf("data product not bound or not found")
}

func storeForDP(dp db.GratiaDataProduct) (dataproducts.RecordStore, error) {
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
	return dataproducts.RecordStore{Pool: db.Pool, Relation: rel, Schema: schema}, nil
}

func listRecordsTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "list_records",
		Description: "List records of a bound data product (excludes soft-deleted). Filter by external_key or field query params.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product": map[string]interface{}{"type": "string", "description": "DP id or name"},
				"limit":        map[string]interface{}{"type": "integer"},
				"external_key": map[string]interface{}{"type": "string"},
			},
			"required": []string{"data_product"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct string `json:"data_product"`
				Limit       int    `json:"limit"`
				ExternalKey string `json:"external_key"`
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
			store, err := storeForDP(dp)
			if err != nil {
				return "", err
			}
			filters := map[string]string{}
			if p.ExternalKey != "" {
				filters["external_key"] = p.ExternalKey
			}
			rows, err := store.ListRecords(ctx, p.Limit, 0, false, filters)
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(map[string]any{"count": len(rows), "items": rows})
			return string(out), nil
		},
	}
}

func getRecordTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "get_record",
		Description: "Get one record by id or external_key from a bound data product.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product": map[string]interface{}{"type": "string"},
				"id":           map[string]interface{}{"type": "string", "description": "Record id or external_key"},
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
			if refusal, refused := contractRefusal(dp, "get_record"); refused {
				return refusal, nil
			}
			store, err := storeForDP(dp)
			if err != nil {
				return "", err
			}
			row, err := store.GetRecord(ctx, p.ID, false)
			if err == pgx.ErrNoRows {
				out, _ := json.Marshal(map[string]any{"found": false})
				return string(out), nil
			}
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(map[string]any{"found": true, "record": row})
			return string(out), nil
		},
	}
}

func upsertRecordTool(deps CatalogToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "upsert_record",
		Description: "Insert or update a record on a bound data product. Marks fields as agent overrides.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"data_product": map[string]interface{}{"type": "string"},
				"external_key": map[string]interface{}{"type": "string"},
				"values":       map[string]interface{}{"type": "object"},
			},
			"required": []string{"data_product", "values"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var p struct {
				DataProduct string         `json:"data_product"`
				ExternalKey string         `json:"external_key"`
				Values      map[string]any `json:"values"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return "", err
			}
			dp, err := resolveBoundDP(ctx, deps, p.DataProduct)
			if err != nil {
				return "", err
			}
			if refusal, refused := contractRefusal(dp, "upsert_record"); refused {
				return refusal, nil
			}
			store, err := storeForDP(dp)
			if err != nil {
				return "", err
			}
			norm := map[string]any{}
			for k, v := range p.Values {
				norm[strings.ToLower(k)] = v
			}
			ek := strings.TrimSpace(p.ExternalKey)
			if ek == "" {
				ek = dataproducts.ExternalKeyFromValues(store.Schema, norm, "", 0)
			}
			row, err := store.UpsertRecord(ctx, ek, norm, "agent", nil, nil)
			if err != nil {
				return "", err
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
			if refusal, refused := contractRefusal(dp, "delete_record"); refused {
				return refusal, nil
			}
			store, err := storeForDP(dp)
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

// Ensure uuid import used when parsing — keep for future.
var _ = uuid.Nil
