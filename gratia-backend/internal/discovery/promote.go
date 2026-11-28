package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// PromoteFinding materializes a validated finding into the Gold catalog and
// returns the target row id for discovery_findings.promoted_to.
// Relationship findings materialize a named graph edge when knowledge is
// source_type=graph; otherwise they are a no-op (uuid.Nil).
func PromoteFinding(ctx context.Context, q *db.Queries, finding db.GratiaDiscoveryFinding, approvedBy uuid.NullUUID) (uuid.UUID, error) {
	if finding.PromotedTo.Valid {
		return finding.PromotedTo.UUID, nil
	}
	var payload map[string]any
	if len(finding.Payload) > 0 {
		_ = json.Unmarshal(finding.Payload, &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}

	switch finding.FindingType {
	case FindingPII:
		return promotePII(ctx, q, finding, payload)
	case FindingGlossaryTerm:
		return promoteGlossary(ctx, q, finding, payload, approvedBy)
	case FindingDataProductCandidate:
		return promoteDataProduct(ctx, q, finding, payload)
	case FindingRelationship:
		return promoteRelationship(ctx, q, finding, payload)
	default:
		return uuid.Nil, fmt.Errorf("unsupported finding_type %q for promote", finding.FindingType)
	}
}

func promotePII(ctx context.Context, q *db.Queries, finding db.GratiaDiscoveryFinding, payload map[string]any) (uuid.UUID, error) {
	piiType := stringField(payload, "pii_type")
	if piiType == "" {
		piiType = "unknown"
	}
	col := stringField(payload, "column_name")
	if col == "" {
		col = stringField(payload, "field")
	}
	if col == "" {
		col = stringField(payload, "sample")
	}
	if col == "" {
		col = piiType
	}
	handling := "mask"
	if finding.PiiHandling.Valid && finding.PiiHandling.String != "" {
		handling = finding.PiiHandling.String
	}
	detected := finding.DetectedBy
	if detected == "" {
		detected = DetectedHeuristic
	}
	row, err := q.InsertPiiRegistry(ctx, db.InsertPiiRegistryParams{
		KnowledgeID:   uuid.NullUUID{UUID: finding.KnowledgeID, Valid: true},
		DataProductID: uuid.NullUUID{},
		ColumnName:    col,
		PiiType:       piiType,
		DetectedBy:    detected,
		Confidence:    finding.Confidence,
		Handling:      handling,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert pii_registry: %w", err)
	}
	return row.ID, nil
}

func promoteGlossary(ctx context.Context, q *db.Queries, finding db.GratiaDiscoveryFinding, payload map[string]any, approvedBy uuid.NullUUID) (uuid.UUID, error) {
	term := stringField(payload, "term")
	if term == "" {
		term = stringField(payload, "name")
	}
	if term == "" {
		return uuid.Nil, fmt.Errorf("glossary finding missing term")
	}
	def := stringField(payload, "definition")
	if def == "" {
		label := stringField(payload, "label")
		name := stringField(payload, "name")
		switch {
		case label != "" && name != "":
			def = fmt.Sprintf("%s entity from knowledge discovery: %s", label, name)
		case name != "":
			def = fmt.Sprintf("Term discovered from knowledge: %s", name)
		default:
			def = fmt.Sprintf("Term discovered from knowledge: %s", term)
		}
	}
	owner := pgtype.Text{Valid: false}
	if finding.OwnerFunction.Valid {
		owner = finding.OwnerFunction
	}
	context := pgtype.Text{Valid: false}
	if label := stringField(payload, "label"); label != "" {
		context = pgtype.Text{String: label, Valid: true}
	}
	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	row, err := q.UpsertGlossaryTerm(ctx, db.UpsertGlossaryTermParams{
		Term:          term,
		Definition:    def,
		Synonyms:      []string{},
		Context:       context,
		KnowledgeID:   uuid.NullUUID{UUID: finding.KnowledgeID, Valid: true},
		DataProductID: uuid.NullUUID{},
		OwnerFunction: owner,
		Status:        "in_review",
		ApprovedBy:    uuid.NullUUID{},
		ApprovedAt:    pgtype.Timestamptz{},
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("upsert glossary: %w", err)
	}
	_ = approvedBy
	_ = now
	return row.ID, nil
}

func promoteDataProduct(ctx context.Context, q *db.Queries, finding db.GratiaDiscoveryFinding, payload map[string]any) (uuid.UUID, error) {
	name := stringField(payload, "name")
	if name == "" {
		name = stringField(payload, "term")
	}
	if name == "" {
		return uuid.Nil, fmt.Errorf("data product candidate missing name")
	}
	kind := stringField(payload, "kind")
	if kind == "" {
		kind = "entity"
	}
	switch kind {
	case "entity", "event", "metric", "relationship", "rule", "tabular", "document":
	default:
		kind = "entity"
	}
	display := stringField(payload, "entity")
	if display == "" {
		display = name
	}
	owner := pgtype.Text{Valid: false}
	if finding.OwnerFunction.Valid {
		owner = finding.OwnerFunction
	}
	srcCfg, _ := json.Marshal(map[string]any{
		"knowledge_id": finding.KnowledgeID.String(),
		"finding_id":   finding.ID.String(),
		"fingerprint":  finding.Fingerprint,
	})
	// Default quality rules when the payload does not declare any: a
	// freshness rule bounded by the knowledge sync cadence (24h) keeps the
	// contract gateable out of the box (PLAN_DATA_CONTRACTS.md §3.1).
	qrules, hasQRules := payload["quality_rules"]
	if !hasQRules || qrules == nil {
		qr := make([]any, 0, 1)
		qr = append(qr, map[string]any{
			"id":           "freshness_knowledge_24h",
			"type":         "freshness",
			"enabled":      true,
			"config":       map[string]any{"max_age_hours": 24},
			"on_violation": "warn",
		})
		qrules = qr
	}
	qrRaw, qrErr := dataproducts.NormalizeQualityRules(qrules)
	if qrErr != nil {
		return uuid.Nil, fmt.Errorf("data product quality_rules: %w", qrErr)
	}

	// Insert as in_review (not a blind production claim). The CertifyGate
	// below decides whether this row may be promoted in the same call.
	var evidence map[string]any
	if len(finding.Evidence) > 0 {
		_ = json.Unmarshal(finding.Evidence, &evidence)
	}
	draft := dataproducts.SuggestedSchemaFromEvidence(evidence, payload)
	schemaRaw, _ := dataproducts.MarshalAttributeSchema(draft)
	recordsEnabled := kind == "entity" || kind == "event" || kind == "tabular" || kind == "document"

	productKey := pgtype.Text{}
	if pk := stringField(payload, "product_key"); pk != "" {
		productKey = pgtype.Text{String: pk, Valid: true}
		if existing, gerr := q.GetDataProductByKnowledgeProductKey(ctx, db.GetDataProductByKnowledgeProductKeyParams{
			KnowledgeID: uuid.NullUUID{UUID: finding.KnowledgeID, Valid: true},
			ProductKey:  productKey,
		}); gerr == nil {
			return existing.ID, nil
		}
	}

	row, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name:          uniqueDPName(name, finding.ID),
		DisplayName:   display,
		Description:   pgtype.Text{String: fmt.Sprintf("Certified from discovery finding %s", finding.ID), Valid: true},
		Version:       "1.0.0",
		Status:        "in_review",
		Kind:          kind,
		OwnerFunction: owner,
		SourceType:    "knowledge",
		SourceConfig:  srcCfg,
		KnowledgeID:   uuid.NullUUID{UUID: finding.KnowledgeID, Valid: true},
		PiiHandling:   finding.PiiHandling,
		QualityRules:  qrRaw,
		ProductKey:    productKey,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert data_product: %w", err)
	}
	if len(draft.Fields) > 0 || recordsEnabled {
		_, _ = q.UpdateDataProductAttributeSchema(ctx, db.UpdateDataProductAttributeSchemaParams{
			ID:              row.ID,
			AttributeSchema: schemaRaw,
			RecordsEnabled:  pgtype.Bool{Bool: recordsEnabled, Valid: true},
		})
		row, _ = q.GetDataProductByID(ctx, row.ID)
	}
	_, _ = q.UpsertKnowledgeDataProductLink(ctx, db.UpsertKnowledgeDataProductLinkParams{
		KnowledgeID:          finding.KnowledgeID,
		DataProductID:        row.ID,
		MaterializeOnReindex: false,
	})

	// Record lineage: the DP is derived from this discovery finding.
	_, lerr := q.InsertDataLineage(ctx, db.InsertDataLineageParams{
		DataProductID: row.ID,
		SourceType:    "discovery_finding",
		SourceID:      uuid.NullUUID{UUID: finding.ID, Valid: true},
		SourceName:    pgtype.Text{String: finding.FindingType, Valid: true},
		Transform:     pgtype.Text{String: "discovery promote", Valid: true},
	})
	if lerr != nil {
		return uuid.Nil, fmt.Errorf("insert data_lineage: %w", lerr)
	}

	// Persist metric contract fields from the finding so later CertifyGate
	// (admin UI) sees formula/grain/anchors on the row, not only in payload.
	if kind == "metric" {
		mc := db.UpdateDataProductMetricContractParams{ID: row.ID}
		if f := stringField(payload, "formula"); f != "" {
			mc.Formula = pgtype.Text{String: f, Valid: true}
		}
		if g := stringField(payload, "grain"); g != "" {
			mc.Grain = pgtype.Text{String: g, Valid: true}
		}
		if owner.Valid {
			mc.OwnerFunction = owner
		}
		if payload["anchors"] != nil {
			if raw, merr := json.Marshal(payload["anchors"]); merr == nil {
				mc.Anchors = raw
			}
		}
		if updated, uerr := q.UpdateDataProductMetricContract(ctx, mc); uerr == nil {
			row = updated
		}
	}

	// Run the CertifyGate. For metric candidates with missing formula/grain
	// / anchors / glossary link, the row stays in_review so the admin can
	// complete the contract and re-certify.
	attrForGate, _ := dataproducts.ParseAttributeSchema(row.AttributeSchema)
	var anchors any
	if len(row.Anchors) > 0 {
		_ = json.Unmarshal(row.Anchors, &anchors)
	} else {
		anchors = payload["anchors"]
	}
	glossCount, _ := q.CountProductionGlossaryByDataProduct(ctx, uuid.NullUUID{UUID: row.ID, Valid: true})
	gate := dataproducts.CertifyGate(dataproducts.CertifyInput{
		Kind:                    kind,
		Formula:                 firstNonEmpty(pgTextOrEmpty(row.Formula), stringField(payload, "formula")),
		Grain:                   firstNonEmpty(pgTextOrEmpty(row.Grain), stringField(payload, "grain")),
		OwnerFunction:           gateOwnerFunction(owner),
		QualityRules:            qrules,
		HasLinkedPii:            false,
		RequireQualityRules:     true,
		RequireReconciliationOk: false,
		RequireOntologyShape:    true,
		Anchors:                 anchors,
		EntityLabel:             firstNonEmpty(stringField(payload, "label"), stringField(payload, "entity_label"), kind),
		RelType:                 firstNonEmpty(stringField(payload, "rel_type"), stringField(payload, "relation")),
		RelSource:               firstNonEmpty(stringField(payload, "source"), stringField(payload, "from")),
		RelTarget:               firstNonEmpty(stringField(payload, "target"), stringField(payload, "to")),
		RecordsEnabled:          row.RecordsEnabled,
		AttributeSchema:         attrForGate,
		RequireAttrSchema:       row.RecordsEnabled,
		HasGlossaryLink:         glossCount > 0,
	})
	if gate.Passed {
		_, uerr := q.UpdateDataProductCertify(ctx, db.UpdateDataProductCertifyParams{
			ID:               row.ID,
			Status:           "production",
			ValidationStatus: "unknown",
			OwnerFunction:    owner,
		})
		if uerr != nil {
			return uuid.Nil, fmt.Errorf("certify data_product: %w", uerr)
		}
		if row.RecordsEnabled {
			attr, _ := dataproducts.ParseAttributeSchema(row.AttributeSchema)
			relName := dataproducts.SanitizeRelationName(row.Name)
			if err := dataproducts.CreateRecordsTable(ctx, db.Pool, relName, attr); err != nil {
				return uuid.Nil, fmt.Errorf("create records table: %w", err)
			}
			_, _ = q.UpdateDataProductRecordsRelation(ctx, db.UpdateDataProductRecordsRelationParams{
				ID:              row.ID,
				RecordsRelation: pgtype.Text{String: "gratia_records." + relName, Valid: true},
				Status:          pgtype.Text{String: "production", Valid: true},
			})
		}
		_ = MaybeMaterializeGraphEntity(ctx, q, finding.KnowledgeID, kind, display, row.Name)
	}
	return row.ID, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// gateOwnerFunction returns the owner string when set, else empty so the
// gate reports the missing owner item.
func gateOwnerFunction(owner pgtype.Text) string {
	if owner.Valid {
		return owner.String
	}
	return ""
}

func pgTextOrEmpty(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

func uniqueDPName(base string, findingID uuid.UUID) string {
	base = slugToken(base)
	if base == "" {
		base = "entity"
	}
	short := strings.ReplaceAll(findingID.String(), "-", "")
	if len(short) > 8 {
		short = short[:8]
	}
	return base + "-" + short
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}
