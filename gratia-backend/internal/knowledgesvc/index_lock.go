package knowledgesvc

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	IndexOwnerS3Sync           = "s3_sync"
	IndexOwnerDriveSync        = "drive_sync"
	IndexOwnerGitSync          = "git_sync"
	IndexOwnerWebSync          = "web_sync"
	IndexOwnerMicrosoft365Sync = "microsoft365_sync"
	IndexOwnerAzureBlobSync    = "azure_blob_sync"
	IndexOwnerSFTPSync         = "sftp_sync"
	IndexOwnerReindex          = "reindex"
	IndexOwnerIngest           = "ingest"

	indexLockStaleSecs = 6 * 3600
)

var ErrIndexInProgress = errors.New("knowledge index already in progress")

// ErrDocumentNotFound is returned when a document id is missing or not in the collection.
var ErrDocumentNotFound = errors.New("knowledge document not found")

func IsFreshS3SyncStart(args SyncS3JobArgs) bool {
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	return phase == "list" && args.ContinuationToken == "" && args.EnqueuedTotal == 0
}

func IsKnowledgeIndexActive(k db.GratiaKnowledge) bool {
	if !k.IndexStartedAt.Valid {
		return false
	}
	return time.Since(k.IndexStartedAt.Time) < indexLockStaleSecs*time.Second
}

func TryAcquireKnowledgeIndexLock(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, owner string) (bool, error) {
	_, err := q.TryAcquireKnowledgeIndexLock(ctx, db.TryAcquireKnowledgeIndexLockParams{
		ID:        knowledgeID,
		Owner:     pgtype.Text{String: owner, Valid: true},
		StaleSecs: indexLockStaleSecs,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func ReleaseKnowledgeIndexLock(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, owner string, duration time.Duration) error {
	secs := int32(duration.Seconds())
	if secs < 1 {
		secs = 1
	}
	return q.ReleaseKnowledgeIndexLock(ctx, db.ReleaseKnowledgeIndexLockParams{
		ID:           knowledgeID,
		Owner:        pgtype.Text{String: owner, Valid: true},
		DurationSecs: secs,
	})
}

func KnowledgeIndexRunActive(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (bool, error) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return false, err
	}
	if IsKnowledgeIndexActive(k) {
		return true, nil
	}
	syncN, err := q.CountPendingSyncJobsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return false, err
	}
	if syncN > 0 {
		return true, nil
	}
	reindexN, err := q.CountPendingReindexJobsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return false, err
	}
	if reindexN > 0 {
		return true, nil
	}
	_, _ = ReconcileIngestJobsWithTerminalDocuments(ctx, q, knowledgeID)
	ingestN, err := q.CountPendingIngestJobsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return false, err
	}
	return ingestN > 0, nil
}

func SchedulePresetSeconds(schedule string) int32 {
	switch strings.TrimSpace(schedule) {
	case "2m":
		return 120
	case "15m":
		return 900
	case "1h":
		return 3600
	case "6h":
		return 21600
	case "24h":
		return 86400
	default:
		return 0
	}
}

func MinSyncSchedulePreset(lastSecs int32) string {
	if lastSecs <= 0 {
		return ""
	}
	presets := []struct {
		name string
		secs int32
	}{
		{"2m", 120},
		{"15m", 900},
		{"1h", 3600},
		{"6h", 21600},
		{"24h", 86400},
	}
	for _, p := range presets {
		if p.secs >= lastSecs {
			return p.name
		}
	}
	return "24h"
}

func ValidateSyncScheduleAgainstLastIndex(schedule string, lastSecs int32) error {
	schedule = strings.TrimSpace(schedule)
	if schedule == "" || lastSecs <= 0 {
		return nil
	}
	presetSecs := SchedulePresetSeconds(schedule)
	if presetSecs <= 0 {
		return nil
	}
	if presetSecs < lastSecs {
		minPreset := MinSyncSchedulePreset(lastSecs)
		return fmt.Errorf(
			"sync_schedule %q is shorter than last full index (%ds); use %q or longer",
			schedule, lastSecs, minPreset,
		)
	}
	return nil
}

func ComputeNextSyncAtAfterIndex(schedule string, lastIndexSecs int32) pgtype.Timestamptz {
	next := ComputeNextSyncAt(schedule)
	if !next.Valid {
		return next
	}
	if lastIndexSecs <= 0 {
		return next
	}
	minAt := time.Now().UTC().Add(time.Duration(lastIndexSecs) * time.Second)
	if next.Time.Before(minAt) {
		next.Time = minAt
	}
	return next
}

func indexRunStartedAt(k db.GratiaKnowledge) time.Time {
	if k.IndexStartedAt.Valid {
		return k.IndexStartedAt.Time
	}
	return time.Now().UTC()
}

// finalizeKnowledgeIndexRun waits for pending doc ingests, reindexes once, releases lock.
func finalizeKnowledgeIndexRun(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, owner string) (*SyncS3Result, bool, error) {
	if n, err := ReconcileIngestJobsWithTerminalDocuments(ctx, q, k.ID); err == nil && n > 0 {
		log.Printf("[IndexFinalize] knowledge=%s completed %d orphan ingest jobs before finalize", k.ID, n)
	}
	pending, err := q.CountPendingIngestJobsForKnowledge(ctx, k.ID)
	if err != nil {
		return nil, false, err
	}
	if pending > 0 {
		log.Printf("[IndexFinalize] knowledge=%s owner=%s waiting for %d ingest jobs", k.ID, owner, pending)
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
			"phase":              "finalize",
			"waiting_for_ingest": pending,
		})
		_ = enqueueFinalizeSyncJob(ctx, q, k)
		return &SyncS3Result{Requeued: true}, true, nil
	}

	lockOwner := pgText(k.IndexLockOwner)
	if lockOwner == "" {
		lockOwner = owner
	}

	started := indexRunStartedAt(k)
	UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{"phase": "reindex"})
	res, reErr := reindexKnowledgeUnlocked(ctx, q, k.ID)
	if errors.Is(reErr, ErrIndexInProgress) {
		_ = enqueueFinalizeSyncJob(ctx, q, k)
		return &SyncS3Result{Requeued: true}, true, nil
	}
	finish := IndexRunFinish{
		Status: IndexRunStatusCompleted,
		Details: map[string]any{
			"documents_reindexed": res.Documents,
			"chunks_created":      res.Chunks,
			"knowledge_status":    res.Status,
		},
	}
	if reErr != nil && !errors.Is(reErr, ErrEmbeddingUnavailable) {
		finish.Status = IndexRunStatusFailed
		finish.Error = reErr.Error()
		_ = EndIndexRun(ctx, q, k.ID, lockOwner, time.Since(started), finish)
		return nil, false, reErr
	}
	if reErr != nil {
		finish.Details["embedding_warning"] = reErr.Error()
	}
	duration := time.Since(started)
	_ = EndIndexRun(ctx, q, k.ID, lockOwner, duration, finish)

	if reErr == nil {
		_ = q.ClearKnowledgeLastError(ctx, k.ID)
		_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	}

	k2, _ := q.GetKnowledgeByID(ctx, k.ID)
	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	next := ComputeNextSyncAtAfterIndex(pgText(k2.SyncSchedule), k2.LastIndexDurationSecs)
	_ = q.UpdateKnowledgeSyncState(ctx, db.UpdateKnowledgeSyncStateParams{
		ID:           k.ID,
		LastSyncedAt: now,
		NextSyncAt:   next,
	})
	return &SyncS3Result{}, false, nil
}
