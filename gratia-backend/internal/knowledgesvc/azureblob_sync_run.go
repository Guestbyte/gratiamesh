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
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const jobKindSyncKnowledgeAzureBlob = "SyncKnowledgeAzureBlobJob"

// SyncAzureBlobJobArgs is stored on background_jobs for azure blob sync.
type SyncAzureBlobJobArgs struct {
	KnowledgeID       uuid.UUID `json:"knowledge_id"`
	ContinuationToken string    `json:"continuation_token,omitempty"`
	EnqueuedTotal     int       `json:"enqueued_total"`
	OCRImagesEnqueued int       `json:"ocr_images_enqueued,omitempty"`
	Phase             string    `json:"phase,omitempty"` // list | tombstone | finalize
	Trigger           string    `json:"trigger,omitempty"`
}

// SyncAzureBlobResult summarizes a sync run.
type SyncAzureBlobResult struct {
	Imported         int  `json:"imported"`
	Skipped          int  `json:"skipped"`
	Errors           int  `json:"errors"`
	Enqueued         int  `json:"enqueued"`
	SkippedOverLimit int  `json:"skipped_over_limit"`
	Tombstoned       int  `json:"tombstoned"`
	Requeued         bool `json:"requeued,omitempty"`
}

// RunKnowledgeAzureBlobSync executes one slice of Azure Blob sync work.
func RunKnowledgeAzureBlobSync(ctx context.Context, q *db.Queries, args SyncAzureBlobJobArgs) (*SyncAzureBlobResult, bool, error) {
	ReconcileAllStaleIndexes(ctx, q)
	ReconcileStaleKnowledgeIndex(ctx, q, args.KnowledgeID)
	k, err := q.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return nil, false, err
	}
	if k.SourceType != "azure_blob" {
		return nil, false, fmt.Errorf("knowledge source is not azure_blob")
	}

	limits, err := appsettings.ResolveS3SyncLimits(ctx, q)
	if err != nil {
		limits = appsettings.S3SyncLimits{MaxEnqueue: 5000, EnqueueBatch: 100, MaxPending: 500}
	}

	pending, err := q.CountPendingBackgroundJobsByKind(ctx, jobKindIngestKnowledgeDocument)
	if err == nil && pending >= limits.MaxPending {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeAzureBlob, args, 3, time.Now().Add(30*time.Second))
		return &SyncAzureBlobResult{Requeued: true}, true, nil
	}

	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}

	if phase == "finalize" {
		if k.SourceType == "azure_blob" {
			if _, err := runAzureBlobTombstone(ctx, q, k, limits); err != nil {
				return nil, false, err
			}
		}
		s3res, more, err := finalizeKnowledgeIndexRun(ctx, q, k, IndexOwnerAzureBlobSync)
		if err != nil {
			return nil, false, err
		}
		return &SyncAzureBlobResult{
			Enqueued:   s3res.Enqueued,
			Tombstoned: s3res.Tombstoned,
			Imported:   s3res.Imported,
			Skipped:    s3res.Skipped,
			Errors:     s3res.Errors,
			Requeued:   s3res.Requeued,
		}, more, nil
	}

	if IsFreshAzureBlobSyncStart(args) {
		trigger := strings.TrimSpace(args.Trigger)
		if trigger == "" {
			trigger = IndexTriggerAzureBlobSync
		}
		ok, err := BeginIndexRun(ctx, q, k.ID, IndexOwnerAzureBlobSync, trigger)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeAzureBlob, args, 3, time.Now().Add(60*time.Second))
			return &SyncAzureBlobResult{Requeued: true}, true, nil
		}
	}

	if phase == "tombstone" {
		res, err := runAzureBlobTombstone(ctx, q, k, limits)
		if err != nil {
			return res, false, err
		}
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
			"phase":      "tombstone",
			"tombstoned": res.Tombstoned,
		})
		args.Phase = "finalize"
		args.ContinuationToken = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeAzureBlob, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	if limits.MaxEnqueue > 0 && args.EnqueuedTotal >= limits.MaxEnqueue {
		args.Phase = "tombstone"
		args.ContinuationToken = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeAzureBlob, args, 3, time.Time{})
		return &SyncAzureBlobResult{SkippedOverLimit: 1, Requeued: true}, true, nil
	}

	conn, err := ResolveAzureBlobConnection(ctx, q, k)
	if err != nil {
		return nil, false, err
	}

	pageSize := int32(limits.EnqueueBatch)
	if pageSize <= 0 {
		pageSize = 100
	}
	objs, nextToken, err := ListAzureBlobsPage(ctx, conn.Client, conn.Container, conn.Prefix, args.ContinuationToken, pageSize)
	if err != nil {
		return nil, false, err
	}

	res := &SyncAzureBlobResult{}
	enqueued := 0
	ocrCfg := loadOCRConfigForSync(ctx, q)
	ocrCounter := &extraction.SyncOCRCounter{Enqueued: args.OCRImagesEnqueued}
	pattern := conn.FilePattern

	for _, obj := range objs {
		if limits.MaxEnqueue > 0 && args.EnqueuedTotal+enqueued >= limits.MaxEnqueue {
			res.SkippedOverLimit++
			continue
		}
		base := filepath.Base(obj.Key)
		if !isSyncableKey(obj.Key) || !MatchAzureBlobFilePattern(base, pattern) {
			res.Skipped++
			continue
		}
		sourceURI := "azure_blob:" + obj.Key
		fileName := base
		storeKey := storage.Key(storage.PrefixKnowledge, k.ID.String()+"/azure_blob", fileName)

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
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeAzureBlob, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	args.Phase = "tombstone"
	args.ContinuationToken = ""
	_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeAzureBlob, args, 3, time.Time{})
	res.Requeued = true
	return res, true, nil
}

