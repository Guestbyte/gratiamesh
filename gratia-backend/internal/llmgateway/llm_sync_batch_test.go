package llmgateway

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestLLMUpdatedAfterLastSync(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		llmUpdated pgtype.Timestamptz
		lastSynced pgtype.Timestamptz
		syncStatus string
		want       bool
	}{
		{"no prior sync row", pgtype.Timestamptz{Time: base, Valid: true}, pgtype.Timestamptz{}, "", true},
		{"failed status", pgtype.Timestamptz{Time: base, Valid: true}, pgtype.Timestamptz{Time: base, Valid: true}, "failed", true},
		{"unchanged", pgtype.Timestamptz{Time: base, Valid: true}, pgtype.Timestamptz{Time: base.Add(time.Hour), Valid: true}, "synced", false},
		{"llm newer", pgtype.Timestamptz{Time: base.Add(2 * time.Hour), Valid: true}, pgtype.Timestamptz{Time: base, Valid: true}, "synced", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := llmNeedsResyncByTimestamps(tc.llmUpdated, tc.lastSynced, tc.syncStatus)
			if got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
