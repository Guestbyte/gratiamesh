package knowledgesvc

import (
	"context"
	"encoding/json"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// EnrichedKnowledgeDocuments returns document rows with display_status for the API.
func EnrichedKnowledgeDocuments(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) ([]map[string]interface{}, error) {
	docs, err := q.ListKnowledgeDocuments(ctx, knowledgeID)
	if err != nil {
		return nil, err
	}
	jobRows, err := q.ListIngestJobStatesForKnowledge(ctx, knowledgeID)
	if err != nil {
		return nil, err
	}
	jobStates := IngestJobStateMap(jobRows)

	out := make([]map[string]interface{}, 0, len(docs))
	for _, d := range docs {
		var m map[string]interface{}
		b, err := json.Marshal(d)
		if err != nil {
			continue
		}
		if err := json.Unmarshal(b, &m); err != nil {
			continue
		}
		js := jobStates[d.ID.String()]
		display := DocumentDisplayStatus(d.Status, js)
		m["display_status"] = display
		if js != "" {
			m["ingest_job_status"] = js
		}
		out = append(out, m)
	}
	return out, nil
}

// DisplayStatusInputForKnowledge loads counts and returns input for ComputeKnowledgeDisplayStatus.
func DisplayStatusInputForKnowledge(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (KnowledgeStatusInput, error) {
	in := KnowledgeStatusInput{
		StoredStatus: k.Status,
		SourceType:   k.SourceType,
		SyncSchedule: pgText(k.SyncSchedule),
		NextSyncAt:   k.NextSyncAt,
		IndexActive:  IsKnowledgeIndexActive(k),
	}
	rows, err := q.CountKnowledgeDocumentsByStatus(ctx, k.ID)
	if err != nil {
		return in, err
	}
	for _, r := range rows {
		in.Total += r.Count
		switch r.Status {
		case "ready":
			in.Ready = r.Count
		case "error":
			in.ErrorCount = r.Count
		case "pending":
			in.PendingDocs = r.Count
		case "extracting", "embedding", "chunking":
			in.ProcessingDocs += r.Count
		}
	}
	pendingJobs, err := q.CountPendingIngestJobsForKnowledge(ctx, k.ID)
	if err != nil {
		return in, err
	}
	in.PendingIngestJobs = pendingJobs
	reindexJobs, err := q.CountPendingReindexJobsForKnowledge(ctx, k.ID)
	if err != nil {
		return in, err
	}
	if reindexJobs > 0 {
		in.PendingIngestJobs += reindexJobs
		in.IndexActive = true
	}
	syncJobs, err := q.CountPendingSyncJobsForKnowledge(ctx, k.ID)
	if err == nil && syncJobs > 0 && !in.IndexActive {
		in.IndexActive = true
	}
	return in, nil
}

func DisplayStatusForKnowledge(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) (string, error) {
	in, err := DisplayStatusInputForKnowledge(ctx, q, k)
	if err != nil {
		return "", err
	}
	return ComputeKnowledgeDisplayStatus(in), nil
}
