package knowledgesvc

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"gratia/internal/appsettings"
	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/jobqueue"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	jobKindSyncKnowledgeS3         = "SyncKnowledgeS3Job"
	jobKindIngestKnowledgeDocument = "IngestKnowledgeDocumentJob"
)

// SyncS3JobArgs is stored on background_jobs for sync_knowledge_s3.
type SyncS3JobArgs struct {
	KnowledgeID       uuid.UUID `json:"knowledge_id"`
	ContinuationToken string    `json:"continuation_token,omitempty"`
	EnqueuedTotal     int       `json:"enqueued_total"`
	OCRImagesEnqueued int       `json:"ocr_images_enqueued,omitempty"`
	Phase             string    `json:"phase,omitempty"` // list | tombstone | finalize
	Trigger           string    `json:"trigger,omitempty"`
}

// SyncS3Result summarizes a sync run (API + job).
type SyncS3Result struct {
	Imported         int  `json:"imported"`
	Skipped          int  `json:"skipped"`
	Errors           int  `json:"errors"`
	Enqueued         int  `json:"enqueued"`
	SkippedOverLimit int  `json:"skipped_over_limit"`
	Tombstoned       int  `json:"tombstoned"`
	Requeued         bool `json:"requeued,omitempty"`
}

// RunKnowledgeS3Sync executes one slice of S3 sync work.
func RunKnowledgeS3Sync(ctx context.Context, q *db.Queries, args SyncS3JobArgs) (*SyncS3Result, bool, error) {
	ReconcileAllStaleIndexes(ctx, q)
	ReconcileStaleKnowledgeIndex(ctx, q, args.KnowledgeID)
	k, err := q.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return nil, false, err
	}
	if k.SourceType != "s3" {
		return nil, false, fmt.Errorf("knowledge source is not s3")
	}

	limits, err := appsettings.ResolveS3SyncLimits(ctx, q)
	if err != nil {
		limits = appsettings.S3SyncLimits{MaxEnqueue: 5000, EnqueueBatch: 100, MaxPending: 500}
	}

	pending, err := q.CountPendingBackgroundJobsByKind(ctx, jobKindIngestKnowledgeDocument)
	if err == nil && pending >= limits.MaxPending {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeS3, args, 3, time.Now().Add(30*time.Second))
		return &SyncS3Result{Requeued: true}, true, nil
	}

	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}

	if phase == "finalize" {
		if k.SourceType == "s3" {
			if _, err := runS3Tombstone(ctx, q, k, limits); err != nil {
				return nil, false, err
			}
		}
		return finalizeKnowledgeIndexRun(ctx, q, k, IndexOwnerS3Sync)
	}

	if IsFreshS3SyncStart(args) {
		trigger := strings.TrimSpace(args.Trigger)
		if trigger == "" {
			trigger = IndexTriggerS3Sync
		}
		ok, err := BeginIndexRun(ctx, q, k.ID, IndexOwnerS3Sync, trigger)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeS3, args, 3, time.Now().Add(60*time.Second))
			return &SyncS3Result{Requeued: true}, true, nil
		}
	}

	if phase == "tombstone" {
		res, err := runS3Tombstone(ctx, q, k, limits)
		if err != nil {
			return res, false, err
		}
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
			"phase":      "tombstone",
			"tombstoned": res.Tombstoned,
		})
		args.Phase = "finalize"
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeS3, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	if limits.MaxEnqueue > 0 && args.EnqueuedTotal >= limits.MaxEnqueue {
		args.Phase = "tombstone"
		args.ContinuationToken = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeS3, args, 3, time.Time{})
		return &SyncS3Result{SkippedOverLimit: 1, Requeued: true}, true, nil
	}

	conn, err := ResolveS3Connection(ctx, q, k)
	if err != nil {
		return nil, false, err
	}

	pageSize := int32(limits.EnqueueBatch)
	if pageSize <= 0 {
		pageSize = 100
	}
	objs, nextToken, err := storage.ListObjectsPage(ctx, conn.Store, conn.Bucket, conn.Prefix, args.ContinuationToken, pageSize)
	if err != nil {
		return nil, false, err
	}

	res := &SyncS3Result{}
	enqueued := 0
	ocrCfg := loadOCRConfigForSync(ctx, q)
	ocrCounter := &extraction.SyncOCRCounter{Enqueued: args.OCRImagesEnqueued}

	for _, obj := range objs {
		if limits.MaxEnqueue > 0 && args.EnqueuedTotal+enqueued >= limits.MaxEnqueue {
			res.SkippedOverLimit++
			continue
		}
		if !isSyncableKey(obj.Key) {
			res.Skipped++
			continue
		}
		sourceURI := "s3:" + obj.Key
		fileName := filepath.Base(obj.Key)
		storeKey := storage.Key(storage.PrefixKnowledge, k.ID.String()+"/s3", fileName)

		doc, findErr := q.GetKnowledgeDocumentBySourceURI(ctx, db.GetKnowledgeDocumentBySourceURIParams{
			KnowledgeID: k.ID,
			SourceURI:   pgtype.Text{String: sourceURI, Valid: true},
		})
		if findErr != nil {
			doc, err = q.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
				KnowledgeID:   k.ID,
				FileName:      fileName,
				ContentType:   pgtype.Text{String: guessContentType(fileName), Valid: true},
				FileSize:      pgtype.Int8{Int64: obj.Size, Valid: true},
				StorageKey:    pgtype.Text{String: storeKey, Valid: true},
				ExtractedText: pgtype.Text{},
				Status:        "pending",
				SourceURI:     pgtype.Text{String: sourceURI, Valid: true},
			})
			if err != nil {
				res.Errors++
				continue
			}
		}

		skipOCR := decideSyncSkipOCR(fileName, ocrCounter, ocrCfg)
		if err := EnqueueDocumentIngestOpts(ctx, q, IngestDocumentJobArgs{
			DocumentID: doc.ID,
			SkipOCR:    skipOCR,
		}); err != nil {
			res.Errors++
			continue
		}
		enqueued++
		res.Enqueued++
		res.Imported++
	}

	args.EnqueuedTotal += enqueued
	args.OCRImagesEnqueued = ocrCounter.Enqueued
	args.ContinuationToken = nextToken
	UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
		"phase":               "list",
		"enqueued":            enqueued,
		"enqueued_total":      args.EnqueuedTotal,
		"ocr_images_enqueued": args.OCRImagesEnqueued,
		"has_more":            nextToken != "",
	})

	if nextToken != "" {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeS3, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	args.Phase = "tombstone"
	args.ContinuationToken = ""
	_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeS3, args, 3, time.Time{})
	res.Requeued = true
	return res, true, nil
}

