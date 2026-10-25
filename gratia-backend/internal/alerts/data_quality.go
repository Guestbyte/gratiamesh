package alerts

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"gratia/internal/db"
)

// MaybeDataQualityFailed fires when the QualityCheckJob marks a data product
// contract as failed (validation_status='failed'), so the owner/admin can
// act. Dedupe key is stable per data product + failing status, so it fires
// once per contract break (not once per scan cycle).
func MaybeDataQualityFailed(ctx context.Context, q *db.Queries, dpID uuid.UUID, dpName string, detail string) {
	if q == nil || dpID == uuid.Nil {
		return
	}
	raw := rulesRaw(ctx, q)
	if !enabled(raw, RuleDataQualityFailed) {
		return
	}
	svc := Service{Q: q}
	link := PublicBaseURL() + "/admin/discover/knowledge?q=" + dpID.String()
	svc.Fire(ctx, FireInput{
		Kind:         KindDataQualityFailed,
		Severity:     SeverityWarning,
		ResourceType: "data_product",
		ResourceID:   dpID.String(),
		DedupeKey:    fmt.Sprintf("%s:%s", KindDataQualityFailed, dpID.String()),
		Recipients:   defaultRecipients(ctx, q),
		Payload: map[string]any{
			"data_product_id":   dpID.String(),
			"data_product_name": dpName,
			"detail":            detail,
			"link":              link,
		},
		Subject: "[GratiaMesh] Data contract failed: " + dpName,
		Body:    fmt.Sprintf("A data product contract is failing quality checks.\nData product: %s (%s)\nDetail: %s\n\nOpen: %s\n", dpName, dpID.String(), detail, link),
	})
}
