package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// MaterializeLinkPreview is wired by internal/jobs init() to avoid an import cycle.
var MaterializeLinkPreview func(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct, kid uuid.UUID) (any, error)

func init() {
	register("data_products.create", actionCreateDataProduct)
	register("data_products.link", actionLinkKnowledgeDataProduct)
	register("data_products.materialize", actionMaterializeDataProduct)
}

func actionCreateDataProduct(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var p struct {
		Name            string          `json:"name"`
		DisplayName     string          `json:"display_name"`
		Description     string          `json:"description"`
		Kind            string          `json:"kind"`
		OwnerFunction   string          `json:"owner_function"`
		KnowledgeIDs    []string        `json:"knowledge_ids"`
		RecordsEnabled  *bool           `json:"records_enabled"`
		AttributeSchema json.RawMessage `json:"attribute_schema"`
		Confirm         bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &p); err != nil {
		return "", err
	}
	if err := requireConfirm(p.Confirm, "data_products.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	displayName := strings.TrimSpace(p.DisplayName)
	if displayName == "" {
		displayName = name
	}
	kind := strings.ToLower(strings.TrimSpace(p.Kind))
	if kind == "" {
		kind = "entity"
	}
	recordsEnabled := kind == "entity" || kind == "event" || kind == "tabular" || kind == "document"
	if p.RecordsEnabled != nil {
		recordsEnabled = *p.RecordsEnabled
	}
	if kind == "metric" && recordsEnabled {
		return "", fmt.Errorf("kind=metric must have records_enabled=false")
	}
	var kbIDs []uuid.UUID
	for _, s := range p.KnowledgeIDs {
		id, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil {
			return "", fmt.Errorf("invalid knowledge_id %q", s)
		}
		kbIDs = append(kbIDs, id)
	}
	var schema dataproducts.AttributeSchema
	if len(p.AttributeSchema) > 0 && strings.TrimSpace(string(p.AttributeSchema)) != "null" {
		var err error
		schema, err = dataproducts.ParseAttributeSchema(p.AttributeSchema)
		if err != nil {
			return "", err
		}
		if err := dataproducts.ValidateAttributeSchema(schema); err != nil {
			return "", err
		}
	}
	if len(kbIDs) > 1 && len(schema.NaturalKey) == 0 {
		return "", fmt.Errorf("attribute_schema.natural_key is required when linking multiple knowledge bases")
	}
	primaryKB := uuid.NullUUID{}
	if len(kbIDs) > 0 {
		primaryKB = uuid.NullUUID{UUID: kbIDs[0], Valid: true}
	}
	row, err := queries.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name:          name,
		DisplayName:   displayName,
		Description:   pgtype.Text{String: strings.TrimSpace(p.Description), Valid: strings.TrimSpace(p.Description) != ""},
		Version:       "1.0.0",
		Status:        "draft",
		Kind:          kind,
		OwnerFunction: pgtype.Text{String: strings.TrimSpace(p.OwnerFunction), Valid: strings.TrimSpace(p.OwnerFunction) != ""},
		SourceType:    "knowledge",
		SourceConfig:  []byte("{}"),
		KnowledgeID:   primaryKB,
		QualityRules:  []byte("[]"),
	})
	if err != nil {
		return "", err
	}
	schemaRaw, err := dataproducts.MarshalAttributeSchema(schema)
	if err != nil {
		return "", err
	}
	up, err := queries.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
		ID:              row.ID,
		AttributeSchema: schemaRaw,
		RecordsEnabled:  pgtype.Bool{Bool: recordsEnabled, Valid: true},
	})
	if err != nil {
		return "", err
	}
	for _, kid := range kbIDs {
		if _, err := queries.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
			KnowledgeID:          kid,
			DataProductID:        up.ID,
			MaterializeOnReindex: false,
		}); err != nil {
			return "", err
		}
	}
	out, _ := json.Marshal(map[string]any{
		"id":              up.ID,
		"name":            up.Name,
		"display_name":    up.DisplayName,
		"status":          up.Status,
		"kind":            up.Kind,
		"records_enabled": up.RecordsEnabled,
		"knowledge_count": len(kbIDs),
	})
	return string(out), nil
}

