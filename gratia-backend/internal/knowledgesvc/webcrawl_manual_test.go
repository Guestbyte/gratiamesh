package knowledgesvc

import (
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestShouldAbortStaleManualWebSync(t *testing.T) {
	now := time.Now().UTC()
	fresh := SyncWebJobArgs{Phase: "list"}
	stale := SyncWebJobArgs{Phase: "list", PagesFetched: 3, Frontier: []webFrontierItem{{URL: "https://example.com"}}}
	tests := []struct {
		name string
		k    db.GratiaKnowledge
		args SyncWebJobArgs
		want bool
	}{
		{
			name: "scheduled collection not aborted",
			k: db.GratiaKnowledge{
				SyncSchedule: pgtype.Text{String: "1h", Valid: true},
			},
			args: fresh,
			want: false,
		},
		{
			name: "manual fresh crawl allowed",
			k: db.GratiaKnowledge{
				SyncSchedule: pgtype.Text{},
			},
			args: fresh,
			want: false,
		},
		{
			name: "manual stale chain no lock",
			k: db.GratiaKnowledge{
				SyncSchedule: pgtype.Text{},
			},
			args: stale,
			want: true,
		},
		{
			name: "manual active web crawl",
			k: db.GratiaKnowledge{
				SyncSchedule:   pgtype.Text{},
				IndexLockOwner: pgtype.Text{String: IndexOwnerWebSync, Valid: true},
				IndexStartedAt: pgtype.Timestamptz{Time: now, Valid: true},
			},
			args: stale,
			want: false,
		},
		{
			name: "manual ingest lock leftover",
			k: db.GratiaKnowledge{
				SyncSchedule:   pgtype.Text{},
				IndexLockOwner: pgtype.Text{String: IndexOwnerIngest, Valid: true},
				IndexStartedAt: pgtype.Timestamptz{Time: now, Valid: true},
			},
			args: stale,
			want: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldAbortStaleManualWebSync(tc.k, tc.args); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestIsManualSyncSchedule(t *testing.T) {
	if !IsManualSyncSchedule("") {
		t.Fatal("empty should be manual")
	}
	if IsManualSyncSchedule("1h") {
		t.Fatal("preset should not be manual")
	}
}
