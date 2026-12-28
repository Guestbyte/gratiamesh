package db

import (
	"context"

	"github.com/google/uuid"
)

// GetIngestionUsageUser resolves the required usage_log user for OCR and
// ingestion: the calling user, the knowledge owner, or an enabled administrator.
func (q *Queries) GetIngestionUsageUser(ctx context.Context, actor, owner uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.db.QueryRow(ctx, `SELECT id FROM gratia.users
WHERE id = $1 OR id = $2 OR (enabled AND role IN ('admin', 'superadmin'))
ORDER BY CASE WHEN id = $1 THEN 0 WHEN id = $2 THEN 1 WHEN email = 'root' THEN 2 ELSE 3 END, created_at
LIMIT 1`, actor, owner).Scan(&id)
	return id, err
}
