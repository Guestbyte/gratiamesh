package jobs

import (
	"context"
	"log"
	"time"

	"gratia/internal/db"
	"gratia/internal/retention"
	"gratia/internal/storage"

	"github.com/jackc/pgx/v5/pgtype"
)

// PurgeProductRetention deletes chats, usage, audit rows, and export objects
// older than the configured windows. A window of 0 keeps the data.
func PurgeProductRetention(ctx context.Context, q *db.Queries, now time.Time) {
	if q == nil {
		return
	}
	row, err := q.GetDataRetention(ctx)
	if err != nil {
		return
	}
	purgeChats(ctx, q, now, row.ChatDays)
	purgeByDays(ctx, now, row.UsageDays, func(ts pgtype.Timestamptz) (int64, error) {
		return q.PurgeUsageLogOlderThan(ctx, ts)
	}, "usage_log")
	purgeByDays(ctx, now, row.AuditDays, func(ts pgtype.Timestamptz) (int64, error) {
		return q.PurgeAuditEventsOlderThan(ctx, ts)
	}, "audit_events")
	purgeExports(ctx, q, now, row.ExportDays)
}

func purgeChats(ctx context.Context, q *db.Queries, now time.Time, days int32) {
	cut, ok := retention.Cutoff(now, days)
	if !ok {
		return
	}
	ts := pgtype.Timestamptz{Time: cut, Valid: true}
	keys, err := q.ListExpiredChatAttachmentKeys(ctx, ts)
	if err == nil {
		deleteObjectKeys(ctx, keys)
	}
	n, err := q.PurgeChatSessionsOlderThan(ctx, ts)
	if err == nil && n > 0 {
		log.Printf("[Jobs] purged %d chat sessions older than %d days", n, days)
	}
}

func purgeByDays(ctx context.Context, now time.Time, days int32, run func(pgtype.Timestamptz) (int64, error), label string) {
	cut, ok := retention.Cutoff(now, days)
	if !ok {
		return
	}
	n, err := run(pgtype.Timestamptz{Time: cut, Valid: true})
	if err == nil && n > 0 {
		log.Printf("[Jobs] purged %d %s rows older than %d days", n, label, days)
	}
}

func purgeExports(ctx context.Context, q *db.Queries, now time.Time, days int32) {
	cut, ok := retention.Cutoff(now, days)
	if !ok {
		return
	}
	rows, err := q.ListExpiredConfigExports(ctx, pgtype.Timestamptz{Time: cut, Valid: true})
	if err != nil {
		return
	}
	var n int
	for _, row := range rows {
		if row.S3Key.Valid && row.S3Key.String != "" {
			_ = storage.Default().Delete(ctx, row.S3Key.String)
		}
		if err := q.DeleteConfigExport(ctx, row.ID); err == nil {
			n++
		}
	}
	if n > 0 {
		log.Printf("[Jobs] purged %d config exports older than %d days", n, days)
	}
}

func deleteObjectKeys(ctx context.Context, keys []string) {
	st := storage.Default()
	if st == nil || !st.Enabled() {
		return
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		_ = st.Delete(ctx, key)
	}
}
