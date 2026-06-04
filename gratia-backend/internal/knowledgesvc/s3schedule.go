package knowledgesvc

import (
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// IsManualSyncSchedule is true when no automatic scheduler tick should run
// (empty schedule = "Manual only" in the UI).
func IsManualSyncSchedule(schedule string) bool {
	return strings.TrimSpace(schedule) == ""
}

// ComputeNextSyncAt returns the next run time for a sync_schedule preset.
func ComputeNextSyncAt(schedule string) pgtype.Timestamptz {
	s := strings.TrimSpace(schedule)
	if s == "" {
		return pgtype.Timestamptz{Valid: false}
	}
	var d time.Duration
	switch s {
	case "2m":
		d = 2 * time.Minute
	case "15m":
		d = 15 * time.Minute
	case "1h":
		d = time.Hour
	case "6h":
		d = 6 * time.Hour
	case "24h":
		d = 24 * time.Hour
	default:
		return pgtype.Timestamptz{Valid: false}
	}
	t := time.Now().UTC().Add(d)
	return pgtype.Timestamptz{Time: t, Valid: true}
}
