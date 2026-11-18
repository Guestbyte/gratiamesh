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

const jobKindSyncKnowledgeMicrosoft365 = "SyncKnowledgeMicrosoft365Job"

// SyncMicrosoft365JobArgs is stored on background_jobs for SharePoint sync.
type SyncMicrosoft365JobArgs struct {
	KnowledgeID       uuid.UUID `json:"knowledge_id"`
	Phase             string    `json:"phase,omitempty"`
	NextLink          string    `json:"next_link,omitempty"`
	FolderQueue       []string  `json:"folder_queue,omitempty"`
	CurrentFolder     string    `json:"current_folder,omitempty"`
	SiteID            string    `json:"site_id,omitempty"`
	DriveID           string    `json:"drive_id,omitempty"`
	EnqueuedTotal     int       `json:"enqueued_total"`
	OCRImagesEnqueued int       `json:"ocr_images_enqueued,omitempty"`
	Trigger           string    `json:"trigger,omitempty"`
	SeenItemIDs       []string  `json:"seen_item_ids,omitempty"`
}

// SyncMicrosoft365Result summarizes a sync run.
type SyncMicrosoft365Result struct {
	Imported         int  `json:"imported"`
	Skipped          int  `json:"skipped"`
	Errors           int  `json:"errors"`
	Enqueued         int  `json:"enqueued"`
	SkippedOverLimit int  `json:"skipped_over_limit"`
	Tombstoned       int  `json:"tombstoned"`
	Requeued         bool `json:"requeued,omitempty"`
}

