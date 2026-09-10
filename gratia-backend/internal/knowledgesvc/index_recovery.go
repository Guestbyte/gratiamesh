package knowledgesvc

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	jobStaleSecs        = 600 // 10m: reclaim zombie background jobs
	indexRecoveryMinAge = 900 // 15m: force-release index lock with no live work
	// Sync HTTP reindex should finish in seconds; orphan locks after Air/timeout are recovered faster.
	reindexLockRecoveryMinAge = 120 // 2m
)

// ReconcileIngestJobsWithTerminalDocuments completes ingest background jobs
// left pending/running after the document already reached a terminal state
// (ready/error). Common when Air reloads mid-job after IngestDocument updated
// the row but before CompleteBackgroundJob ran.
func ReconcileIngestJobsWithTerminalDocuments(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (int64, error) {
	if knowledgeID != uuid.Nil {
		return q.CompleteIngestJobsForReadyDocumentsByKnowledge(ctx, knowledgeID)
	}
	return q.CompleteIngestJobsForTerminalDocumentIngestJobs(ctx)
}

// ReconcileStaleBackgroundJobs requeues or fails jobs stuck in running.
func ReconcileStaleBackgroundJobs(ctx context.Context, q *db.Queries) (int64, error) {
	return q.ReclaimStaleRunningBackgroundJobs(ctx, jobStaleSecs)
}

// ReconcileStaleKnowledgeIndex releases index locks with no live pending work.
func ReconcileStaleKnowledgeIndex(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) bool {
	_, _ = ReconcileIngestJobsWithTerminalDocuments(ctx, q, knowledgeID)
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil || !k.IndexStartedAt.Valid {
		return false
	}
	minAge := time.Duration(indexRecoveryMinAge) * time.Second
	if pgText(k.IndexLockOwner) == IndexOwnerReindex {
		minAge = time.Duration(reindexLockRecoveryMinAge) * time.Second
	}
	if time.Since(k.IndexStartedAt.Time) < minAge {
		return false
	}
	// Pending jobs may be waiting on a stale lock; only running jobs mean live work.
	runningIngest, err := q.CountRunningIngestJobsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return false
	}
	runningSync, err := q.CountRunningSyncJobsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return false
	}
	if runningIngest > 0 || runningSync > 0 {
		return false
	}
	owner := pgText(k.IndexLockOwner)
	n, _ := q.FailRunningIndexRunsForKnowledge(ctx, db.FailRunningIndexRunsForKnowledgeParams{
		KnowledgeID: knowledgeID,
		ErrorText:   pgtype.Text{String: "stale index run recovered (no active jobs)", Valid: true},
	})
	_ = q.ForceReleaseKnowledgeIndexLock(ctx, knowledgeID)
	_ = RefreshKnowledgeStatus(ctx, q, knowledgeID)
	if n > 0 || owner != "" {
		log.Printf("[IndexRecovery] released stale lock knowledge=%s owner=%s failed_runs=%d", knowledgeID, owner, n)
	}
	return n > 0 || owner != ""
}

// ReconcileAllStaleIndexes runs global stale job + index lock recovery.
func ReconcileAllStaleIndexes(ctx context.Context, q *db.Queries) {
	if n, err := ReconcileStaleBackgroundJobs(ctx, q); err == nil && n > 0 {
		metrics.AddReaperReclaimed(n)
		alerts.MaybeJobsReaperReclaimed(ctx, q, n, "knowledgesvc.index_recovery")
		log.Printf("[IndexRecovery] reclaimed %d stale running background jobs", n)
	}
	if n, err := ReconcileIngestJobsWithTerminalDocuments(ctx, q, uuid.Nil); err == nil && n > 0 {
		log.Printf("[IndexRecovery] completed %d orphan ingest jobs for terminal documents", n)
	}
	rows, err := db.Pool.Query(ctx,
		`SELECT id FROM gratia.knowledge
		 WHERE index_started_at IS NOT NULL
		   AND index_started_at < now() - make_interval(secs => $1)`,
		indexRecoveryMinAge)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			continue
		}
		ReconcileStaleKnowledgeIndex(ctx, q, id)
	}
}

// UpdateIndexRunProgress merges progress details into the active running row.
func UpdateIndexRunProgress(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, details map[string]any) {
	if len(details) == 0 {
		return
	}
	b, err := json.Marshal(details)
	if err != nil {
		return
	}
	if _, err := q.UpdateKnowledgeIndexRunProgress(ctx, db.UpdateKnowledgeIndexRunProgressParams{
		KnowledgeID: knowledgeID,
		Details:     b,
	}); err != nil {
		return
	}
	logIndexRunEvent(ctx, q, "PROGRESS", knowledgeID, indexRunLogFields{details: details})
}
