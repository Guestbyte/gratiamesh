package configbundle

import (
	"context"
	"encoding/json"
	"fmt"
	"gratia/internal/db"
	gratiamiddleware "gratia/internal/middleware"

	"github.com/google/uuid"
)

func applyDataProducts(ctx context.Context, q *db.Queries, defs []DataProductDef) error {
	if len(defs) == 0 {
		return nil
	}
	dsByName := map[string]uuid.UUID{}
	if dss, err := q.ListDatasources(ctx); err == nil {
		for _, d := range dss {
			dsByName[d.Name] = d.ID
		}
	}
	existingByName := map[string]db.GratiaDataProduct{}
	if rows, err := q.ListAllDataProducts(ctx); err == nil {
		for _, r := range rows {
			existingByName[r.Name] = r
		}
	}
	for _, d := range defs {
		sc := map[string]interface{}{}
		for k, v := range d.SourceConfig {
			sc[k] = v
		}
		if d.Datasource != "" {
			if dsID, ok := dsByName[d.Datasource]; ok {
				sc["datasource_id"] = dsID.String()
			}
		}
		scBytes := mapJSON(sc)
		var knowID uuid.NullUUID
		if d.Knowledge != "" {
			if k, n, err := firstKnowledgeByName(ctx, q, d.Knowledge); err == nil && n > 0 {
				knowID = uuid.NullUUID{UUID: k.ID, Valid: true}
			}
		}
		displayName := d.DisplayName
		if displayName == "" {
			displayName = d.Name
		}
		version := d.Version
		if version == "" {
			version = "1.0.0"
		}
		kind := d.Kind
		if kind == "" {
			kind = "entity"
		}
		sourceType := d.SourceType
		if sourceType == "" {
			sourceType = "knowledge"
		}
		status := d.Status
		if status == "" {
			status = "draft"
		}
		anchorsBytes := anyJSON(d.Anchors, "[]")
		qualityBytes := anyJSON(d.QualityRules, "[]")
		schemaBytes := anyJSON(d.AttributeSchema, "[]")
		cpol := d.ConsumptionPolicy
		if cpol == "" {
			cpol = "governed_and_raw"
		}

		var dpID uuid.UUID
		if ex, ok := existingByName[d.Name]; ok {
			dpID = ex.ID
			if db.Pool != nil {
				_, err := db.Pool.Exec(ctx, `
					UPDATE gratia.data_products
					SET display_name = $2, description = $3, version = $4, status = $5, kind = $6,
					    owner_function = $7, formula = $8, grain = $9, anchors = $10::jsonb,
					    source_type = $11, source_config = $12::jsonb, knowledge_id = $13,
					    pii_handling = $14, quality_rules = $15::jsonb, attribute_schema = $16::jsonb,
					    records_enabled = $17, product_key = $18, consumption_policy = $19,
					    fail_closed = $20, updated_at = now()
					WHERE id = $1`,
					dpID, displayName, textOrNull(d.Description), version, status, kind,
					textOrNull(d.OwnerFunction), textOrNull(d.Formula), textOrNull(d.Grain), anchorsBytes,
					sourceType, scBytes, knowID,
					textOrNull(d.PiiHandling), qualityBytes, schemaBytes,
					d.RecordsEnabled, textOrNull(d.ProductKey), cpol, d.FailClosed,
				)
				if err != nil {
					return fmt.Errorf("update data_product %s: %w", d.Name, err)
				}
			}
		} else {
			dp, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
				Name:          d.Name,
				DisplayName:   displayName,
				Description:   textOrNull(d.Description),
				Version:       version,
				Status:        status,
				Kind:          kind,
				OwnerFunction: textOrNull(d.OwnerFunction),
				SourceType:    sourceType,
				SourceConfig:  scBytes,
				KnowledgeID:   knowID,
				PiiHandling:   textOrNull(d.PiiHandling),
			})
			if err != nil {
				return fmt.Errorf("create data_product %s: %w", d.Name, err)
			}
			dpID = dp.ID
			if db.Pool != nil {
				_, err = db.Pool.Exec(ctx, `
					UPDATE gratia.data_products
					SET formula = $2, grain = $3, anchors = $4::jsonb,
					    quality_rules = $5::jsonb, attribute_schema = $6::jsonb,
					    records_enabled = $7, product_key = $8, consumption_policy = $9,
					    fail_closed = $10, updated_at = now()
					WHERE id = $1`,
					dpID, textOrNull(d.Formula), textOrNull(d.Grain), anchorsBytes, qualityBytes, schemaBytes, d.RecordsEnabled, textOrNull(d.ProductKey), cpol, d.FailClosed,
				)
				if err != nil {
					return fmt.Errorf("update data_product contract %s: %w", d.Name, err)
				}
			}
		}

		for _, link := range d.KnowledgeSources {
			k, n, err := firstKnowledgeByName(ctx, q, link.Knowledge)
			if err != nil || n == 0 {
				continue
			}
			if _, err := q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
				KnowledgeID:          k.ID,
				DataProductID:        dpID,
				MaterializeOnReindex: link.MaterializeOnReindex,
				ExtractConfig:        mapJSON(link.ExtractConfig),
			}); err != nil {
				return fmt.Errorf("link data_product %s -> knowledge %s: %w", d.Name, link.Knowledge, err)
			}
		}
	}
	return nil
}

