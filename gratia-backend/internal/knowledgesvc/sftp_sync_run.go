package knowledgesvc

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gratia/internal/appsettings"
	"gratia/internal/db"
	"gratia/internal/extraction"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const jobKindSyncKnowledgeSFTP = "SyncKnowledgeSFTPJob"

// SyncSFTPJobArgs is stored on background_jobs for SFTP sync.
type SyncSFTPJobArgs struct {
	KnowledgeID       uuid.UUID `json:"knowledge_id"`
	ListOffset        int       `json:"list_offset,omitempty"`
	EnqueuedTotal     int       `json:"enqueued_total"`
	OCRImagesEnqueued int       `json:"ocr_images_enqueued,omitempty"`
	Phase             string    `json:"phase,omitempty"` // list | tombstone | archive | finalize
	Trigger           string    `json:"trigger,omitempty"`
}

// SyncSFTPResult summarizes a sync run.
type SyncSFTPResult struct {
	Imported         int  `json:"imported"`
	Skipped          int  `json:"skipped"`
	Errors           int  `json:"errors"`
	Enqueued         int  `json:"enqueued"`
	SkippedOverLimit int  `json:"skipped_over_limit"`
	Tombstoned       int  `json:"tombstoned"`
	Archived         int  `json:"archived"`
	Requeued         bool `json:"requeued,omitempty"`
}

// RunKnowledgeSFTPSync executes one slice of SFTP sync work.
func RunKnowledgeSFTPSync(ctx context.Context, q *db.Queries, args SyncSFTPJobArgs) (*SyncSFTPResult, bool, error) {
	ReconcileAllStaleIndexes(ctx, q)
	ReconcileStaleKnowledgeIndex(ctx, q, args.KnowledgeID)
	k, err := q.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return nil, false, err
	}
	if k.SourceType != "sftp" {
		return nil, false, fmt.Errorf("knowledge source is not sftp")
	}
	cfg, err := LoadSFTPConfig(k)
	if err != nil {
		return nil, false, err
	}

	limits, err := appsettings.ResolveS3SyncLimits(ctx, q)
	if err != nil {
		limits = appsettings.S3SyncLimits{MaxEnqueue: 5000, EnqueueBatch: 100, MaxPending: 500}
	}

	pending, err := q.CountPendingBackgroundJobsByKind(ctx, jobKindIngestKnowledgeDocument)
	if err == nil && pending >= limits.MaxPending {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeSFTP, args, 3, time.Now().Add(30*time.Second))
		return &SyncSFTPResult{Requeued: true}, true, nil
	}

	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}

	if phase == "finalize" {
		s3res, more, err := finalizeKnowledgeIndexRun(ctx, q, k, IndexOwnerSFTPSync)
		if err != nil {
			return nil, false, err
		}
		return &SyncSFTPResult{
			Enqueued:   s3res.Enqueued,
			Tombstoned: s3res.Tombstoned,
			Imported:   s3res.Imported,
			Skipped:    s3res.Skipped,
			Errors:     s3res.Errors,
			Requeued:   s3res.Requeued,
		}, more, nil
	}

	if IsFreshSFTPSyncStart(args) {
		trigger := strings.TrimSpace(args.Trigger)
		if trigger == "" {
			trigger = IndexTriggerSFTPSync
		}
		ok, err := BeginIndexRun(ctx, q, k.ID, IndexOwnerSFTPSync, trigger)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeSFTP, args, 3, time.Now().Add(60*time.Second))
			return &SyncSFTPResult{Requeued: true}, true, nil
		}
	}

	if phase == "archive" {
		n, err := runSFTPArchive(ctx, q, k, cfg)
		if err != nil {
			return nil, false, err
		}
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{"phase": "archive", "archived": n})
		args.Phase = "finalize"
		args.ListOffset = 0
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeSFTP, args, 3, time.Time{})
		return &SyncSFTPResult{Archived: n, Requeued: true}, true, nil
	}

	if phase == "tombstone" {
		res := &SyncSFTPResult{}
		if cfg.BlobMode == SFTPBlobRemote {
			tres, err := runSFTPTombstone(ctx, q, k, cfg, limits)
			if err != nil {
				return tres, false, err
			}
			res = tres
		}
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
			"phase":      "tombstone",
			"tombstoned": res.Tombstoned,
		})
		args.Phase = "archive"
		args.ListOffset = 0
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeSFTP, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	if limits.MaxEnqueue > 0 && args.EnqueuedTotal >= limits.MaxEnqueue {
		args.Phase = "tombstone"
		args.ListOffset = 0
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeSFTP, args, 3, time.Time{})
		return &SyncSFTPResult{SkippedOverLimit: 1, Requeued: true}, true, nil
	}

	conn, err := ResolveSFTPConnection(ctx, q, k)
	if err != nil {
		return nil, false, err
	}
	defer conn.Close()

	pageSize := limits.EnqueueBatch
	if pageSize <= 0 {
		pageSize = 100
	}
	objs, nextOffset, err := ListSFTPPage(conn.Client, cfg.RemotePath, args.ListOffset, pageSize)
	if err != nil {
		return nil, false, err
	}

	res := &SyncSFTPResult{}
	enqueued := 0
	ocrCfg := loadOCRConfigForSync(ctx, q)
	ocrCounter := &extraction.SyncOCRCounter{Enqueued: args.OCRImagesEnqueued}
	pattern := cfg.FilePattern

	for _, obj := range objs {
		if limits.MaxEnqueue > 0 && args.EnqueuedTotal+enqueued >= limits.MaxEnqueue {
			res.SkippedOverLimit++
			continue
		}
		base := filepath.Base(obj.Path)
		if !isSyncableKey(obj.Path) || !MatchSFTPFilePattern(base, pattern) {
			res.Skipped++
			continue
		}
		sourceURI := SFTPSourceURI(obj.Path)
		fileName := base
		storeKey := pgtype.Text{}
		if cfg.BlobMode == SFTPBlobMirror {
			storeKey = pgtype.Text{
				String: storage.Key(storage.PrefixKnowledge, k.ID.String()+"/sftp", fileName),
				Valid:  true,
			}
		}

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
				StorageKey:    storeKey,
				ExtractedText: pgtype.Text{},
				Status:        "pending",
				SourceURI:     pgtype.Text{String: sourceURI, Valid: true},
			})
			if err != nil {
				res.Errors++
				continue
			}
		} else if cfg.BlobMode == SFTPBlobRemote && doc.FileSize.Valid && doc.FileSize.Int64 == obj.Size && doc.Status == "ready" {
			// ponytail: size match skip for remote SoT
			res.Skipped++
			continue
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
	args.ListOffset = nextOffset
	UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
		"phase":               "list",
		"enqueued":            enqueued,
		"enqueued_total":      args.EnqueuedTotal,
		"ocr_images_enqueued": args.OCRImagesEnqueued,
		"has_more":            nextOffset > 0,
		"blob_mode":           cfg.BlobMode,
	})

	if nextOffset > 0 {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeSFTP, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	args.Phase = "tombstone"
	args.ListOffset = 0
	_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeSFTP, args, 3, time.Time{})
	res.Requeued = true
	return res, true, nil
}