func actionLinkKnowledgeDataProduct(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var p struct {
		KnowledgeID          string           `json:"knowledge_id"`
		DataProductID        string           `json:"data_product_id"`
		MaterializeOnReindex bool             `json:"materialize_on_reindex"`
		ExtractConfig        *json.RawMessage `json:"extract_config"`
		Confirm              bool             `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &p); err != nil {
		return "", err
	}
	if err := requireConfirm(p.Confirm, "data_products.link"); err != nil {
		return "", err
	}
	kid, err := uuid.Parse(strings.TrimSpace(p.KnowledgeID))
	if err != nil {
		return "", fmt.Errorf("knowledge_id required")
	}
	pid, err := uuid.Parse(strings.TrimSpace(p.DataProductID))
	if err != nil {
		return "", fmt.Errorf("data_product_id required")
	}
	var cfgBytes []byte
	if p.ExtractConfig != nil {
		dp, err := queries.GetDataProductByID(ctx, pid)
		if err != nil {
			return "", fmt.Errorf("data product not found")
		}
		schema, _ := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
		cfg, err := dataproducts.ParseExtractConfig(*p.ExtractConfig)
		if err != nil {
			return "", err
		}
		if err := dataproducts.ValidateExtractConfig(cfg, schema); err != nil {
			return "", err
		}
		cfgBytes, err = dataproducts.MarshalExtractConfig(cfg)
		if err != nil {
			return "", err
		}
	}
	row, err := queries.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
		KnowledgeID:          kid,
		DataProductID:        pid,
		MaterializeOnReindex: p.MaterializeOnReindex,
		ExtractConfig:        cfgBytes,
	})
	if err != nil {
		return "", err
	}
	var cfg any = map[string]any{}
	if len(row.ExtractConfig) > 0 {
		_ = json.Unmarshal(row.ExtractConfig, &cfg)
	}
	out, _ := json.Marshal(map[string]any{
		"knowledge_id":           row.KnowledgeID,
		"data_product_id":        row.DataProductID,
		"materialize_on_reindex": row.MaterializeOnReindex,
		"extract_config":         cfg,
	})
	return string(out), nil
}

func actionMaterializeDataProduct(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var p struct {
		DataProductID string `json:"data_product_id"`
		KnowledgeID   string `json:"knowledge_id"`
		DryRun        *bool  `json:"dry_run"`
		Confirm       bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &p); err != nil {
		return "", err
	}
	pid, err := uuid.Parse(strings.TrimSpace(p.DataProductID))
	if err != nil {
		return "", fmt.Errorf("data_product_id required")
	}
	dryRun := true
	if p.DryRun != nil {
		dryRun = *p.DryRun
	}
	if !dryRun {
		if err := requireConfirm(p.Confirm, "data_products.materialize"); err != nil {
			return "", err
		}
	}
	dp, err := queries.GetDataProductByID(ctx, pid)
	if err != nil {
		return "", fmt.Errorf("data product not found")
	}
	var targets []uuid.UUID
	if strings.TrimSpace(p.KnowledgeID) != "" {
		kid, err := uuid.Parse(strings.TrimSpace(p.KnowledgeID))
		if err != nil {
			return "", fmt.Errorf("invalid knowledge_id")
		}
		targets = []uuid.UUID{kid}
	} else {
		if links, lerr := queries.ListDataProductKnowledgeLinks(ctx, pid); lerr == nil {
			for _, l := range links {
				targets = append(targets, l.KnowledgeID)
			}
		}
		if len(targets) == 0 && dp.KnowledgeID.Valid {
			targets = []uuid.UUID{dp.KnowledgeID.UUID}
		}
	}
	if len(targets) == 0 {
		return "", fmt.Errorf("no knowledge bases linked to data product")
	}
	if dryRun {
		if MaterializeLinkPreview == nil {
			return "", fmt.Errorf("materialize preview not initialized")
		}
		results := make([]any, 0, len(targets))
		for _, kid := range targets {
			res, err := MaterializeLinkPreview(ctx, queries, dp, kid)
			if err != nil {
				return "", err
			}
			results = append(results, res)
		}
		out, _ := json.Marshal(map[string]any{"dry_run": true, "links": results})
		return string(out), nil
	}
	if !dp.RecordsEnabled || !dp.RecordsRelation.Valid {
		return "", fmt.Errorf("data product must be certified with records_enabled and a physical table")
	}
	jobIDs := make([]int64, 0, len(targets))
	for _, kid := range targets {
		job, err := jobqueue.EnqueueReturning(ctx, queries, "MaterializeRecordsJob", map[string]any{
			"data_product_id": pid.String(),
			"knowledge_id":    kid.String(),
		}, 3)
		if err != nil {
			return "", err
		}
		jobIDs = append(jobIDs, job.ID)
	}
	out, _ := json.Marshal(map[string]any{"dry_run": false, "job_ids": jobIDs})
	return string(out), nil
}