func applyGlossary(ctx context.Context, q *db.Queries, defs []GlossaryDef) error {
	if len(defs) == 0 {
		return nil
	}
	dpByName := map[string]uuid.UUID{}
	if dps, err := q.ListAllDataProducts(ctx); err == nil {
		for _, dp := range dps {
			dpByName[dp.Name] = dp.ID
		}
	}
	existingByTerm := map[string]db.GratiaGlossary{}
	if rows, err := q.ListGlossaryFiltered(ctx, db.ListGlossaryFilteredParams{}); err == nil {
		for _, r := range rows {
			existingByTerm[r.Term] = r
		}
	}
	for _, g := range defs {
		var knowID, dpID uuid.NullUUID
		if g.Knowledge != "" {
			if k, n, err := firstKnowledgeByName(ctx, q, g.Knowledge); err == nil && n > 0 {
				knowID = uuid.NullUUID{UUID: k.ID, Valid: true}
			}
		}
		if g.DataProduct != "" {
			if id, ok := dpByName[g.DataProduct]; ok {
				dpID = uuid.NullUUID{UUID: id, Valid: true}
			}
		}
		syns := g.Synonyms
		if syns == nil {
			syns = []string{}
		}
		status := g.Status
		if status == "" {
			status = "draft"
		}
		if ex, ok := existingByTerm[g.Term]; ok {
			if _, err := q.UpdateGlossaryTerm(ctx, db.UpdateGlossaryTermParams{
				ID:            ex.ID,
				Term:          textOrNull(g.Term),
				Definition:    textOrNull(g.Definition),
				Synonyms:      syns,
				Context:       textOrNull(g.Context),
				KnowledgeID:   knowID,
				DataProductID: dpID,
				OwnerFunction: textOrNull(g.OwnerFunction),
				Status:        textOrNull(status),
			}); err != nil {
				return fmt.Errorf("update glossary %s: %w", g.Term, err)
			}
		} else {
			if _, err := q.InsertGlossaryTerm(ctx, db.InsertGlossaryTermParams{
				Term:          g.Term,
				Definition:    g.Definition,
				Synonyms:      syns,
				Context:       textOrNull(g.Context),
				KnowledgeID:   knowID,
				DataProductID: dpID,
				OwnerFunction: textOrNull(g.OwnerFunction),
				Status:        status,
			}); err != nil {
				return fmt.Errorf("create glossary %s: %w", g.Term, err)
			}
		}
	}
	return nil
}

func applyOAuthClients(ctx context.Context, defs []OAuthClientDef) error {
	if len(defs) == 0 || db.Pool == nil {
		return nil
	}
	for _, c := range defs {
		redirects := c.RedirectURIs
		if redirects == nil {
			redirects = []string{}
		}
		origins := c.AllowedOrigins
		if origins == nil {
			origins = []string{}
		}
		scopes := c.AllowedScopes
		if scopes == nil {
			scopes = []string{}
		}
		_, err := db.Pool.Exec(ctx, `
			INSERT INTO gratia.oauth_clients (client_id, name, redirect_uris, allowed_origins, allowed_scopes, is_public, enabled)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (client_id) DO UPDATE
			SET name = EXCLUDED.name,
			    redirect_uris = EXCLUDED.redirect_uris,
			    allowed_origins = EXCLUDED.allowed_origins,
			    allowed_scopes = EXCLUDED.allowed_scopes,
			    is_public = EXCLUDED.is_public,
			    enabled = EXCLUDED.enabled,
			    updated_at = now()`,
			c.ClientID, c.Name, redirects, origins, scopes, c.IsPublic, c.Enabled,
		)
		if err != nil {
			return fmt.Errorf("upsert oauth_client %s: %w", c.ClientID, err)
		}
	}
	gratiamiddleware.InvalidateCORSOriginsCache()
	return nil
}

func anyJSON(v interface{}, fallback string) []byte {
	if v == nil {
		return []byte(fallback)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(fallback)
	}
	return b
}
