package configbundle

import (
	"context"
	"fmt"
	"time"

	"gratia/internal/db"
)

// ConfigWatermark returns the latest updated_at across core definition tables.
// Used for optional If-Unmodified-Since on import apply.
func ConfigWatermark(ctx context.Context, q *db.Queries) (time.Time, error) {
	if q == nil {
		return time.Time{}, fmt.Errorf("configbundle: nil queries")
	}
	// Pool is on db package; use raw query via Querier isn't available for unions.
	// Prefer a dedicated sqlc query if present; fall back via db.Pool.
	if db.Pool == nil {
		return time.Time{}, fmt.Errorf("configbundle: db pool not initialized")
	}
	var ts *time.Time
	err := db.Pool.QueryRow(ctx, `
		SELECT MAX(t) FROM (
			SELECT MAX(updated_at) AS t FROM gratia.agents
			UNION ALL SELECT MAX(updated_at) FROM gratia.tools
			UNION ALL SELECT MAX(updated_at) FROM gratia.llms
			UNION ALL SELECT MAX(updated_at) FROM gratia.knowledge
			UNION ALL SELECT MAX(updated_at) FROM gratia.datasources
			UNION ALL SELECT MAX(updated_at) FROM gratia.mcp_servers
			UNION ALL SELECT MAX(updated_at) FROM gratia.sandboxes
			UNION ALL SELECT MAX(updated_at) FROM gratia.tool_groups
			UNION ALL SELECT MAX(updated_at) FROM gratia.data_retrievers
			UNION ALL SELECT MAX(updated_at) FROM gratia.app_settings
			UNION ALL SELECT MAX(updated_at) FROM gratia.data_products
			UNION ALL SELECT MAX(updated_at) FROM gratia.glossary
			UNION ALL SELECT MAX(updated_at) FROM gratia.oauth_clients
		) s`).Scan(&ts)
	if err != nil {
		return time.Time{}, fmt.Errorf("config watermark: %w", err)
	}
	if ts == nil {
		return time.Time{}, nil
	}
	return ts.UTC(), nil
}
