package knowledgesvc

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestComputeKnowledgeDisplayStatus(t *testing.T) {
	tests := []struct {
		name string
		in   KnowledgeStatusInput
		want string
	}{
		{
			name: "graph always ready",
			in:   KnowledgeStatusInput{SourceType: "graph", Total: 0},
			want: "ready",
		},
		{
			name: "graph error stored",
			in:   KnowledgeStatusInput{SourceType: "graph", StoredStatus: "error"},
			want: "error",
		},
		{
			name: "processing index active",
			in:   KnowledgeStatusInput{Total: 3, Ready: 3, IndexActive: true, SourceType: "s3"},
			want: "processing",
		},
		{
			name: "scheduled s3 idle",
			in: KnowledgeStatusInput{
				Total: 2, Ready: 2, SourceType: "s3", SyncSchedule: "2m",
				NextSyncAt: mustTS("2099-01-01T00:00:00Z"),
			},
			want: "scheduled",
		},
		{
			name: "scheduled web idle",
			in: KnowledgeStatusInput{
				Total: 5, Ready: 5, SourceType: "web", SyncSchedule: "1h",
				NextSyncAt: mustTS("2099-01-01T00:00:00Z"),
			},
			want: "scheduled",
		},
		{
			name: "ready manual",
			in:   KnowledgeStatusInput{Total: 2, Ready: 2, SourceType: "files"},
			want: "ready",
		},
		{
			name: "degraded stored idle",
			in:   KnowledgeStatusInput{StoredStatus: "degraded", Total: 2, Ready: 2, SourceType: "drive"},
			want: "degraded",
		},
		{
			name: "degraded wins over stuck index lock",
			in: KnowledgeStatusInput{
				StoredStatus: "degraded", Total: 40, Ready: 40, IndexActive: true, SourceType: "web",
			},
			want: "degraded",
		},
		{
			name: "processing when degraded but docs still pending",
			in: KnowledgeStatusInput{
				StoredStatus: "degraded", Total: 40, Ready: 30, PendingDocs: 10, IndexActive: true, SourceType: "web",
			},
			want: "processing",
		},
		{
			name: "error all failed",
			in:   KnowledgeStatusInput{Total: 1, ErrorCount: 1, SourceType: "files"},
			want: "error",
		},
		{
			name: "processing queued docs",
			in:   KnowledgeStatusInput{Total: 2, PendingDocs: 1, SourceType: "s3"},
			want: "processing",
		},
	}
	for _, tc := range tests {
		got := ComputeKnowledgeDisplayStatus(tc.in)
		if got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestDocumentDisplayStatus(t *testing.T) {
	tests := []struct {
		doc, job, want string
	}{
		{"ready", "pending", "ready"},
		{"pending", "pending", "queued"},
		{"pending", "running", "processing"},
		{"extracting", "", "processing"},
		{"pending", "", "pending"},
		{"error", "running", "error"},
	}
	for _, tc := range tests {
		got := DocumentDisplayStatus(tc.doc, tc.job)
		if got != tc.want {
			t.Errorf("DocumentDisplayStatus(%q,%q)=%q want %q", tc.doc, tc.job, got, tc.want)
		}
	}
}

func mustTS(s string) pgtype.Timestamptz {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return pgtype.Timestamptz{Time: t, Valid: true}
}
