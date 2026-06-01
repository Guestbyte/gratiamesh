package metrics

import (
	"context"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

// BuildChatBlockBySource assembles a ChatBlock filtered by source ("raw"
// for the external /v1/chat/completions API, "session" for in-app sessions).
// The "Total" window prefers UsageStatsChatGlobal when source == "raw"
// because that query has a covering index; for "session" we fall back to
// the same per-window query but without a time filter (handled by Epoch).
func BuildChatBlockBySource(ctx context.Context, q *db.Queries, label, source string, since5m, since24h, since7d pgtype.Timestamptz) ChatBlock {
	block := ChatBlock{
		Label:   label,
		Source:  source,
		Total:   loadChatWindow(ctx, q, source, Epoch),
		Last5m:  loadChatWindow(ctx, q, source, since5m),
		Last24h: loadChatWindow(ctx, q, source, since24h),
		Last7d:  loadChatWindow(ctx, q, source, since7d),
	}
	if source == "raw" {
		if g, err := q.UsageStatsChatGlobal(ctx); err == nil {
			block.Total = windowFromGlobal(g)
		}
	}
	return block
}

// BuildChatBlockCombined assembles the "all chat usage" block that merges
// both source flavours. Total is computed via UsageStatsChatAllGlobal so
// we don't have to sum two source-filtered queries client-side.
func BuildChatBlockCombined(ctx context.Context, q *db.Queries, label string, since5m, since24h, since7d pgtype.Timestamptz) ChatBlock {
	block := ChatBlock{
		Label:   label,
		Source:  "all",
		Total:   Window{},
		Last5m:  loadChatWindowAll(ctx, q, since5m),
		Last24h: loadChatWindowAll(ctx, q, since24h),
		Last7d:  loadChatWindowAll(ctx, q, since7d),
	}
	if g, err := q.UsageStatsChatAllGlobal(ctx); err == nil {
		block.Total = windowFromAllGlobal(g)
	}
	return block
}

func loadChatWindow(ctx context.Context, q *db.Queries, source string, since pgtype.Timestamptz) Window {
	w, err := q.UsageStatsChatWindow(ctx, db.UsageStatsChatWindowParams{CreatedAt: since, Source: source})
	if err != nil {
		return Window{}
	}
	return windowFromStats(w)
}

func loadChatWindowAll(ctx context.Context, q *db.Queries, since pgtype.Timestamptz) Window {
	w, err := q.UsageStatsChatWindowAll(ctx, since)
	if err != nil {
		return Window{}
	}
	return windowFromStatsAll(w)
}
