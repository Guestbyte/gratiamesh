package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var validCustomDPKinds = map[string]bool{
	"entity": true, "event": true, "metric": true, "relationship": true,
	"rule": true, "tabular": true, "document": true,
}

// CreateDataProduct POST /api/v1/knowledge/catalog/products
// Schema-first custom DP creation in draft status; physical table is created on certify.
func CreateDataProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)

	var req struct {
		Name            string          `json:"name"`
		DisplayName     string          `json:"display_name"`
		Description     string          `json:"description"`
		Kind            string          `json:"kind"`
		OwnerFunction   string          `json:"owner_function"`
		KnowledgeID     *uuid.UUID      `json:"knowledge_id,omitempty"`
		KnowledgeIDs    []uuid.UUID     `json:"knowledge_ids,omitempty"`
		RecordsEnabled  *bool           `json:"records_enabled,omitempty"`
		AttributeSchema json.RawMessage `json:"attribute_schema,omitempty"`
		PiiHandling     string          `json:"pii_handling,omitempty"`
		QualityRules    any             `json:"quality_rules,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = name
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = "entity"
	}
	if !validCustomDPKinds[kind] {
		httpx.WriteError(w, http.StatusBadRequest, "invalid kind")
		return
	}
	recordsEnabled := kind == "entity" || kind == "event" || kind == "tabular" || kind == "document"
	if req.RecordsEnabled != nil {
		recordsEnabled = *req.RecordsEnabled
	}
	if kind == "metric" && recordsEnabled {
		httpx.WriteError(w, http.StatusBadRequest, "kind=metric must have records_enabled=false")
		return
	}

	// Deduplicate knowledge_ids (also accept singular knowledge_id).
	seenKB := map[uuid.UUID]struct{}{}
	var kbIDs []uuid.UUID
	if req.KnowledgeID != nil && *req.KnowledgeID != uuid.Nil {
		seenKB[*req.KnowledgeID] = struct{}{}
		kbIDs = append(kbIDs, *req.KnowledgeID)
	}
	for _, kid := range req.KnowledgeIDs {
		if kid == uuid.Nil {
			continue
		}
		if _, dup := seenKB[kid]; dup {
			continue
		}
		seenKB[kid] = struct{}{}
		kbIDs = append(kbIDs, kid)
	}

	var schema dataproducts.AttributeSchema
	if len(req.AttributeSchema) > 0 && strings.TrimSpace(string(req.AttributeSchema)) != "null" {
		var err error
		schema, err = dataproducts.ParseAttributeSchema(req.AttributeSchema)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := dataproducts.ValidateAttributeSchema(schema); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if len(kbIDs) > 1 && len(schema.NaturalKey) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "attribute_schema.natural_key is required when linking multiple knowledge bases")
		return
	}

	qrRaw := []byte("[]")
	if req.QualityRules != nil {
		var qerr error
		qrRaw, qerr = dataproducts.NormalizeQualityRules(req.QualityRules)
		if qerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, qerr.Error())
			return
		}
	}

	primaryKB := uuid.NullUUID{}
	if len(kbIDs) > 0 {
		primaryKB = uuid.NullUUID{UUID: kbIDs[0], Valid: true}
	}
	pii := pgtype.Text{}
	if p := strings.TrimSpace(req.PiiHandling); p != "" {
		pii = pgtype.Text{String: p, Valid: true}
	}
	desc := pgtype.Text{}
	if d := strings.TrimSpace(req.Description); d != "" {
		desc = pgtype.Text{String: d, Valid: true}
	}
	owner := pgtype.Text{}
	if o := strings.TrimSpace(req.OwnerFunction); o != "" {
		owner = pgtype.Text{String: o, Valid: true}
	}

	row, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name:          name,
		DisplayName:   displayName,
		Description:   desc,
		Version:       "1.0.0",
		Status:        "draft",
		Kind:          kind,
		OwnerFunction: owner,
		SourceType:    "knowledge",
		SourceConfig:  []byte("{}"),
		KnowledgeID:   primaryKB,
		PiiHandling:   pii,
		QualityRules:  qrRaw,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			httpx.WriteError(w, http.StatusConflict, "data product with that name and version already exists")
			return
		}
		httpx.WriteInternalError(w, "handlers/dp-create", err)
		return
	}

	schemaRaw, err := dataproducts.MarshalAttributeSchema(schema)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-create-schema", err)
		return
	}
	up, err := q.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
		ID:              row.ID,
		AttributeSchema: schemaRaw,
		RecordsEnabled:  pgtype.Bool{Bool: recordsEnabled, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/dp-create-attr", err)
		return
	}
	for _, kid := range kbIDs {
		if _, lerr := q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
			KnowledgeID:          kid,
			DataProductID:        up.ID,
			MaterializeOnReindex: false,
		}); lerr != nil {
			httpx.WriteInternalError(w, "handlers/dp-create-link", lerr)
			return
		}
	}
	audit.Record(ctx, q, audit.Event{
		Action: "data_product.create", ResourceType: "data_product",
		ResourceID: up.ID.String(), ResourceName: up.Name,
		Summary: "created custom data product",
		Detail:  map[string]any{"kind": kind, "knowledge_count": len(kbIDs), "fields": len(schema.Fields)},
	})
	httpx.WriteJSON(w, http.StatusCreated, dataProductToMap(up))
}
