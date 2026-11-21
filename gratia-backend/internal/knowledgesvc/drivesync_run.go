package knowledgesvc

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/appsettings"
	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const jobKindSyncKnowledgeDrive = "SyncKnowledgeDriveJob"

// SyncDriveJobArgs is stored on background_jobs for sync_knowledge_drive.
type SyncDriveJobArgs struct {
	KnowledgeID       uuid.UUID `json:"knowledge_id"`
	PageToken         string    `json:"page_token,omitempty"`
	EnqueuedTotal     int       `json:"enqueued_total"`
	OCRImagesEnqueued int       `json:"ocr_images_enqueued,omitempty"`
	Phase             string    `json:"phase,omitempty"`
	Trigger           string    `json:"trigger,omitempty"`
	SeenFileIDs       []string  `json:"seen_file_ids,omitempty"`
}

// SyncDriveResult summarizes a sync run (API + job).
type SyncDriveResult struct {
	Imported         int  `json:"imported"`
	Skipped          int  `json:"skipped"`
	Errors           int  `json:"errors"`
	Enqueued         int  `json:"enqueued"`
	SkippedOverLimit int  `json:"skipped_over_limit"`
	Tombstoned       int  `json:"tombstoned"`
	Requeued         bool `json:"requeued,omitempty"`
}

// RunKnowledgeDriveSync executes one slice of Drive sync work.
func RunKnowledgeDriveSync(ctx context.Context, q *db.Queries, args SyncDriveJobArgs) (*SyncDriveResult, bool, error) {
	ReconcileAllStaleIndexes(ctx, q)
	ReconcileStaleKnowledgeIndex(ctx, q, args.KnowledgeID)
	k, err := q.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return nil, false, err
	}
	if k.SourceType != "drive" {
		return nil, false, fmt.Errorf("knowledge source is not drive")
	}

	limits, err := appsettings.ResolveS3SyncLimits(ctx, q)
	if err != nil {
		limits = appsettings.S3SyncLimits{MaxEnqueue: 5000, EnqueueBatch: 100, MaxPending: 500}
	}

	pending, err := q.CountPendingBackgroundJobsByKind(ctx, jobKindIngestKnowledgeDocument)
	if err == nil && pending >= limits.MaxPending {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeDrive, args, 3, time.Now().Add(30*time.Second))
		return &SyncDriveResult{Requeued: true}, true, nil
	}

	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}

	if phase == "finalize" {
		if k.SourceType == "drive" {
			if _, err := runDriveTombstone(ctx, q, k, args.SeenFileIDs); err != nil {
				return nil, false, err
			}
		}
		s3res, more, err := finalizeKnowledgeIndexRun(ctx, q, k, IndexOwnerDriveSync)
		if err != nil {
			return nil, false, err
		}
		return &SyncDriveResult{
			Enqueued:   s3res.Enqueued,
			Tombstoned: s3res.Tombstoned,
			Imported:   s3res.Imported,
			Skipped:    s3res.Skipped,
			Errors:     s3res.Errors,
			Requeued:   s3res.Requeued,
		}, more, nil
	}

	if IsFreshDriveSyncStart(args) {
		trigger := strings.TrimSpace(args.Trigger)
		if trigger == "" {
			trigger = IndexTriggerDriveSync
		}
		ok, err := BeginIndexRun(ctx, q, k.ID, IndexOwnerDriveSync, trigger)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeDrive, args, 3, time.Now().Add(60*time.Second))
			return &SyncDriveResult{Requeued: true}, true, nil
		}
		args.SeenFileIDs = nil
	}

	if phase == "tombstone" {
		res, err := runDriveTombstone(ctx, q, k, args.SeenFileIDs)
		if err != nil {
			return res, false, err
		}
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
			"phase":      "tombstone",
			"tombstoned": res.Tombstoned,
		})
		args.Phase = "finalize"
		args.PageToken = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeDrive, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	if limits.MaxEnqueue > 0 && args.EnqueuedTotal >= limits.MaxEnqueue {
		args.Phase = "tombstone"
		args.PageToken = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeDrive, args, 3, time.Time{})
		return &SyncDriveResult{SkippedOverLimit: 1, Requeued: true}, true, nil
	}

	conn, err := ResolveDriveConnection(ctx, q, k)
	if err != nil {
		return nil, false, err
	}
	svc, err := NewDriveService(ctx, conn.ServiceAccount)
	if err != nil {
		return nil, false, err
	}

	batch := int64(limits.EnqueueBatch)
	if batch <= 0 {
		batch = 50
	}
	page, err := ListDriveFilesPage(ctx, svc, conn.FolderID, args.PageToken, batch)
	if err != nil {
		return nil, false, err
	}

	res := &SyncDriveResult{}
	enqueued := 0
	seen := append([]string(nil), args.SeenFileIDs...)
	ocrCfg := loadOCRConfigForSync(ctx, q)
	ocrCounter := &extraction.SyncOCRCounter{Enqueued: args.OCRImagesEnqueued}

	for _, meta := range page.Files {
		if limits.MaxEnqueue > 0 && args.EnqueuedTotal+enqueued >= limits.MaxEnqueue {
			res.SkippedOverLimit++
			continue
		}
		seen = append(seen, meta.ID)
		sourceURI := SourceURIForDriveFile(conn, meta.ID)
		fileName := filenameWithSuffix(meta.Name, "")
		if pair, ok := driveGoogleExport[strings.TrimSpace(meta.MimeType)]; ok {
			fileName = filenameWithSuffix(meta.Name, pair.suffix)
		}
		storeKey := storage.Key(storage.PrefixKnowledge, k.ID.String()+"/drive", fileName)

		doc, findErr := q.GetKnowledgeDocumentBySourceURI(ctx, db.GetKnowledgeDocumentBySourceURIParams{
			KnowledgeID: k.ID,
			SourceURI:   pgtype.Text{String: sourceURI, Valid: true},
		})
		if findErr != nil {
			ct := contentTypeForDriveMeta(meta)
			doc, err = q.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
				KnowledgeID:   k.ID,
				FileName:      fileName,
				ContentType:   pgtype.Text{String: ct, Valid: ct != ""},
				FileSize:      pgtype.Int8{Int64: meta.Size, Valid: meta.Size > 0},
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
	args.PageToken = page.NextPageToken
	args.SeenFileIDs = seen
	UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
		"phase":               "list",
		"enqueued":            enqueued,
		"enqueued_total":      args.EnqueuedTotal,
		"ocr_images_enqueued": args.OCRImagesEnqueued,
		"has_more":            page.NextPageToken != "",
	})

	if page.NextPageToken != "" {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeDrive, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	args.Phase = "tombstone"
	args.PageToken = ""
	_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeDrive, args, 3, time.Time{})
	res.Requeued = true
	return res, true, nil
}