// RunKnowledgeMicrosoft365Sync executes one slice of SharePoint sync work.
func RunKnowledgeMicrosoft365Sync(ctx context.Context, q *db.Queries, args SyncMicrosoft365JobArgs) (*SyncMicrosoft365Result, bool, error) {
	ReconcileAllStaleIndexes(ctx, q)
	ReconcileStaleKnowledgeIndex(ctx, q, args.KnowledgeID)
	k, err := q.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return nil, false, err
	}
	if k.SourceType != "microsoft365" {
		return nil, false, fmt.Errorf("knowledge source is not microsoft365")
	}

	limits, err := appsettings.ResolveS3SyncLimits(ctx, q)
	if err != nil {
		limits = appsettings.S3SyncLimits{MaxEnqueue: 5000, EnqueueBatch: 100, MaxPending: 500}
	}

	pending, err := q.CountPendingBackgroundJobsByKind(ctx, jobKindIngestKnowledgeDocument)
	if err == nil && pending >= limits.MaxPending {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, args, 3, time.Now().Add(30*time.Second))
		return &SyncMicrosoft365Result{Requeued: true}, true, nil
	}

	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}

	if phase == "finalize" {
		if k.SourceType == "microsoft365" {
			if _, err := runMicrosoft365Tombstone(ctx, q, k, args.SeenItemIDs); err != nil {
				return nil, false, err
			}
		}
		s3res, more, err := finalizeKnowledgeIndexRun(ctx, q, k, IndexOwnerMicrosoft365Sync)
		if err != nil {
			return nil, false, err
		}
		return &SyncMicrosoft365Result{
			Enqueued:   s3res.Enqueued,
			Tombstoned: s3res.Tombstoned,
			Imported:   s3res.Imported,
			Skipped:    s3res.Skipped,
			Errors:     s3res.Errors,
			Requeued:   s3res.Requeued,
		}, more, nil
	}

	if isFreshMicrosoft365SyncStart(args) {
		trigger := strings.TrimSpace(args.Trigger)
		if trigger == "" {
			trigger = IndexTriggerMicrosoft365Sync
		}
		ok, err := BeginIndexRun(ctx, q, k.ID, IndexOwnerMicrosoft365Sync, trigger)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, args, 3, time.Now().Add(60*time.Second))
			return &SyncMicrosoft365Result{Requeued: true}, true, nil
		}
		args.SeenItemIDs = nil
		args.FolderQueue = nil
		args.CurrentFolder = ""
		args.NextLink = ""
	}

	if phase == "tombstone" {
		res, err := runMicrosoft365Tombstone(ctx, q, k, args.SeenItemIDs)
		if err != nil {
			return res, false, err
		}
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
			"phase":      "tombstone",
			"tombstoned": res.Tombstoned,
		})
		args.Phase = "finalize"
		args.NextLink = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	if limits.MaxEnqueue > 0 && args.EnqueuedTotal >= limits.MaxEnqueue {
		args.Phase = "tombstone"
		args.NextLink = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, args, 3, time.Time{})
		return &SyncMicrosoft365Result{SkippedOverLimit: 1, Requeued: true}, true, nil
	}

	conn, err := ResolveMicrosoft365Connection(ctx, q, k)
	if err != nil {
		return nil, false, err
	}
	client := NewMicrosoft365Client(conn)

	siteID := strings.TrimSpace(args.SiteID)
	if siteID == "" {
		siteID = strings.TrimSpace(pgText(k.Microsoft365SiteID))
	}
	if siteID == "" {
		siteID, err = client.ResolveSite(ctx)
		if err != nil {
			return nil, false, err
		}
		args.SiteID = siteID
		_ = q.UpdateKnowledgeMicrosoft365SiteDrive(ctx, db.UpdateKnowledgeMicrosoft365SiteDriveParams{
			ID:     k.ID,
			SiteID: pgtype.Text{String: siteID, Valid: true},
		})
	}

	driveID := strings.TrimSpace(args.DriveID)
	if driveID == "" {
		driveID = strings.TrimSpace(pgText(k.Microsoft365DriveID))
	}
	if driveID == "" {
		driveID, err = client.ResolveDefaultDrive(ctx, siteID)
		if err != nil {
			return nil, false, err
		}
		args.DriveID = driveID
		_ = q.UpdateKnowledgeMicrosoft365SiteDrive(ctx, db.UpdateKnowledgeMicrosoft365SiteDriveParams{
			ID:      k.ID,
			DriveID: pgtype.Text{String: driveID, Valid: true},
		})
	}

	queue := append([]string(nil), args.FolderQueue...)
	currentFolder := strings.TrimSpace(args.CurrentFolder)
	if currentFolder == "" && args.NextLink == "" {
		if len(queue) == 0 {
			rootID, err := client.ResolveFolder(ctx, driveID, conn.FolderPath)
			if err != nil {
				return nil, false, err
			}
			queue = []string{rootID}
		}
		if len(queue) > 0 {
			currentFolder = queue[0]
			queue = queue[1:]
		}
	}
	if currentFolder == "" {
		args.Phase = "tombstone"
		args.NextLink = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, args, 3, time.Time{})
		return &SyncMicrosoft365Result{Requeued: true}, true, nil
	}

	batch := limits.EnqueueBatch
	if batch <= 0 {
		batch = 50
	}
	page, err := client.ListChildrenPage(ctx, driveID, currentFolder, args.NextLink, batch)
	if err != nil {
		return nil, false, err
	}

	res := &SyncMicrosoft365Result{}
	enqueued := 0
	seen := append([]string(nil), args.SeenItemIDs...)
	ocrCfg := loadOCRConfigForSync(ctx, q)
	ocrCounter := &extraction.SyncOCRCounter{Enqueued: args.OCRImagesEnqueued}

	for _, meta := range page.Items {
		if meta.IsFolder {
			if conn.Recursive {
				queue = append(queue, meta.ID)
			}
			continue
		}
		if !MatchMicrosoft365FilePattern(meta.Name, conn.FilePattern) {
			res.Skipped++
			continue
		}
		if !IsSyncableMicrosoft365Item(meta.Name, meta.Mime) {
			res.Skipped++
			continue
		}
		if limits.MaxEnqueue > 0 && args.EnqueuedTotal+enqueued >= limits.MaxEnqueue {
			res.SkippedOverLimit++
			continue
		}
		seen = append(seen, meta.ID)
		sourceURI := SourceURIForMicrosoft365File(conn, meta.ID)
		storeKey := storage.Key(storage.PrefixKnowledge, k.ID.String()+"/microsoft365", meta.Name)

		doc, findErr := q.GetKnowledgeDocumentBySourceURI(ctx, db.GetKnowledgeDocumentBySourceURIParams{
			KnowledgeID: k.ID,
			SourceURI:   pgtype.Text{String: sourceURI, Valid: true},
		})
		if findErr != nil {
			ct := contentTypeForMicrosoft365Item(meta)
			doc, err = q.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
				KnowledgeID:   k.ID,
				FileName:      meta.Name,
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

		skipOCR := decideSyncSkipOCR(meta.Name, ocrCounter, ocrCfg)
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
	args.SeenItemIDs = seen
	args.FolderQueue = queue
	args.CurrentFolder = currentFolder
	args.NextLink = page.NextLink

	UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
		"phase":               "list",
		"enqueued":            enqueued,
		"enqueued_total":      args.EnqueuedTotal,
		"ocr_images_enqueued": args.OCRImagesEnqueued,
		"has_more":            page.NextLink != "" || len(queue) > 0,
	})

	if page.NextLink != "" {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	if len(queue) > 0 {
		args.CurrentFolder = ""
		args.NextLink = ""
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	args.Phase = "tombstone"
	args.NextLink = ""
	args.CurrentFolder = ""
	args.FolderQueue = nil
	_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeMicrosoft365, args, 3, time.Time{})
	res.Requeued = true
	return res, true, nil
}