func enqueueBackgroundJob(ctx context.Context, q *db.Queries, kind string, args interface{}, maxAttempts int32, at time.Time) error {
	opts := jobqueue.EnqueueOpts{At: at}
	if s, ok := args.(SyncS3JobArgs); ok {
		phase := strings.TrimSpace(s.Phase)
		if phase == "" {
			phase = "list"
		}
		// Dedupe by collection + phase: two syncs of the same collection can
		// not run the same phase twice while one is pending/running.
		opts.DedupeKey = "s3:" + s.KnowledgeID.String() + ":" + phase
	}
	if s, ok := args.(SyncAzureBlobJobArgs); ok {
		phase := strings.TrimSpace(s.Phase)
		if phase == "" {
			phase = "list"
		}
		opts.DedupeKey = "azure_blob:" + s.KnowledgeID.String() + ":" + phase
	}
	return jobqueue.EnqueueWithOpts(ctx, q, kind, args, maxAttempts, opts)
}

// enqueueBackgroundJobIfNoPendingPhase avoids duplicate delayed sync steps (e.g. many
// finalize jobs) while the current worker is still marked running.
func enqueueBackgroundJobIfNoPendingPhase(ctx context.Context, q *db.Queries, kind string, knowledgeID uuid.UUID, phase string, args interface{}, maxAttempts int32, at time.Time) error {
	if phase == "" {
		phase = "list"
	}
	n, err := q.CountPendingSyncJobsForKnowledgeKindPhase(ctx, db.CountPendingSyncJobsForKnowledgeKindPhaseParams{
		Kind:  kind,
		Kid:   knowledgeID,
		Phase: phase,
	})
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return enqueueBackgroundJob(ctx, q, kind, args, maxAttempts, at)
}

func runS3Tombstone(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, limits appsettings.S3SyncLimits) (*SyncS3Result, error) {
	res := &SyncS3Result{}
	conn, err := ResolveS3Connection(ctx, q, k)
	if err != nil {
		return res, err
	}
	maxList := limits.MaxObjects
	objs, err := storage.ListAllPrefix(ctx, conn.Store, conn.Bucket, conn.Prefix, maxList)
	if err != nil {
		return res, err
	}
	present := make(map[string]struct{}, len(objs))
	for _, o := range objs {
		if isSyncableKey(o.Key) {
			present["s3:"+o.Key] = struct{}{}
		}
	}
	docs, err := q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		return res, err
	}
	for _, d := range docs {
		uri := strings.TrimSpace(pgText(d.SourceURI))
		if !strings.HasPrefix(uri, "s3:") {
			continue
		}
		if _, ok := present[uri]; ok {
			continue
		}
		_ = q.CancelPendingIngestJobsForDocument(ctx, d.ID)
		sk, errDel := q.DeleteKnowledgeDocument(ctx, d.ID)
		if errDel != nil {
			log.Printf("[S3Tombstone] knowledge=%s doc=%s delete err=%v", k.ID, d.ID, errDel)
			continue
		}
		if sk.Valid && sk.String != "" && storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, sk.String)
		}
		log.Printf("[S3Tombstone] knowledge=%q id=%s removed doc=%q uri=%s", k.Name, k.ID, d.FileName, uri)
		res.Tombstoned++
	}
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	return res, nil
}

func isS3BatchIngest(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) bool {
	if k.SourceType != "s3" {
		return false
	}
	if IsKnowledgeIndexActive(k) && pgText(k.IndexLockOwner) == IndexOwnerS3Sync {
		return true
	}
	n, err := q.CountPendingSyncJobsForKnowledge(ctx, k.ID)
	return err == nil && n > 0
}

// EnqueueKnowledgeS3Sync schedules a full sync for a collection.
func EnqueueKnowledgeS3Sync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if strings.TrimSpace(trigger) == "" {
		trigger = IndexTriggerS3Sync
	}
	ReconcileStaleKnowledgeIndex(ctx, q, knowledgeID)
	active, err := KnowledgeIndexRunActive(ctx, q, knowledgeID)
	if err != nil {
		return err
	}
	if active {
		RecordIndexRunSkipped(ctx, q, knowledgeID, trigger, ErrIndexInProgress.Error())
		return ErrIndexInProgress
	}
	return finishEnqueueSync(ctx, knowledgeID, trigger, "s3", enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeS3, SyncS3JobArgs{
		KnowledgeID: knowledgeID,
		Phase:       "list",
		Trigger:     trigger,
	}, 3, time.Time{}))
}
