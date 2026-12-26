package sqlaccess

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/dataproducts"

	"github.com/jackc/pgx/v5/pgtype"
)

// ErrDiscoverBadRequest indicates a client validation error (HTTP 400).
var ErrDiscoverBadRequest = errors.New("discover bad request")

// DiscoverSQLOptions controls Postgres schema introspection and candidate DP creation.
type DiscoverSQLOptions struct {
	Schemas      []string
	IncludeViews bool
	DryRun       bool
}

// DiscoverSQLCandidate describes one discovered table/view and its action.
type DiscoverSQLCandidate struct {
	Schema        string                         `json:"schema"`
	Relation      string                         `json:"relation"`
	Kind          string                         `json:"kind"`
	ProductKey    string                         `json:"product_key"`
	Action        string                         `json:"action"`
	DataProductID string                         `json:"data_product_id,omitempty"`
	Status        string                         `json:"status,omitempty"`
	Columns       []IntrospectedColumn `json:"columns"`
	SuggestedPII  []string                       `json:"suggested_pii,omitempty"`
	GlossaryLinks []string                       `json:"glossary_links,omitempty"`
	AddedPending  []string                       `json:"added_pending,omitempty"`
	Drift         []string                       `json:"drift,omitempty"`
}

// DiscoverSQLResult is the structured summary returned by DiscoverSQLDataProducts.
type DiscoverSQLResult struct {
	DatasourceID string                 `json:"datasource_id"`
	Schemas      []string               `json:"schemas"`
	DryRun       bool                   `json:"dry_run"`
	Created      int                    `json:"created"`
	Updated      int                    `json:"updated"`
	Skipped      int                    `json:"skipped"`
	Candidates   []DiscoverSQLCandidate `json:"candidates"`
}