func runMicrosoft365Tombstone(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, seen []string) (*SyncMicrosoft365Result, error) {
	res := &SyncMicrosoft365Result{}
	present := make(map[string]struct{}, len(seen))
	for _, id := range seen {
		if id != "" {
			present[id] = struct{}{}
		}
	}
	docs, err := q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		return res, err
	}
	for _, d := range docs {
		uri := strings.TrimSpace(pgText(d.SourceURI))
		if !strings.HasPrefix(uri, "microsoft365-datasource:") && !strings.HasPrefix(uri, "microsoft365-inline:") {
			continue
		}
		fid := microsoft365ItemIDFromURI(uri)
		if _, ok := present[fid]; ok || fid == "" {
			continue
		}
		_ = q.CancelPendingIngestJobsForDocument(ctx, d.ID)
		sk, errDel := q.DeleteKnowledgeDocument(ctx, d.ID)
		if errDel != nil {
			log.Printf("[Microsoft365Tombstone] knowledge=%s doc=%s delete err=%v", k.ID, d.ID, errDel)
			continue
		}
		if sk.Valid && sk.String != "" && storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, sk.String)
		}
		log.Printf("[Microsoft365Tombstone] knowledge=%q id=%s removed doc=%q uri=%s", k.Name, k.ID, d.FileName, uri)
		res.Tombstoned++
	}
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	return res, nil
}

func isFreshMicrosoft365SyncStart(args SyncMicrosoft365JobArgs) bool {
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	return phase == "list" && args.NextLink == "" && args.EnqueuedTotal == 0 && args.CurrentFolder == "" && len(args.FolderQueue) == 0
}

func contentTypeForMicrosoft365Item(meta Microsoft365DriveItem) string {
	if mt := strings.TrimSpace(meta.Mime); mt != "" {
		return mt
	}
	return resolveContentType("", meta.Name, nil)
}

// LoadDocumentBytesFromMicrosoft365 downloads file content during ingest.
func LoadDocumentBytesFromMicrosoft365(
	ctx context.Context,
	doc db.GratiaKnowledgeDocument,
	itemID string,
) ([]byte, string, error) {
	q := db.New(db.Pool)
	k, err := q.GetKnowledgeByID(ctx, doc.KnowledgeID)
	if err != nil {
		return nil, "", err
	}
	conn, err := ResolveMicrosoft365Connection(ctx, q, k)
	if err != nil {
		return nil, "", err
	}
	client := NewMicrosoft365Client(conn)
	driveID := strings.TrimSpace(pgText(k.Microsoft365DriveID))
	if driveID == "" {
		siteID := strings.TrimSpace(pgText(k.Microsoft365SiteID))
		if siteID == "" {
			siteID, err = client.ResolveSite(ctx)
			if err != nil {
				return nil, "", err
			}
		}
		driveID, err = client.ResolveDefaultDrive(ctx, siteID)
		if err != nil {
			return nil, "", err
		}
	}
	raw, ct, err := client.DownloadItemContent(ctx, driveID, itemID, knowledgeDownloadMaxBytes(ctx, q))
	if err != nil {
		return nil, "", err
	}
	if doc.StorageKey.Valid && doc.StorageKey.String != "" && storage.Default().Enabled() {
		_ = storage.Default().Put(ctx, doc.StorageKey.String, ct, raw)
	}
	if ct == "" {
		ct = resolveContentType("", doc.FileName, raw)
	}
	return raw, ct, nil
}

func isMicrosoft365BatchIngest(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) bool {
	if k.SourceType != "microsoft365" {
		return false
	}
	if IsKnowledgeIndexActive(k) && pgText(k.IndexLockOwner) == IndexOwnerMicrosoft365Sync {
		return true
	}
	n, err := q.CountPendingSyncJobsForKnowledge(ctx, k.ID)
	return err == nil && n > 0
}
