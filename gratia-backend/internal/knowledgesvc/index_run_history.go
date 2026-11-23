package knowledgesvc

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	IndexRunStatusRunning        = "running"
	IndexRunStatusCompleted      = "completed"
	IndexRunStatusFailed         = "failed"
	IndexRunStatusSkippedOverlap = "skipped_overlap"

	IndexTriggerS3Sync           = "s3_sync"
	IndexTriggerDriveSync        = "drive_sync"
	IndexTriggerGitSync          = "git_sync"
	IndexTriggerWebSync          = "web_sync"
	IndexTriggerMicrosoft365Sync = "microsoft365_sync"
	IndexTriggerAzureBlobSync    = "azure_blob_sync"
	IndexTriggerSFTPSync         = "sftp_sync"
	IndexTriggerManualSync       = "manual_sync"
	IndexTriggerScheduled        = "scheduled_sync"
	IndexTriggerInitialSync      = "initial_sync"
	IndexTriggerReindex          = "reindex"
	IndexTriggerIngest           = "ingest"
	IndexTriggerRetry            = "retry"
)

// IndexRunFinish carries completion metadata for knowledge_index_runs.
type IndexRunFinish struct {
	Status  string
	Error   string
	Details map[string]any
}

// RecordIndexRunSkipped logs an index attempt rejected due to overlap.
func RecordIndexRunSkipped(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger, reason string) {
	now := time.Now().UTC()
	details, _ := json.Marshal(map[string]any{"skipped_overlap": true, "reason": reason})
	_, _ = q.InsertKnowledgeIndexRun(ctx, db.InsertKnowledgeIndexRunParams{
		KnowledgeID:  knowledgeID,
		Trigger:      trigger,
		Owner:        pgtype.Text{},
		Status:       IndexRunStatusSkippedOverlap,
		StartedAt:    pgtype.Timestamptz{Time: now, Valid: true},
		FinishedAt:   pgtype.Timestamptz{Time: now, Valid: true},
		DurationSecs: pgtype.Int4{Int32: 0, Valid: true},
		ErrorText:    pgtype.Text{String: reason, Valid: reason != ""},
		Details:      details,
	})
	logIndexRunEvent(ctx, q, "SKIPPED", knowledgeID, indexRunLogFields{
		trigger: trigger,
		status:  IndexRunStatusSkippedOverlap,
		reason:  reason,
	})
}

// BeginIndexRun acquires the lock and opens a running history row.
func BeginIndexRun(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, owner, trigger string) (bool, error) {
	ok, err := TryAcquireKnowledgeIndexLock(ctx, q, knowledgeID, owner)
	if err != nil || !ok {
		return ok, err
	}
	_, err = q.InsertKnowledgeIndexRun(ctx, db.InsertKnowledgeIndexRunParams{
		KnowledgeID: knowledgeID,
		Trigger:     trigger,
		Owner:       pgtype.Text{String: owner, Valid: true},
		Status:      IndexRunStatusRunning,
	})
	if err != nil {
		_ = ReleaseKnowledgeIndexLock(ctx, q, knowledgeID, owner, time.Second)
		return false, err
	}
	logIndexRunEvent(ctx, q, "START", knowledgeID, indexRunLogFields{
		owner:   owner,
		trigger: trigger,
		status:  IndexRunStatusRunning,
	})
	_ = q.UpdateKnowledgeStatus(ctx, db.UpdateKnowledgeStatusParams{ID: knowledgeID, Status: "embedding"})
	return true, nil
}

