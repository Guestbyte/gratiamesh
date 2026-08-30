package knowledgesvc

import (
	"context"
	"fmt"
	"log"
	"os"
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

const jobKindSyncKnowledgeGit = "SyncKnowledgeGitJob"

// SyncGitJobArgs is stored on background_jobs for sync_knowledge_git.
type SyncGitJobArgs struct {
	KnowledgeID       uuid.UUID `json:"knowledge_id"`
	FileOffset        int       `json:"file_offset,omitempty"`
	EnqueuedTotal     int       `json:"enqueued_total"`
	OCRImagesEnqueued int       `json:"ocr_images_enqueued,omitempty"`
	Phase             string    `json:"phase,omitempty"`
	Trigger           string    `json:"trigger,omitempty"`
	SeenPaths         []string  `json:"seen_paths,omitempty"`
	CloneDir          string    `json:"clone_dir,omitempty"`
	CommitSHA         string    `json:"commit_sha,omitempty"`
}

// SyncGitResult summarizes a sync run (API + job).
type SyncGitResult struct {
	Imported         int  `json:"imported"`
	Skipped          int  `json:"skipped"`
	Errors           int  `json:"errors"`
	Enqueued         int  `json:"enqueued"`
	SkippedOverLimit int  `json:"skipped_over_limit"`
	Tombstoned       int  `json:"tombstoned"`
	Requeued         bool `json:"requeued,omitempty"`
}

// RunKnowledgeGitSync executes one slice of Git sync work.
func RunKnowledgeGitSync(ctx context.Context, q *db.Queries, args SyncGitJobArgs) (*SyncGitResult, bool, error) {
	ReconcileAllStaleIndexes(ctx, q)
	ReconcileStaleKnowledgeIndex(ctx, q, args.KnowledgeID)
	k, err := q.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return nil, false, err
	}
	if k.SourceType != "git" {
		return nil, false, fmt.Errorf("knowledge source is not git")
	}

	limits, err := appsettings.ResolveS3SyncLimits(ctx, q)
	if err != nil {
		limits = appsettings.S3SyncLimits{MaxEnqueue: 5000, EnqueueBatch: 100, MaxPending: 500}
	}

	pending, err := q.CountPendingBackgroundJobsByKind(ctx, jobKindIngestKnowledgeDocument)
	if err == nil && pending >= limits.MaxPending {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeGit, args, 3, time.Now().Add(30*time.Second))
		return &SyncGitResult{Requeued: true}, true, nil
	}

	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}

	if phase == "finalize" {
		if _, err := runGitTombstone(ctx, q, k, args.SeenPaths); err != nil {
			return nil, false, err
		}
		res, more, err := finalizeKnowledgeIndexRun(ctx, q, k, IndexOwnerGitSync)
		if err != nil {
			return nil, false, err
		}
		return &SyncGitResult{
			Enqueued:   res.Enqueued,
			Tombstoned: res.Tombstoned,
			Imported:   res.Imported,
			Skipped:    res.Skipped,
			Errors:     res.Errors,
			Requeued:   res.Requeued,
		}, more, nil
	}

	if IsFreshGitSyncStart(args) {
		trigger := strings.TrimSpace(args.Trigger)
		if trigger == "" {
			trigger = IndexTriggerGitSync
		}
		ok, err := BeginIndexRun(ctx, q, k.ID, IndexOwnerGitSync, trigger)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeGit, args, 3, time.Now().Add(60*time.Second))
			return &SyncGitResult{Requeued: true}, true, nil
		}
		args.SeenPaths = nil
		args.FileOffset = 0
		args.CloneDir = ""
		args.CommitSHA = ""
	}

	if phase == "tombstone" {
		cleanupGitCloneDir(args.CloneDir)
		args.CloneDir = ""
		res, err := runGitTombstone(ctx, q, k, args.SeenPaths)
		if err != nil {
			return res, false, err
		}
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
			"phase":      "tombstone",
			"tombstoned": res.Tombstoned,
		})
		args.Phase = "finalize"
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeGit, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	if limits.MaxEnqueue > 0 && args.EnqueuedTotal >= limits.MaxEnqueue {
		cleanupGitCloneDir(args.CloneDir)
		args.CloneDir = ""
		args.Phase = "tombstone"
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeGit, args, 3, time.Time{})
		return &SyncGitResult{SkippedOverLimit: 1, Requeued: true}, true, nil
	}

	conn, err := ResolveGitConnection(ctx, q, k)
	if err != nil {
		return nil, false, err
	}

	cloneDir := strings.TrimSpace(args.CloneDir)
	if cloneDir == "" {
		cloneDir, err = os.MkdirTemp("", "gratia-git-sync-*")
		if err != nil {
			return nil, false, err
		}
		sha, err := CloneGitRepo(ctx, conn.Config, conn.Branch, cloneDir)
		if err != nil {
			cleanupGitCloneDir(cloneDir)
			return nil, false, err
		}
		args.CloneDir = cloneDir
		args.CommitSHA = sha
		_ = q.UpdateKnowledgeGitLastCommit(ctx, db.UpdateKnowledgeGitLastCommitParams{
			ID:                k.ID,
			GitLastCommitSha: pgtype.Text{String: sha, Valid: sha != ""},
		})
	}

	files, err := ListGitSyncableFiles(cloneDir, conn.PathPrefix)
	if err != nil {
		cleanupGitCloneDir(args.CloneDir)
		args.CloneDir = ""
		return nil, false, err
	}

	batch := limits.EnqueueBatch
	if batch <= 0 {
		batch = 50
	}
	if args.FileOffset > len(files) {
		args.FileOffset = len(files)
	}
	end := args.FileOffset + batch
	if end > len(files) {
		end = len(files)
	}

	res := &SyncGitResult{}
	enqueued := 0
	seen := append([]string(nil), args.SeenPaths...)
	ocrCfg := loadOCRConfigForSync(ctx, q)
	ocrCounter := &extraction.SyncOCRCounter{Enqueued: args.OCRImagesEnqueued}

	for _, ent := range files[args.FileOffset:end] {
		if limits.MaxEnqueue > 0 && args.EnqueuedTotal+enqueued >= limits.MaxEnqueue {
			res.SkippedOverLimit++
			continue
		}
		seen = append(seen, ent.RelPath)
		sourceURI := SourceURIForGitPath(conn, ent.RelPath)
		fileName := filepath.Base(ent.RelPath)
		storeKey := storage.Key(storage.PrefixKnowledge, k.ID.String()+"/git", fileName)

		raw, err := ReadGitFile(ent.AbsPath, 32*1024*1024)
		if err != nil {
			res.Errors++
			continue
		}
		ct := guessContentType(fileName)
		if storage.Default().Enabled() {
			_ = storage.Default().Put(ctx, storeKey, ct, raw)
		}

		doc, findErr := q.GetKnowledgeDocumentBySourceURI(ctx, db.GetKnowledgeDocumentBySourceURIParams{
			KnowledgeID: k.ID,
			SourceURI:   pgtype.Text{String: sourceURI, Valid: true},
		})
		if findErr != nil {
			doc, err = q.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
				KnowledgeID:   k.ID,
				FileName:      fileName,
				ContentType:   pgtype.Text{String: ct, Valid: true},
				FileSize:      pgtype.Int8{Int64: ent.Size, Valid: true},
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
	args.FileOffset = end
	args.SeenPaths = seen
	UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
		"phase":               "list",
		"enqueued":            enqueued,
		"enqueued_total":      args.EnqueuedTotal,
		"ocr_images_enqueued": args.OCRImagesEnqueued,
		"file_offset":         args.FileOffset,
		"total_files":         len(files),
		"commit_sha":          args.CommitSHA,
	})

	if args.FileOffset < len(files) {
		_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeGit, args, 3, time.Time{})
		res.Requeued = true
		return res, true, nil
	}

	cleanupGitCloneDir(args.CloneDir)
	args.CloneDir = ""
	args.Phase = "tombstone"
	_ = enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeGit, args, 3, time.Time{})
	res.Requeued = true
	return res, true, nil
}

