package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// PromoteFinding materializes a validated finding into the Gold catalog and
// returns the target row id for discovery_findings.promoted_to.
// relationship findings are skipped (no catalog row yet).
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
		return uuid.Nil, nil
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
		Status:        "production",
		ApprovedBy:    approvedBy,
		ApprovedAt:    now,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("upsert glossary: %w", err)
	}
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
	row, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name:          uniqueDPName(name, finding.ID),
		DisplayName:   display,
		Description:   pgtype.Text{String: fmt.Sprintf("Certified from discovery finding %s", finding.ID), Valid: true},
		Version:       "1.0.0",
		Status:        "production",
		Kind:          kind,
		OwnerFunction: owner,
		SourceType:    "knowledge",
		SourceConfig:  srcCfg,
		KnowledgeID:   uuid.NullUUID{UUID: finding.KnowledgeID, Valid: true},
		PiiHandling:   finding.PiiHandling,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert data_product: %w", err)
	}
	return row.ID, nil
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
