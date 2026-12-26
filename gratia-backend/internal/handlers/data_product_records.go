package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/metrics"
	"gratia/internal/resourceacl"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func recordStoreFor(dp db.GratiaDataProduct) (dataproducts.RecordStore, error) {
	if !dp.RecordsRelation.Valid || dp.RecordsRelation.String == "" {
		return dataproducts.RecordStore{}, fmt.Errorf("data product has no records relation; certify with records_enabled first")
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

func recordStoreForScoped(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct) (dataproducts.RecordStore, error) {
	store, err := recordStoreFor(dp)
	if err != nil {
		return store, err
	}
	scope, err := dataproducts.BuildRecordScope(ctx, db.Pool, q, dp, store.Schema)
	if err != nil {
		return store, err
	}
	store.Scope = scope
	return store, nil
}

// PutDataProductAttributeSchema PUT /api/v1/knowledge/catalog/products/{pid}/attribute-schema
func PutDataProductAttributeSchema(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var req struct {
		AttributeSchema    json.RawMessage `json:"attribute_schema"`
		RecordsEnabled     *bool           `json:"records_enabled,omitempty"`
		ConfirmDestructive bool            `json:"confirm_destructive,omitempty"`
		DropFields         []string        `json:"drop_fields,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	newSchema, err := dataproducts.ParseAttributeSchema(req.AttributeSchema)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := dataproducts.ValidateAttributeSchema(newSchema); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	oldSchema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
	oldNames := map[string]dataproducts.AttributeField{}
	for _, f := range dataproducts.UserFieldsExcludingSystem(oldSchema) {
		oldNames[strings.ToLower(f.Name)] = f
	}
	newNames := map[string]dataproducts.AttributeField{}
	for _, f := range dataproducts.UserFieldsExcludingSystem(newSchema) {
		newNames[strings.ToLower(f.Name)] = f
	}

	version := dp.Version
	isProd := dataproducts.IsProductionStatus(dp.Status)

	if isProd && dp.RecordsRelation.Valid {
		rel := relationLeaf(dp.RecordsRelation.String)
		// ADD
		for name, f := range newNames {
			if _, ok := oldNames[name]; !ok {
				if err := dataproducts.AddColumn(ctx, db.Pool, rel, name, f.Type); err != nil {
					httpx.WriteInternalError(w, "handlers/attr-schema-add", err)
					return
				}
				version = bumpSemver(version, false)
			}
		}
		// DROP
		var toDrop []string
		for name := range oldNames {
			if _, ok := newNames[name]; !ok {
				toDrop = append(toDrop, name)
			}
		}
		for _, name := range req.DropFields {
			toDrop = append(toDrop, strings.ToLower(name))
		}
		if len(toDrop) > 0 {
			if !req.ConfirmDestructive {
				httpx.WriteError(w, http.StatusBadRequest, "confirm_destructive required to drop fields")
				return
			}
			seen := map[string]struct{}{}
			for _, name := range toDrop {
				if _, ok := seen[name]; ok {
					continue
				}
				seen[name] = struct{}{}
				if _, still := newNames[name]; still {
					continue
				}
				if err := dataproducts.DropColumn(ctx, db.Pool, rel, name); err != nil {
					httpx.WriteInternalError(w, "handlers/attr-schema-drop", err)
					return
				}
				version = bumpSemver(version, true)
			}
		}
		// Forbid in-place type change
		for name, nf := range newNames {
			if of, ok := oldNames[name]; ok {
				oc, _, _ := dataproducts.NormalizeType(of.Type)
				nc, _, _ := dataproducts.NormalizeType(nf.Type)
				if oc != nc {
					httpx.WriteError(w, http.StatusConflict, "cannot change type of field "+name+" in place; add a new field and drop the old one")
					return
				}
			}
		}
	} else if isProd && len(oldNames) > 0 {
		// production without relation yet — only allow if still drafting schema before first table
	}

	raw, err := dataproducts.MarshalAttributeSchema(newSchema)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/attr-schema", err)
		return
	}
	re := pgtype.Bool{Valid: false}
	if req.RecordsEnabled != nil {
		re = pgtype.Bool{Bool: *req.RecordsEnabled, Valid: true}
	}
	up, err := q.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
		ID:              id,
		AttributeSchema: raw,
		RecordsEnabled:  re,
		Version:         pgtype.Text{String: version, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/attr-schema", err)
		return
	}
	// Production + records on, but certify never created the table (common if
	// records_enabled was flipped after certify) — create it now.
	if created, cerr := ensureRecordsRelation(ctx, q, up, newSchema); cerr != nil {
		httpx.WriteInternalError(w, "handlers/attr-schema-ddl", cerr)
		return
	} else if created {
		up, _ = q.GetDataProductByID(ctx, up.ID)
		if up.KnowledgeID.Valid {
			if _, merr := enqueueMaterializeRecords(ctx, q, up.ID, &up.KnowledgeID.UUID); merr != nil {
				log.Printf("[attr-schema] enqueue materialize dp=%s: %v", up.ID, merr)
			}
		}
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.attribute_schema.update", ResourceType: "data_product",
		ResourceID: id.String(), Summary: "updated attribute schema",
		Detail: map[string]any{"version": version},
	})
	httpx.WriteJSON(w, http.StatusOK, dataProductToMap(up))
}

// ensureRecordsRelation creates gratia_records.* + link mat:on when production
// has records_enabled but no relation yet. Returns true if a table was created.
func ensureRecordsRelation(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct, schema dataproducts.AttributeSchema) (bool, error) {
	if dp.RecordsRelation.Valid || !dp.RecordsEnabled || !dataproducts.IsProductionStatus(dp.Status) {
		return false, nil
	}
	if len(dataproducts.UserFieldsExcludingSystem(schema)) == 0 {
		return false, fmt.Errorf("attribute schema has no fields")
	}
	relName := dataproducts.SanitizeRelationName(dp.Name)
	if ok, _ := dataproducts.RelationExists(ctx, db.Pool, relName); ok {
		relName = dataproducts.SanitizeRelationName(dp.Name + "_" + dp.ID.String()[:8])
	}
	if err := dataproducts.CreateRecordsTable(ctx, db.Pool, relName, schema); err != nil {
		return false, err
	}
	fullRel := "gratia_records." + relName
	if _, err := q.UpdateDataProductRecordsRelation(ctx, db.UpdateDataProductRecordsRelationParams{
		ID:              dp.ID,
		RecordsRelation: pgtype.Text{String: fullRel, Valid: true},
		Status:          pgtype.Text{String: dp.Status, Valid: true},
	}); err != nil {
		return false, err
	}
	if dp.KnowledgeID.Valid {
		_, _ = q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
			KnowledgeID:          dp.KnowledgeID.UUID,
			DataProductID:        dp.ID,
			MaterializeOnReindex: true,
		})
	}
	return true, nil
}

func dpOwnerID(dp db.GratiaDataProduct) uuid.UUID {
	if dp.OwnerUserID.Valid {
		return dp.OwnerUserID.UUID
	}
	return uuid.Nil
}

const maxRecordBodyBytes int64 = 1 << 20 // 1 MiB

func decodeRecordJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRecordBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large (max 1 MiB)")
			return false
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}

func requireDPReadAccess(w http.ResponseWriter, r *http.Request, q *db.Queries, dp db.GratiaDataProduct) bool {
	if !auth.HasScope(r.Context(), "dp:read") {
		httpx.WriteError(w, http.StatusForbidden, "insufficient_scope: dp:read")
		return false
	}
	if !auth.IsDPAllowed(r.Context(), dp.ID) {
		httpx.WriteError(w, http.StatusForbidden, "data product not in token allowlist")
		return false
	}
	return writeIfRestricted(w, r, q, resourceacl.TypeDataProduct, dp.ID, dpOwnerID(dp))
}

func requireDPWriteAccess(w http.ResponseWriter, r *http.Request, q *db.Queries, dp db.GratiaDataProduct) bool {
	if !auth.HasScope(r.Context(), "dp:write") {
		httpx.WriteError(w, http.StatusForbidden, "insufficient_scope: dp:write")
		return false
	}
	if !auth.IsDPAllowed(r.Context(), dp.ID) {
		httpx.WriteError(w, http.StatusForbidden, "data product not in token allowlist")
		return false
	}
	if !writeIfRestricted(w, r, q, resourceacl.TypeDataProduct, dp.ID, dpOwnerID(dp)) {
		return false
	}
	hasACL, err := resourceacl.HasACL(r.Context(), q, resourceacl.TypeDataProduct, dp.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/acl", err)
		return false
	}
	if !hasACL || hasManage(r, q) {
		return true
	}
	if owner := dpOwnerID(dp); owner != uuid.Nil {
		if raw, err := auth.CurrentUserID(r.Context()); err == nil && raw == owner.String() {
			return true
		}
	}
	ok, err := resourceacl.CanWriteDataProduct(r.Context(), q, dp.ID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/acl", err)
		return false
	}
	if !ok {
		httpx.WriteError(w, http.StatusForbidden, "data product write restricted")
		return false
	}
	return true
}

func requireDPConsumptionAllowed(w http.ResponseWriter, dp db.GratiaDataProduct) bool {
	if allow, code := dataproducts.ConsumptionAllowed(dp.ValidationStatus, dp.ConsumptionPolicy); !allow {
		httpx.WriteJSON(w, http.StatusConflict, map[string]any{
			"error":             "data contract is failing and consumption_policy=refuse",
			"code":              code,
			"validation_status": dp.ValidationStatus,
			"data_product":      dp.Name,
		})
		return false
	}
	return true
}

func writeRecordWriteErr(w http.ResponseWriter, where string, err error) {
	var ve *dataproducts.ValidationError
	switch {
	case errors.Is(err, dataproducts.ErrMaskedColumnWrite):
		httpx.WriteJSON(w, http.StatusForbidden, map[string]any{
			"error": err.Error(),
			"code":  "masked_column_write_forbidden",
		})
	case errors.Is(err, dataproducts.ErrRowForbidden):
		httpx.WriteError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, dataproducts.ErrPreconditionFailed):
		httpx.WriteError(w, http.StatusPreconditionFailed, "etag mismatch (If-Match)")
	case errors.Is(err, dataproducts.ErrRecordDeleted):
		httpx.WriteError(w, http.StatusNotFound, "record not found")
	case errors.As(err, &ve):
		httpx.WriteError(w, http.StatusBadRequest, ve.Msg)
	default:
		httpx.WriteInternalError(w, where, err)
	}
}

func setRecordETag(w http.ResponseWriter, row map[string]any) {
	if etag := dataproducts.RecordETag(row); etag != "" {
		w.Header().Set("ETag", etag)
	}
}

// ListDataProductRecords GET /api/v1/data-products/{id}/records
func ListDataProductRecords(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPReadAccess(w, r, q, dp) || !requireDPProduction(w, dp) || !requireDPConsumptionAllowed(w, dp) {
		return
	}
	store, err := recordStoreForScoped(ctx, q, dp)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	qv := r.URL.Query()
	limit, _ := strconv.Atoi(qv.Get("limit"))
	offset, _ := strconv.Atoi(qv.Get("offset"))
	includeDeleted := qv.Get("include_deleted") == "true"
	includeTotal := qv.Get("include_total") == "true"
	cursor := strings.TrimSpace(qv.Get("cursor"))
	sort := strings.TrimSpace(qv.Get("sort"))
	search := strings.TrimSpace(qv.Get("search"))

	reserved := map[string]bool{
		"limit": true, "offset": true, "include_deleted": true,
		"include_total": true, "cursor": true, "sort": true, "search": true,
	}
	filters := map[string]string{}
	for k, vs := range qv {
		if reserved[k] || len(vs) == 0 {
			continue
		}
		filters[k] = vs[0]
	}
	res, err := store.ListRecordsKeyset(ctx, dataproducts.ListRecordsOpts{
		Limit:          limit,
		Offset:         offset,
		Cursor:         cursor,
		Sort:           sort,
		Filters:        filters,
		Search:         search,
		IncludeDeleted: includeDeleted,
		IncludeTotal:   includeTotal,
	})
	if err != nil {
		var ve *dataproducts.ValidationError
		if errors.Is(err, dataproducts.ErrMaskedColumnQuery) || errors.As(err, &ve) {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpx.WriteInternalError(w, "handlers/records-list", err)
		return
	}
	metrics.IncDataProductRecordsRead()
	body := map[string]any{
		"items":    res.Items,
		"count":    len(res.Items),
		"has_more": res.HasMore,
	}
	if res.NextCursor != "" {
		body["next_cursor"] = res.NextCursor
	}
	if res.Total != nil {
		body["total"] = *res.Total
	}
	httpx.WriteJSON(w, http.StatusOK, body)
}

// GetDataProductRecord GET /api/v1/data-products/{id}/records/{rid}
func GetDataProductRecord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPReadAccess(w, r, q, dp) || !requireDPProduction(w, dp) || !requireDPConsumptionAllowed(w, dp) {
		return
	}
	store, err := recordStoreForScoped(ctx, q, dp)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	row, err := store.GetRecord(ctx, chi.URLParam(r, "rid"), r.URL.Query().Get("include_deleted") == "true")
	if err == pgx.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/records-get", err)
		return
	}
	setRecordETag(w, row)
	httpx.WriteJSON(w, http.StatusOK, row)
}

// UpsertDataProductRecord POST /api/v1/data-products/{id}/records
func UpsertDataProductRecord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPWriteAccess(w, r, q, dp) {
		return
	}
	if !dataproducts.IsProductionStatus(dp.Status) {
		httpx.WriteError(w, http.StatusConflict, "data product not in production")
		return
	}
	store, err := recordStoreForScoped(ctx, q, dp)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	var req struct {
		ExternalKey string         `json:"external_key"`
		DocumentID  *uuid.UUID     `json:"document_id"`
		Values      map[string]any `json:"values"`
		Fields      map[string]any `json:"fields"` // alias
	}
	if !decodeRecordJSON(w, r, &req) {
		return
	}
	values := req.Values
	if values == nil {
		values = req.Fields
	}
	if values == nil {
		values = map[string]any{}
	}
	norm := map[string]any{}
	for k, v := range values {
		norm[strings.ToLower(k)] = v
	}
	ek := strings.TrimSpace(req.ExternalKey)
	if ek == "" {
		doc := ""
		if req.DocumentID != nil {
			doc = req.DocumentID.String()
		}
		ek = dataproducts.ExternalKeyFromValues(store.Schema, norm, doc, 0)
	}
	var uid *uuid.UUID
	if us, err := auth.CurrentUserID(ctx); err == nil {
		if u, perr := uuid.Parse(us); perr == nil {
			uid = &u
		}
	}
	row, err := store.UpsertRecordWithOpts(ctx, ek, norm, "api", req.DocumentID, uid, dataproducts.UpsertOpts{
		IfMatch:      r.Header.Get("If-Match"),
		StrictSchema: true,
	})
	if err != nil {
		writeRecordWriteErr(w, "handlers/records-upsert", err)
		return
	}
	metrics.IncDataProductRecordsWrite("api")
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.record.upsert", ResourceType: "data_product",
		ResourceID: id.String(), Summary: "upsert record",
		Detail: map[string]any{"external_key": ek},
	})
	setRecordETag(w, row)
	httpx.WriteJSON(w, http.StatusOK, row)
}

// PatchDataProductRecord PATCH /api/v1/data-products/{id}/records/{rid}
func PatchDataProductRecord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPWriteAccess(w, r, q, dp) {
		return
	}
	if !dataproducts.IsProductionStatus(dp.Status) {
		httpx.WriteError(w, http.StatusConflict, "data product not in production")
		return
	}
	store, err := recordStoreForScoped(ctx, q, dp)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	rid := chi.URLParam(r, "rid")
	existing, err := store.GetRecord(ctx, rid, false)
	if err == pgx.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/records-patch", err)
		return
	}
	var req struct {
		Values         map[string]any `json:"values"`
		ClearOverrides bool           `json:"clear_overrides"`
		ClearFields    []string       `json:"clear_override_fields"`
	}
	if !decodeRecordJSON(w, r, &req) {
		return
	}
	if req.ClearOverrides || len(req.ClearFields) > 0 {
		fields := req.ClearFields
		if req.ClearOverrides {
			fields = nil
		}
		if err := store.ClearOverrides(ctx, rid, fields); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				http.NotFound(w, r)
				return
			}
			httpx.WriteInternalError(w, "handlers/records-clear-ov", err)
			return
		}
	}
	ek, _ := existing["external_key"].(string)
	norm := map[string]any{}
	for k, v := range req.Values {
		norm[strings.ToLower(k)] = v
	}
	var uid *uuid.UUID
	if us, err := auth.CurrentUserID(ctx); err == nil {
		if u, perr := uuid.Parse(us); perr == nil {
			uid = &u
		}
	}
	row, err := store.UpsertRecordWithOpts(ctx, ek, norm, "api", nil, uid, dataproducts.UpsertOpts{
		IfMatch:      r.Header.Get("If-Match"),
		NoResurrect:  true,
		StrictSchema: true,
	})
	if err != nil {
		writeRecordWriteErr(w, "handlers/records-patch", err)
		return
	}
	metrics.IncDataProductRecordsWrite("api")
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.record.patch", ResourceType: "data_product",
		ResourceID: id.String(), Summary: "patch record",
		Detail: map[string]any{"rid": rid, "external_key": ek},
	})
	setRecordETag(w, row)
	httpx.WriteJSON(w, http.StatusOK, row)
}

// DeleteDataProductRecord DELETE /api/v1/data-products/{id}/records/{rid}
func DeleteDataProductRecord(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPWriteAccess(w, r, q, dp) {
		return
	}
	if !dataproducts.IsProductionStatus(dp.Status) {
		httpx.WriteError(w, http.StatusConflict, "data product not in production")
		return
	}
	store, err := recordStoreForScoped(ctx, q, dp)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	if err := store.SoftDelete(ctx, chi.URLParam(r, "rid")); err == pgx.ErrNoRows {
		http.NotFound(w, r)
		return
	} else if err != nil {
		httpx.WriteInternalError(w, "handlers/records-del", err)
		return
	}
	metrics.IncDataProductRecordsWrite("delete")
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.record.delete", ResourceType: "data_product",
		ResourceID: id.String(), Summary: "soft-delete record",
		Detail: map[string]any{"rid": chi.URLParam(r, "rid")},
	})
	w.WriteHeader(http.StatusNoContent)
}

// AggregateDataProductRecords POST /api/v1/data-products/{id}/aggregate
func AggregateDataProductRecords(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !requireDPReadAccess(w, r, q, dp) || !requireDPProduction(w, dp) || !requireDPConsumptionAllowed(w, dp) {
		return
	}
	store, err := recordStoreForScoped(ctx, q, dp)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	var req struct {
		Op      string            `json:"op"`
		Field   string            `json:"field"`
		GroupBy string            `json:"group_by"`
		Filters map[string]string `json:"filters"`
		Search  string            `json:"search"`
		Limit   int               `json:"limit"`
	}
	if !decodeRecordJSON(w, r, &req) {
		return
	}
	rows, err := store.AggregateRecords(ctx, req.Op, req.Field, req.GroupBy, req.Filters, req.Search, req.Limit)
	if err != nil {
		var ve *dataproducts.ValidationError
		if errors.Is(err, dataproducts.ErrMaskedColumnQuery) || errors.As(err, &ve) ||
			strings.Contains(err.Error(), "unsupported op") ||
			strings.Contains(err.Error(), "unknown ") ||
			strings.Contains(err.Error(), "requires a valid field") {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpx.WriteInternalError(w, "handlers/records-aggregate", err)
		return
	}
	metrics.IncDataProductRecordsRead()
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": rows, "count": len(rows)})
}

// UpsertKnowledgeDataProductLink PUT /api/v1/knowledge/{id}/data-products/{pid}
func UpsertKnowledgeDataProductLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	kid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge id")
		return
	}
	pid, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid product id")
		return
	}
	var req struct {
		MaterializeOnReindex bool             `json:"materialize_on_reindex"`
		ExtractConfig        *json.RawMessage `json:"extract_config,omitempty"`
		Force                bool             `json:"force,omitempty"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	var cfgBytes []byte
	var warnings []string
	if req.ExtractConfig != nil {
		dp, derr := q.GetDataProductByID(ctx, pid)
		if derr != nil {
			http.NotFound(w, r)
			return
		}
		schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
		cfg, perr := dataproducts.ParseExtractConfig(*req.ExtractConfig)
		if perr != nil {
			httpx.WriteError(w, http.StatusBadRequest, perr.Error())
			return
		}
		if verr := dataproducts.ValidateExtractConfig(cfg, schema); verr != nil {
			httpx.WriteError(w, http.StatusBadRequest, verr.Error())
			return
		}
		if existingLinks, lerr := q.ListDataProductKnowledgeLinks(ctx, pid); lerr == nil {
			for _, other := range existingLinks {
				if other.KnowledgeID == kid {
					continue
				}
				otherCfg, _ := dataproducts.ParseExtractConfig(other.ExtractConfig)
				if cfg.KeyNormalize != "" && otherCfg.KeyNormalize != "" && cfg.KeyNormalize != otherCfg.KeyNormalize && !req.Force {
					httpx.WriteError(w, http.StatusConflict, "key_normalize conflicts with another linked knowledge base; pass force=true to override")
					return
				}
				if overlaps := dataproducts.FindFieldOverlaps(cfg, otherCfg, schema.NaturalKey); len(overlaps) > 0 {
					warnings = append(warnings, "overlapping target_fields with knowledge "+other.KnowledgeID.String()+": "+strings.Join(overlaps, ", "))
				}
			}
		}
		var merr error
		cfgBytes, merr = dataproducts.MarshalExtractConfig(cfg)
		if merr != nil {
			httpx.WriteInternalError(w, "handlers/kdp-link-cfg", merr)
			return
		}
	}

	row, err := q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
		KnowledgeID:          kid,
		DataProductID:        pid,
		MaterializeOnReindex: req.MaterializeOnReindex,
		ExtractConfig:        cfgBytes,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/kdp-link", err)
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "knowledge.data_product.link", ResourceType: "knowledge",
		ResourceID: kid.String(), Summary: "linked data product",
		Detail: map[string]any{"data_product_id": pid, "materialize_on_reindex": req.MaterializeOnReindex},
	})
	resp := kdpLinkToMap(row)
	if len(warnings) > 0 {
		resp["warnings"] = warnings
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func kdpLinkToMap(row db.GratiaKnowledgeDataProduct) map[string]any {
	var cfg any = map[string]any{}
	if len(row.ExtractConfig) > 0 {
		_ = json.Unmarshal(row.ExtractConfig, &cfg)
	}
	return map[string]any{
		"knowledge_id":           row.KnowledgeID,
		"data_product_id":        row.DataProductID,
		"materialize_on_reindex": row.MaterializeOnReindex,
		"extract_config":         cfg,
		"created_at":             pgJSONTime(row.CreatedAt),
	}
}

// DeleteKnowledgeDataProductLink DELETE
func DeleteKnowledgeDataProductLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	kid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge id")
		return
	}
	pid, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid product id")
		return
	}
	if err := q.DeleteKnowledgeDataProductLink(ctx, db.DeleteKnowledgeDataProductLinkParams{
		KnowledgeID: kid, DataProductID: pid,
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/kdp-unlink", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListKnowledgeDataProductLinks GET /api/v1/knowledge/{id}/data-products
func ListKnowledgeDataProductLinks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	kid, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid knowledge id")
		return
	}
	rows, err := q.ListKnowledgeDataProductLinks(ctx, kid)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/kdp-list", err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, kdpLinkToMap(row))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ListDataProductKnowledgeLinks GET /api/v1/knowledge/catalog/products/{pid}/knowledge-links
func ListDataProductKnowledgeLinks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	pid, err := uuid.Parse(chi.URLParam(r, "pid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid product id")
		return
	}
	rows, err := q.ListDataProductKnowledgeLinks(ctx, pid)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-kdp-list", err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		m := kdpLinkToMap(row)
		if kb, kerr := q.GetKnowledgeByID(ctx, row.KnowledgeID); kerr == nil {
			m["knowledge_name"] = kb.Name
		}
		items = append(items, m)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// MaterializeDataProductNow POST /api/v1/data-products/{id}/materialize[?dry_run=true]
func MaterializeDataProductNow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		KnowledgeID *uuid.UUID `json:"knowledge_id"`
		DryRun      bool       `json:"dry_run,omitempty"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	dryRun := req.DryRun || strings.EqualFold(r.URL.Query().Get("dry_run"), "true")
	if dryRun {
		dp, derr := q.GetDataProductByID(ctx, id)
		if derr != nil {
			http.NotFound(w, r)
			return
		}
		var targets []uuid.UUID
		if req.KnowledgeID != nil {
			targets = []uuid.UUID{*req.KnowledgeID}
		} else {
			if links, lerr := q.ListDataProductKnowledgeLinks(ctx, id); lerr == nil {
				for _, l := range links {
					targets = append(targets, l.KnowledgeID)
				}
			}
			if len(targets) == 0 && dp.KnowledgeID.Valid {
				targets = []uuid.UUID{dp.KnowledgeID.UUID}
			}
		}
		if len(targets) == 0 {
			httpx.WriteError(w, http.StatusBadRequest, "knowledge_id required for dry-run")
			return
		}
		results := make([]jobs.MaterializeLinkResult, 0, len(targets))
		for _, kid := range targets {
			res, merr := jobs.MaterializeLink(ctx, q, dp, kid, true, nil)
			if merr != nil {
				httpx.WriteError(w, http.StatusBadRequest, merr.Error())
				return
			}
			results = append(results, res)
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"dry_run": true, "links": results})
		return
	}

	jobIDs, err := enqueueMaterializeRecordsAll(ctx, q, id, req.KnowledgeID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"job_id": jobIDs[0], "job_ids": jobIDs})
}

func relationLeaf(rel string) string {
	if i := strings.LastIndex(rel, "."); i >= 0 {
		return rel[i+1:]
	}
	return rel
}

func bumpSemver(v string, major bool) string {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	for len(parts) < 3 {
		parts = append(parts, "0")
	}
	maj, _ := strconv.Atoi(parts[0])
	min, _ := strconv.Atoi(parts[1])
	pat, _ := strconv.Atoi(parts[2])
	if major {
		maj++
		min, pat = 0, 0
	} else {
		min++
		pat = 0
	}
	return strconv.Itoa(maj) + "." + strconv.Itoa(min) + "." + strconv.Itoa(pat)
}
