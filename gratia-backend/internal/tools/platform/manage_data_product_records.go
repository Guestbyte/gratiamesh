package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func init() {
	register("data_products.records.list", actionListDPRecords)
	register("data_products.records.upsert", actionUpsertDPRecord)
}

func actionListDPRecords(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		DataProductID string `json:"data_product_id"`
		Limit         int    `json:"limit"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.DataProductID))
	if err != nil {
		return "", fmt.Errorf("data_product_id required")
	}
	dp, err := queries.GetDataProductByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("data product not found")
	}
	if !dp.RecordsRelation.Valid {
		return "", fmt.Errorf("no records relation")
	}
	rel := dp.RecordsRelation.String
	if i := strings.LastIndex(rel, "."); i >= 0 {
		rel = rel[i+1:]
	}
	schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	scope, serr := dataproducts.BuildRecordScope(ctx, db.Pool, queries, dp, schema)
	if serr != nil {
		return "", serr
	}
	store := dataproducts.RecordStore{Pool: db.Pool, Relation: rel, Schema: schema, Scope: scope}
	limit := params.Limit
	if limit <= 0 {
		limit = 30
	}
	rows, err := store.ListRecords(ctx, limit, 0, false, nil)
	if err != nil {
		return "", err
	}
	out, _ := json.Marshal(map[string]any{"count": len(rows), "items": rows})
	return string(out), nil
}

func actionUpsertDPRecord(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		DataProductID string         `json:"data_product_id"`
		ExternalKey   string         `json:"external_key"`
		Values        map[string]any `json:"values"`
		Confirm       bool           `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "data_products.records.upsert"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.DataProductID))
	if err != nil {
		return "", fmt.Errorf("data_product_id required")
	}
	dp, err := queries.GetDataProductByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("data product not found")
	}
	if !dp.RecordsRelation.Valid {
		return "", fmt.Errorf("no records relation")
	}
	rel := dp.RecordsRelation.String
	if i := strings.LastIndex(rel, "."); i >= 0 {
		rel = rel[i+1:]
	}
	schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	scope, serr := dataproducts.BuildRecordScope(ctx, db.Pool, queries, dp, schema)
	if serr != nil {
		return "", serr
	}
	store := dataproducts.RecordStore{Pool: db.Pool, Relation: rel, Schema: schema, Scope: scope}
	norm := map[string]any{}
	for k, v := range params.Values {
		norm[strings.ToLower(k)] = v
	}
	ek := strings.TrimSpace(params.ExternalKey)
	if ek == "" {
		ek = dataproducts.ExternalKeyFromValues(schema, norm, "", 0)
	}
	row, err := store.UpsertRecord(ctx, ek, norm, "api", nil, nil)
	if err != nil {
		return "", err
	}
	out, _ := json.Marshal(row)
	return string(out), nil
}