// DiscoverSQLDataProducts introspects a Postgres connection and creates/updates
// candidate sql_query Data Products (idempotent, never overwrites production DPs).
func DiscoverSQLDataProducts(ctx context.Context, q *db.Queries, ds db.GratiaDatasource, opts DiscoverSQLOptions) (*DiscoverSQLResult, error) {
	if ds.Kind != "postgres" && ds.Kind != "postgresql" {
		return nil, fmt.Errorf("%w: discover-data-products is only supported for postgres connections", ErrDiscoverBadRequest)
	}
	sqlCfg := ParseSQLAccessConfig(ds.Config)
	if len(sqlCfg.AllowedSchemas) == 0 {
		return nil, fmt.Errorf("%w: connection has no sql_access.allowed_schemas configured", ErrDiscoverBadRequest)
	}
	allowedSet := map[string]bool{}
	for _, s := range sqlCfg.AllowedSchemas {
		allowedSet[s] = true
	}

	targetSchemas := opts.Schemas
	if len(targetSchemas) == 0 {
		targetSchemas = sqlCfg.AllowedSchemas
	} else {
		var clean []string
		for _, s := range targetSchemas {
			ns := strings.ToLower(strings.TrimSpace(s))
			if ns == "" {
				continue
			}
			if datasources.IsForbiddenSystemSchema(ns) || !allowedSet[ns] {
				return nil, fmt.Errorf("%w: schema %q is not in connection sql_access.allowed_schemas", ErrDiscoverBadRequest, ns)
			}
			clean = append(clean, ns)
		}
		targetSchemas = clean
	}
	if len(targetSchemas) == 0 {
		return nil, fmt.Errorf("%w: at least one allowed schema is required", ErrDiscoverBadRequest)
	}

	fullCfg, err := datasources.OpenStoredConfigRef(ctx, ds.Config, ds.ConfigSecretEnc, ds.VaultSecretID)
	if err != nil {
		return nil, fmt.Errorf("%w: cannot open datasource credentials", ErrDiscoverBadRequest)
	}
	limits := EffectiveLimits(sqlCfg, AgentSQLOverride{}, 0)
	pool, err := DefaultPoolManager.GetOrCreate(ctx, ds.ID, fullCfg, limits)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to datasource: %w", err)
	}

	DefaultSchemaCache.Invalidate(ds.ID)
	introspected, err := IntrospectPostgres(ctx, pool, targetSchemas, opts.IncludeViews)
	if err != nil {
		return nil, fmt.Errorf("schema introspection failed: %w", err)
	}
	DefaultSchemaCache.Set(ds.ID, targetSchemas, opts.IncludeViews, introspected)

	glossaryByName := map[string]string{}
	if gTerms, gerr := q.ListGlossaryFiltered(ctx, db.ListGlossaryFilteredParams{}); gerr == nil {
		for _, g := range gTerms {
			t := strings.TrimSpace(g.Term)
			if t == "" {
				continue
			}
			glossaryByName[strings.ToLower(t)] = t
			glossaryByName[strings.ReplaceAll(strings.ToLower(t), " ", "_")] = t
		}
	}

	existingByKey := map[string]db.GratiaDataProduct{}
	if dps, derr := q.ListDataProductsFiltered(ctx, db.ListDataProductsFilteredParams{}); derr == nil {
		for _, dp := range dps {
			if dp.ProductKey.Valid && dp.ProductKey.String != "" {
				existingByKey[dp.ProductKey.String] = dp
			}
		}
	}

	candidates := make([]DiscoverSQLCandidate, 0, len(introspected.Relations))
	createdCount, updatedCount, skippedCount := 0, 0, 0

	for _, rel := range introspected.Relations {
		pkey := dataproducts.SQLProductKey(ds.ID, rel.Schema, rel.Name)
		specs := make([]dataproducts.SQLColumnSpec, len(rel.Columns))
		var suggestedPII []string
		for i, c := range rel.Columns {
			specs[i] = dataproducts.SQLColumnSpec{
				Name:          c.Name,
				DataType:      c.DataType,
				Nullable:      c.Nullable,
				PrimaryKey:    c.PrimaryKey,
				Comment:       c.Comment,
				ForeignKeyRef: c.ForeignKeyRef,
				SuggestedPII:  c.SuggestedPII,
			}
			if c.SuggestedPII != "" {
				suggestedPII = append(suggestedPII, c.Name+":"+c.SuggestedPII)
			}
		}
		builtSchema := dataproducts.BuildSQLAttributeSchema(specs, glossaryByName)
		var gLinks []string
		for _, f := range builtSchema.Fields {
			if f.GlossaryTerm != "" {
				gLinks = append(gLinks, f.Name+"->"+f.GlossaryTerm)
			}
		}

		cand := DiscoverSQLCandidate{
			Schema:        rel.Schema,
			Relation:      rel.Name,
			Kind:          rel.Kind,
			ProductKey:    pkey,
			Columns:       rel.Columns,
			SuggestedPII:  suggestedPII,
			GlossaryLinks: gLinks,
		}

		if existing, found := existingByKey[pkey]; found {
			cand.DataProductID = existing.ID.String()
			cand.Status = existing.Status
			if existing.Status == "rejected" {
				cand.Action = "skipped_rejected"
				skippedCount++
				candidates = append(candidates, cand)
				continue
			}
			curSchema, _ := dataproducts.ParseAttributeSchema(existing.AttributeSchema)
			curPending := dataproducts.ParsePendingFields(existing.PendingFields)
			nextPending, added, drift := dataproducts.MergeSQLSchemaDiff(curSchema, curPending, specs)
			cand.AddedPending = added
			cand.Drift = drift
			if len(added) > 0 {
				cand.Action = "updated_pending"
				if !opts.DryRun {
					if rawP, merr := json.Marshal(nextPending); merr == nil {
						_, _ = q.UpdateDataProductPendingFields(ctx, db.UpdateDataProductPendingFieldsParams{
							ID:            existing.ID,
							PendingFields: rawP,
						})
					}
				}
				updatedCount++
			} else {
				cand.Action = "exists"
				skippedCount++
			}
			candidates = append(candidates, cand)
			continue
		}

		cand.Action = "create"
		cand.Status = "in_review"
		if !opts.DryRun {
			srcCfgBytes, _ := json.Marshal(dataproducts.SQLSourceConfig{
				DatasourceID: ds.ID.String(),
				Schema:       rel.Schema,
				Relation:     rel.Name,
				RelationKind: rel.Kind,
				DependsOn:    rel.DependsOn,
			})
			schemaBytes, _ := json.Marshal(builtSchema)
			dpName := fmt.Sprintf("%s_%s_%s", ds.Slug, rel.Schema, rel.Name)
			displayName := fmt.Sprintf("%s.%s", rel.Schema, rel.Name)
			desc := rel.Comment
			if desc == "" {
				desc = fmt.Sprintf("SQL %s %s.%s from connection %s", rel.Kind, rel.Schema, rel.Name, ds.Name)
			}
			created, cerr := q.InsertDataProduct(ctx, db.InsertDataProductParams{
				Name:         dpName,
				DisplayName:  displayName,
				Description:  pgtype.Text{String: desc, Valid: true},
				Version:      "1.0.0",
				Status:       "in_review",
				Kind:         "tabular",
				SourceType:   "sql_query",
				SourceConfig: srcCfgBytes,
				QualityRules: []byte("[]"),
			})
			if cerr != nil {
				return nil, fmt.Errorf("insert data product %s: %w", dpName, cerr)
			}
			_, _ = q.UpdateDataProductProductKey(ctx, db.UpdateDataProductProductKeyParams{
				ID:         created.ID,
				ProductKey: pgtype.Text{String: pkey, Valid: true},
			})
			_, _ = q.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
				ID:              created.ID,
				AttributeSchema: schemaBytes,
				RecordsEnabled:  pgtype.Bool{Bool: false, Valid: true},
			})
			cand.DataProductID = created.ID.String()
			createdCount++
		}
		candidates = append(candidates, cand)
	}

	if !opts.DryRun {
		audit.Record(ctx, q, audit.Event{
			Action:       "datasource.discover_data_products",
			ResourceType: "datasource",
			ResourceID:   ds.ID.String(),
			ResourceName: ds.Name,
			Summary:      fmt.Sprintf("Discovered SQL data products (%d created, %d updated)", createdCount, updatedCount),
			Detail: map[string]interface{}{
				"schemas":       targetSchemas,
				"include_views": opts.IncludeViews,
				"created":       createdCount,
				"updated":       updatedCount,
				"skipped":       skippedCount,
			},
		})
	}

	return &DiscoverSQLResult{
		DatasourceID: ds.ID.String(),
		Schemas:      targetSchemas,
		DryRun:       opts.DryRun,
		Created:      createdCount,
		Updated:      updatedCount,
		Skipped:      skippedCount,
		Candidates:   candidates,
	}, nil
}
