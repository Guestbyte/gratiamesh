package knowledgesvc

import (
	"context"

	"gratia/internal/appsettings"
	"gratia/internal/db"
)

// knowledgeDownloadMaxBytes reads app_settings (falls back to 50 MiB).
func knowledgeDownloadMaxBytes(ctx context.Context, q *db.Queries) int64 {
	if q == nil {
		return appsettings.KnowledgeDownloadMaxBytesDefault
	}
	row, err := q.GetAppSettings(ctx)
	if err != nil {
		return appsettings.KnowledgeDownloadMaxBytesDefault
	}
	return appsettings.ResolveKnowledgeDownloadMaxBytes(row)
}
