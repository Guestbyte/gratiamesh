package knowledgesvc

import (
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

// KnowledgeStatusInput drives collection-level display status (API / UI).
type KnowledgeStatusInput struct {
	StoredStatus                                          string
	Total, Ready, ErrorCount, PendingDocs, ProcessingDocs int64
	IndexActive                                           bool
	PendingIngestJobs                                     int64
	SourceType                                            string
	SyncSchedule                                          string
	NextSyncAt                                            pgtype.Timestamptz
}

// ComputeKnowledgeDisplayStatus returns ready | degraded | scheduled | processing | error | pending.
func ComputeKnowledgeDisplayStatus(in KnowledgeStatusInput) string {
	if in.SourceType == "graph" {
		if strings.EqualFold(strings.TrimSpace(in.StoredStatus), "error") {
			return "error"
		}
		return "ready"
	}
	stored := strings.ToLower(strings.TrimSpace(in.StoredStatus))
	busyDocs := in.PendingIngestJobs > 0 || in.ProcessingDocs > 0 || in.PendingDocs > 0
	if in.IndexActive || busyDocs {
		// Stuck index lock after a soft embedding failure leaves StoredStatus=degraded
		// with IndexActive still true; prefer degraded so the UI is not stuck on
		// "processing" while last_error already explains the embedding gap.
		if stored == "degraded" && !busyDocs {
			return "degraded"
		}
		return "processing"
	}
	if stored == "degraded" {
		return "degraded"
	}
	if in.Total > 0 && in.ErrorCount > 0 && in.Ready == 0 {
		return "error"
	}
	sched := strings.TrimSpace(in.SyncSchedule)
	if (in.SourceType == "s3" || in.SourceType == "drive" || in.SourceType == "git" || in.SourceType == "web" || in.SourceType == "microsoft365") &&
		sched != "" && in.NextSyncAt.Valid {
		if time.Now().UTC().Before(in.NextSyncAt.Time) {
			if in.Total == 0 || in.Ready > 0 || in.Ready+in.ErrorCount >= in.Total {
				return "scheduled"
			}
		}
	}
	if in.Total == 0 {
		return "pending"
	}
	if in.Ready == in.Total {
		return "ready"
	}
	if in.Ready > 0 {
		return "ready"
	}
	return "processing"
}

// DocumentDisplayStatus maps stored doc status + optional ingest job state to UI status.
func DocumentDisplayStatus(docStatus, ingestJobStatus string) string {
	ds := strings.ToLower(strings.TrimSpace(docStatus))
	js := strings.ToLower(strings.TrimSpace(ingestJobStatus))
	if ds == "ready" || ds == "error" {
		return ds
	}
	if js == "running" || ds == "extracting" || ds == "embedding" || ds == "chunking" {
		return "processing"
	}
	if js == "pending" || ds == "pending" {
		if js == "pending" {
			return "queued"
		}
		return "pending"
	}
	if ds != "" {
		return ds
	}
	return "pending"
}

// IngestJobStateMap collapses job rows to one state per document (running wins over pending).
func IngestJobStateMap(rows []db.ListIngestJobStatesForKnowledgeRow) map[string]string {
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		id := r.DocumentID.String()
		prev, ok := out[id]
		if !ok {
			out[id] = r.Status
			continue
		}
		if prev == "pending" && r.Status == "running" {
			out[id] = "running"
		}
	}
	return out
}
