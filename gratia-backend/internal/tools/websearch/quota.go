package websearch

import (
	"context"
	"fmt"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
)

var ErrQuotaExceeded = fmt.Errorf("web_search quota_exceeded: daily cap reached; resets at 00:00 UTC")

func UsedToday(ctx context.Context, toolID uuid.UUID) (int, error) {
	if db.Pool == nil {
		return 0, nil
	}
	day := time.Now().UTC().Format("2006-01-02")
	var n int
	err := db.Pool.QueryRow(ctx, `
		SELECT count FROM gratia.tool_quota_daily WHERE tool_id=$1 AND day=$2::date`, toolID, day).Scan(&n)
	if err != nil {
		// no row
		return 0, nil
	}
	return n, nil
}

// ConsumeQuota increments today's counter if under cap. Returns ErrQuotaExceeded when blocked.
func ConsumeQuota(ctx context.Context, toolID uuid.UUID, cap int) (used int, err error) {
	if cap <= 0 {
		cap = DefaultDailyCap
	}
	if db.Pool == nil {
		return 0, fmt.Errorf("web_search quota: database unavailable")
	}
	day := time.Now().UTC().Format("2006-01-02")
	var n int
	err = db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.tool_quota_daily (tool_id, day, count)
		VALUES ($1, $2::date, 1)
		ON CONFLICT (tool_id, day) DO UPDATE
		SET count = gratia.tool_quota_daily.count + 1
		WHERE gratia.tool_quota_daily.count < $3
		RETURNING count`, toolID, day, cap).Scan(&n)
	if err != nil {
		// conflict path with WHERE false → no row
		cur, _ := UsedToday(ctx, toolID)
		if cur >= cap {
			return cur, ErrQuotaExceeded
		}
		return cur, fmt.Errorf("web_search quota: %w", err)
	}
	return n, nil
}