func runGitTombstone(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, seen []string) (*SyncGitResult, error) {
	res := &SyncGitResult{}
	present := make(map[string]struct{}, len(seen))
	for _, p := range seen {
		if p != "" {
			present[p] = struct{}{}
		}
	}
	docs, err := q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		return res, err
	}
	for _, d := range docs {
		uri := strings.TrimSpace(pgText(d.SourceURI))
		if !strings.HasPrefix(uri, "git-datasource:") && !strings.HasPrefix(uri, "git-inline:") {
			continue
		}
		rel := gitPathFromURI(uri)
		if _, ok := present[rel]; ok || rel == "" {
			continue
		}
		_ = q.CancelPendingIngestJobsForDocument(ctx, d.ID)
		sk, errDel := q.DeleteKnowledgeDocument(ctx, d.ID)
		if errDel != nil {
			log.Printf("[GitTombstone] knowledge=%s doc=%s delete err=%v", k.ID, d.ID, errDel)
			continue
		}
		if sk.Valid && sk.String != "" && storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, sk.String)
		}
		log.Printf("[GitTombstone] knowledge=%q id=%s removed doc=%q uri=%s", k.Name, k.ID, d.FileName, uri)
		res.Tombstoned++
	}
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	return res, nil
}

func cleanupGitCloneDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	_ = os.RemoveAll(dir)
}

func IsFreshGitSyncStart(args SyncGitJobArgs) bool {
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	return phase == "list" && args.FileOffset == 0 && args.EnqueuedTotal == 0 && args.CloneDir == ""
}

// EnqueueKnowledgeGitSync schedules a full sync for a git collection.
func EnqueueKnowledgeGitSync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if strings.TrimSpace(trigger) == "" {
		trigger = IndexTriggerGitSync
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
	return finishEnqueueSync(ctx, knowledgeID, trigger, "git", enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeGit, SyncGitJobArgs{
		KnowledgeID: knowledgeID,
		Phase:       "list",
		Trigger:     trigger,
	}, 3, time.Time{}))
}

func isGitBatchIngest(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) bool {
	if k.SourceType != "git" {
		return false
	}
	if IsKnowledgeIndexActive(k) && pgText(k.IndexLockOwner) == IndexOwnerGitSync {
		return true
	}
	n, err := q.CountPendingSyncJobsForKnowledge(ctx, k.ID)
	return err == nil && n > 0
}