// EndIndexRun completes the active run row and releases the lock.
func EndIndexRun(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, owner string, duration time.Duration, finish IndexRunFinish) error {
	// Detach from request cancel so a timed-out HTTP client cannot leave the
	// collection permanently locked (UI "processing").
	ctx = context.WithoutCancel(ctx)
	secs := int32(duration.Seconds())
	if secs < 1 {
		secs = 1
	}
	status := finish.Status
	if status == "" {
		status = IndexRunStatusCompleted
	}
	var details []byte
	if len(finish.Details) > 0 {
		details, _ = json.Marshal(finish.Details)
	}
	var errText pgtype.Text
	if finish.Error != "" {
		errText = pgtype.Text{String: finish.Error, Valid: true}
	}
	finished, finishErr := q.FinishKnowledgeIndexRun(ctx, db.FinishKnowledgeIndexRunParams{
		KnowledgeID:  knowledgeID,
		Owner:        pgtype.Text{String: owner, Valid: true},
		Status:       status,
		DurationSecs: secs,
		ErrorText:    errText,
		Details:      details,
	})
	if finishErr == nil {
		webhooks.EmitKnowledgeReindexFinished(ctx, q, finished)
		alerts.MaybeKnowledgeReindexAlert(ctx, q, finished)
	}
	logIndexRunEvent(ctx, q, "END", knowledgeID, indexRunLogFields{
		owner:    owner,
		trigger:  indexRunTriggerFromOwner(owner),
		status:   status,
		duration: duration,
		error:    finish.Error,
		details:  finish.Details,
	})
	if err := ReleaseKnowledgeIndexLock(ctx, q, knowledgeID, owner, duration); err != nil {
		log.Printf("[IndexRun] release lock failed knowledge=%s owner=%s: %v — force releasing", knowledgeID, owner, err)
		_ = q.ForceReleaseKnowledgeIndexLock(ctx, knowledgeID)
		return err
	}
	return nil
}

type indexRunLogFields struct {
	owner    string
	trigger  string
	status   string
	duration time.Duration
	error    string
	reason   string
	details  map[string]any
}

func logIndexRunEvent(ctx context.Context, q *db.Queries, phase string, knowledgeID uuid.UUID, f indexRunLogFields) {
	label := indexRunKnowledgeLabel(ctx, q, knowledgeID)
	parts := []string{
		fmt.Sprintf("[IndexRun] %s knowledge=%s", phase, label),
	}
	if f.owner != "" {
		parts = append(parts, "owner="+f.owner)
	}
	if f.trigger != "" {
		parts = append(parts, "trigger="+f.trigger)
	}
	if f.status != "" {
		parts = append(parts, "status="+f.status)
	}
	if f.duration > 0 {
		parts = append(parts, fmt.Sprintf("duration=%s", formatIndexRunDuration(f.duration)))
	}
	if f.reason != "" {
		parts = append(parts, "reason="+f.reason)
	}
	if f.error != "" {
		parts = append(parts, "error="+f.error)
	}
	if detailText := formatIndexRunDetails(f.details); detailText != "" {
		parts = append(parts, "details="+detailText)
	}
	log.Print(strings.Join(parts, " "))
}

func indexRunKnowledgeLabel(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) string {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return "id=" + knowledgeID.String()
	}
	name := strings.TrimSpace(k.Name)
	if name == "" {
		return "id=" + knowledgeID.String()
	}
	return fmt.Sprintf("%q id=%s", name, knowledgeID)
}

func formatIndexRunDuration(d time.Duration) string {
	secs := int(d.Round(time.Second).Seconds())
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	if secs < 3600 {
		return fmt.Sprintf("%dm%ds", secs/60, secs%60)
	}
	return fmt.Sprintf("%dh%dm", secs/3600, (secs%3600)/60)
}

func formatIndexRunDetails(details map[string]any) string {
	if len(details) == 0 {
		return ""
	}
	b, err := json.Marshal(details)
	if err != nil {
		return ""
	}
	return string(b)
}

func indexRunTriggerFromOwner(owner string) string {
	switch strings.TrimSpace(owner) {
	case IndexOwnerReindex:
		return IndexTriggerReindex
	case IndexOwnerIngest:
		return IndexTriggerIngest
	case IndexOwnerS3Sync:
		return IndexTriggerS3Sync
	case IndexOwnerDriveSync:
		return IndexTriggerDriveSync
	case IndexOwnerGitSync:
		return IndexTriggerGitSync
	case IndexOwnerWebSync:
		return IndexTriggerWebSync
	case IndexOwnerMicrosoft365Sync:
		return IndexTriggerMicrosoft365Sync
	case IndexOwnerAzureBlobSync:
		return IndexTriggerAzureBlobSync
	case IndexOwnerSFTPSync:
		return IndexTriggerSFTPSync
	default:
		return ""
	}
}

func finishEnqueueSync(ctx context.Context, knowledgeID uuid.UUID, trigger, source string, err error) error {
	if err == nil && trigger == IndexTriggerScheduled {
		webhooks.EmitScheduleTick(ctx, knowledgeID, source)
	}
	return err
}
