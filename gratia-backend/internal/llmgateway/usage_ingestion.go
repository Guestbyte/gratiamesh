package llmgateway

import (
	"context"
	"fmt"
	"log"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// RecordIngestionPoolUsage stores OCR and knowledge ingestion pool usage with
// the fields required by gratia.usage_log. The specific ingestion path remains
// in metadata.source.
func RecordIngestionPoolUsage(ctx context.Context, q *db.Queries, owner uuid.NullUUID, p db.InsertUsageLogParams) (err error) {
	defer func() {
		if err != nil {
			log.Printf("usage_log: ingestion pool usage failed: %v", err)
		}
	}()
	var actor uuid.UUID
	if s, e := auth.CurrentUserID(ctx); e == nil {
		actor, _ = uuid.Parse(s)
	}
	user, err := q.GetIngestionUsageUser(ctx, actor, owner.UUID)
	if err != nil {
		return fmt.Errorf("resolve ingestion usage user: %w", err)
	}
	p.UserID = user
	p.Operation = "chat"
	p.Source = "raw"
	p.StatusCode = pgtype.Int4{Int32: 200, Valid: true}
	return RecordUsageLog(ctx, q, p)
}