func runSFTPTombstone(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, cfg *SFTPInlineConfig, limits appsettings.S3SyncLimits) (*SyncSFTPResult, error) {
	_ = limits
	res := &SyncSFTPResult{}
	conn, err := ResolveSFTPConnection(ctx, q, k)
	if err != nil {
		return res, err
	}
	defer conn.Close()
	presentPaths, err := ListAllSFTPPaths(conn.Client, cfg.RemotePath)
	if err != nil {
		return res, err
	}
	present := make(map[string]struct{}, len(presentPaths))
	for p := range presentPaths {
		present[SFTPSourceURI(p)] = struct{}{}
	}
	docs, err := q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		return res, err
	}
	for _, d := range docs {
		uri := strings.TrimSpace(pgText(d.SourceURI))
		if !strings.HasPrefix(uri, "sftp:") {
			continue
		}
		if _, ok := present[uri]; ok {
			continue
		}
		_ = q.CancelPendingIngestJobsForDocument(ctx, d.ID)
		sk, errDel := q.DeleteKnowledgeDocument(ctx, d.ID)
		if errDel != nil {
			log.Printf("[SFTPTombstone] knowledge=%s doc=%s delete err=%v", k.ID, d.ID, errDel)
			continue
		}
		if sk.Valid && sk.String != "" && storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, sk.String)
		}
		res.Tombstoned++
	}
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	return res, nil
}

func IsFreshSFTPSyncStart(args SyncSFTPJobArgs) bool {
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	return phase == "list" && args.ListOffset == 0 && args.EnqueuedTotal == 0
}

// EnqueueKnowledgeSFTPSync schedules a full sync for a collection.
func EnqueueKnowledgeSFTPSync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if strings.TrimSpace(trigger) == "" {
		trigger = IndexTriggerSFTPSync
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
	return finishEnqueueSync(ctx, knowledgeID, trigger, "sftp", enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeSFTP, SyncSFTPJobArgs{
		KnowledgeID: knowledgeID,
		Phase:       "list",
		Trigger:     trigger,
	}, 3, time.Time{}))
}

// ParseListOffset is a tiny helper for tests.
func ParseListOffset(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