func runDriveTombstone(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, seen []string) (*SyncDriveResult, error) {
	res := &SyncDriveResult{}
	present := make(map[string]struct{}, len(seen))
	for _, id := range seen {
		if id != "" {
			present[id] = struct{}{}
		}
	}
	conn, err := ResolveDriveConnection(ctx, q, k)
	if err != nil {
		return res, err
	}
	docs, err := q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		return res, err
	}
	for _, d := range docs {
		uri := strings.TrimSpace(pgText(d.SourceURI))
		if !strings.HasPrefix(uri, "drive-datasource:") && !strings.HasPrefix(uri, "drive-inline:") {
			continue
		}
		fid := driveFileIDFromURI(uri)
		if _, ok := present[fid]; ok || fid == "" {
			continue
		}
		_ = q.CancelPendingIngestJobsForDocument(ctx, d.ID)
		sk, errDel := q.DeleteKnowledgeDocument(ctx, d.ID)
		if errDel != nil {
			log.Printf("[DriveTombstone] knowledge=%s doc=%s delete err=%v", k.ID, d.ID, errDel)
			continue
		}
		if sk.Valid && sk.String != "" && storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, sk.String)
		}
		log.Printf("[DriveTombstone] knowledge=%q id=%s removed doc=%q uri=%s", k.Name, k.ID, d.FileName, uri)
		res.Tombstoned++
	}
	_ = conn
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	return res, nil
}