func runAzureBlobTombstone(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, limits appsettings.S3SyncLimits) (*SyncAzureBlobResult, error) {
	res := &SyncAzureBlobResult{}
	conn, err := ResolveAzureBlobConnection(ctx, q, k)
	if err != nil {
		return res, err
	}
	maxList := limits.MaxObjects
	objs, err := ListAllAzureBlobPrefix(ctx, conn.Client, conn.Container, conn.Prefix, maxList)
	if err != nil {
		return res, err
	}
	present := make(map[string]struct{}, len(objs))
	pattern := conn.FilePattern
	for _, o := range objs {
		base := filepath.Base(o.Key)
		if isSyncableKey(o.Key) && MatchAzureBlobFilePattern(base, pattern) {
			present["azure_blob:"+o.Key] = struct{}{}
		}
	}
	docs, err := q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		return res, err
	}
	for _, d := range docs {
		uri := strings.TrimSpace(pgText(d.SourceURI))
		if !strings.HasPrefix(uri, "azure_blob:") {
			continue
		}
		if _, ok := present[uri]; ok {
			continue
		}
		_ = q.CancelPendingIngestJobsForDocument(ctx, d.ID)
		sk, errDel := q.DeleteKnowledgeDocument(ctx, d.ID)
		if errDel != nil {
			log.Printf("[AzureBlobTombstone] knowledge=%s doc=%s delete err=%v", k.ID, d.ID, errDel)
			continue
		}
		if sk.Valid && sk.String != "" && storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, sk.String)
		}
		log.Printf("[AzureBlobTombstone] knowledge=%q id=%s removed doc=%q uri=%s", k.Name, k.ID, d.FileName, uri)
		res.Tombstoned++
	}
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	return res, nil
}

func IsFreshAzureBlobSyncStart(args SyncAzureBlobJobArgs) bool {
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	return phase == "list" && args.ContinuationToken == "" && args.EnqueuedTotal == 0
}

// EnqueueKnowledgeAzureBlobSync schedules a full sync for a collection.
func EnqueueKnowledgeAzureBlobSync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if strings.TrimSpace(trigger) == "" {
		trigger = IndexTriggerAzureBlobSync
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
	return finishEnqueueSync(ctx, knowledgeID, trigger, "azure_blob", enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeAzureBlob, SyncAzureBlobJobArgs{
		KnowledgeID: knowledgeID,
		Phase:       "list",
		Trigger:     trigger,
	}, 3, time.Time{}))
}

func isAzureBlobBatchIngest(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) bool {
	if k.SourceType != "azure_blob" {
		return false
	}
	if IsKnowledgeIndexActive(k) && pgText(k.IndexLockOwner) == IndexOwnerAzureBlobSync {
		return true
	}
	n, err := q.CountPendingSyncJobsForKnowledge(ctx, k.ID)
	return err == nil && n > 0
}