func driveFileIDFromURI(uri string) string {
	parts := strings.Split(uri, ":")
	if len(parts) < 3 {
		return ""
	}
	return parts[len(parts)-1]
}

func IsFreshDriveSyncStart(args SyncDriveJobArgs) bool {
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	return phase == "list" && args.PageToken == "" && args.EnqueuedTotal == 0
}

// EnqueueKnowledgeDriveSync schedules a full sync for a drive collection.
func EnqueueKnowledgeDriveSync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if strings.TrimSpace(trigger) == "" {
		trigger = IndexTriggerDriveSync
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
	return finishEnqueueSync(ctx, knowledgeID, trigger, "drive", enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeDrive, SyncDriveJobArgs{
		KnowledgeID: knowledgeID,
		Phase:       "list",
		Trigger:     trigger,
	}, 3, time.Time{}))
}

// LoadDocumentBytesFromDrive downloads file content during ingest.
func LoadDocumentBytesFromDrive(
	ctx context.Context,
	doc db.GratiaKnowledgeDocument,
	fileID string,
) ([]byte, string, error) {
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, doc.KnowledgeID)
	if err != nil {
		return nil, "", err
	}
	conn, err := ResolveDriveConnection(ctx, q, k)
	if err != nil {
		return nil, "", err
	}
	svc, err := NewDriveService(ctx, conn.ServiceAccount)
	if err != nil {
		return nil, "", err
	}
	meta := DriveFileMeta{ID: fileID, Name: doc.FileName, MimeType: pgText(doc.ContentType)}
	raw, ct, fn, err := DownloadDriveFile(ctx, svc, meta, knowledgeDownloadMaxBytes(ctx, q))
	if err != nil {
		return nil, "", err
	}
	if doc.StorageKey.Valid && doc.StorageKey.String != "" && storage.Default().Enabled() {
		_ = storage.Default().Put(ctx, doc.StorageKey.String, ct, raw)
	}
	_ = fn
	return raw, ct, nil
}

func enqueueFinalizeSyncJob(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) error {
	const phase = "finalize"
	if k.SourceType == "drive" {
		return enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeDrive, k.ID, phase, SyncDriveJobArgs{
			KnowledgeID: k.ID,
			Phase:       phase,
		}, 3, time.Now().Add(30*time.Second))
	}
	if k.SourceType == "git" {
		return enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeGit, k.ID, phase, SyncGitJobArgs{
			KnowledgeID: k.ID,
			Phase:       phase,
		}, 3, time.Now().Add(30*time.Second))
	}
	if k.SourceType == "web" {
		return enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeWeb, k.ID, phase, SyncWebJobArgs{
			KnowledgeID: k.ID,
			Phase:       phase,
		}, 3, time.Now().Add(30*time.Second))
	}
	if k.SourceType == "microsoft365" {
		return enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeMicrosoft365, k.ID, phase, SyncMicrosoft365JobArgs{
			KnowledgeID: k.ID,
			Phase:       phase,
		}, 3, time.Now().Add(30*time.Second))
	}
	if k.SourceType == "azure_blob" {
		return enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeAzureBlob, k.ID, phase, SyncAzureBlobJobArgs{
			KnowledgeID: k.ID,
			Phase:       phase,
		}, 3, time.Now().Add(30*time.Second))
	}
	if k.SourceType == "sftp" {
		return enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeSFTP, k.ID, phase, SyncSFTPJobArgs{
			KnowledgeID: k.ID,
			Phase:       phase,
		}, 3, time.Now().Add(30*time.Second))
	}
	return enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeS3, k.ID, phase, SyncS3JobArgs{
		KnowledgeID: k.ID,
		Phase:       phase,
	}, 3, time.Now().Add(30*time.Second))
}

func isDriveBatchIngest(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) bool {
	if k.SourceType != "drive" {
		return false
	}
	if IsKnowledgeIndexActive(k) && pgText(k.IndexLockOwner) == IndexOwnerDriveSync {
		return true
	}
	n, err := q.CountPendingSyncJobsForKnowledge(ctx, k.ID)
	return err == nil && n > 0
}
