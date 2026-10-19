package knowledgesvc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/appsettings"
	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const jobKindSyncKnowledgeWeb = "SyncKnowledgeWebJob"

// SyncWebJobArgs is stored on background_jobs for sync_knowledge_web.
type SyncWebJobArgs struct {
	KnowledgeID   uuid.UUID         `json:"knowledge_id"`
	EnqueuedTotal int               `json:"enqueued_total"`
	Phase         string            `json:"phase,omitempty"`
	Trigger       string            `json:"trigger,omitempty"`
	SeenURLs      []string          `json:"seen_urls,omitempty"`
	Frontier      []webFrontierItem `json:"frontier,omitempty"`
	PagesFetched  int               `json:"pages_fetched,omitempty"`
}

// SyncWebResult summarizes a web crawl run (API + job).
type SyncWebResult struct {
	Imported         int    `json:"imported"`
	Skipped          int    `json:"skipped"`
	Errors           int    `json:"errors"`
	Enqueued         int    `json:"enqueued"`
	SkippedOverLimit int    `json:"skipped_over_limit"`
	Tombstoned       int    `json:"tombstoned"`
	Requeued         bool   `json:"requeued,omitempty"`
	Phase            string `json:"phase,omitempty"`
	PagesFetched     int    `json:"pages_fetched,omitempty"`
	FrontierSize     int    `json:"frontier_size,omitempty"`
	EnqueuedTotal    int    `json:"enqueued_total,omitempty"`
	PendingIngest    int64  `json:"pending_ingest,omitempty"`
}

func syncWebResultFromArgs(ctx context.Context, q *db.Queries, args SyncWebJobArgs, res *SyncWebResult) *SyncWebResult {
	if res == nil {
		res = &SyncWebResult{}
	}
	res.Phase = strings.TrimSpace(args.Phase)
	if res.Phase == "" {
		res.Phase = "list"
	}
	res.PagesFetched = args.PagesFetched
	res.FrontierSize = len(args.Frontier)
	res.EnqueuedTotal = args.EnqueuedTotal
	if q != nil && args.KnowledgeID != uuid.Nil {
		if n, err := q.CountPendingIngestJobsForKnowledge(ctx, args.KnowledgeID); err == nil {
			res.PendingIngest = n
		}
	}
	return res
}

func logSyncWeb(knowledgeID uuid.UUID, format string, args ...any) {
	log.Printf("[SyncKnowledgeWeb] knowledge_id=%s "+format, append([]any{knowledgeID}, args...)...)
}

// RunKnowledgeWebSync executes one slice of web crawl work.
func RunKnowledgeWebSync(ctx context.Context, q *db.Queries, args SyncWebJobArgs) (*SyncWebResult, bool, error) {
	batchStart := time.Now()
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	logSyncWeb(args.KnowledgeID, "start phase=%s pages_fetched=%d frontier=%d enqueued_total=%d",
		phase, args.PagesFetched, len(args.Frontier), args.EnqueuedTotal)

	if n, err := q.CancelExtraPendingSyncJobsForKnowledge(ctx, db.CancelExtraPendingSyncJobsForKnowledgeParams{
		Kind:  jobKindSyncKnowledgeWeb,
		Kid:   args.KnowledgeID,
		Phase: phase,
	}); err == nil && n > 0 {
		logSyncWeb(args.KnowledgeID, "cancelled %d duplicate pending sync jobs (phase=%s)", n, phase)
	}

	ReconcileAllStaleIndexes(ctx, q)
	ReconcileStaleKnowledgeIndex(ctx, q, args.KnowledgeID)
	k, err := q.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return nil, false, err
	}
	if k.SourceType != "web" {
		return nil, false, fmt.Errorf("knowledge source is not web")
	}

	if shouldAbortStaleManualWebSync(k, args) {
		logSyncWeb(args.KnowledgeID, "abort stale job (manual schedule, no active web_sync index)")
		return syncWebResultFromArgs(ctx, q, args, &SyncWebResult{}), false, nil
	}

	limits, err := appsettings.ResolveS3SyncLimits(ctx, q)
	if err != nil {
		limits = appsettings.S3SyncLimits{MaxEnqueue: 5000, EnqueueBatch: 20, MaxPending: 500}
	}

	pending, err := q.CountPendingBackgroundJobsByKind(ctx, jobKindIngestKnowledgeDocument)
	if err == nil && pending >= limits.MaxPending {
		logSyncWeb(args.KnowledgeID, "backoff: global ingest queue full pending=%d max_pending=%d (retry in 30s)",
			pending, limits.MaxPending)
		UpdateIndexRunProgress(ctx, q, args.KnowledgeID, map[string]any{
			"phase":              phase,
			"waiting_for_ingest": pending,
			"reason":             "ingest_queue_full",
		})
		_ = enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeWeb, args.KnowledgeID, phase, args, 3, time.Now().Add(30*time.Second))
		return syncWebResultFromArgs(ctx, q, args, &SyncWebResult{Requeued: true}), true, nil
	}

	if phase == "finalize" {
		logSyncWeb(args.KnowledgeID, "finalize slice")
		res, more, err := finalizeKnowledgeIndexRun(ctx, q, k, IndexOwnerWebSync)
		if err != nil {
			return nil, false, err
		}
		out := syncWebResultFromArgs(ctx, q, args, &SyncWebResult{
			Enqueued:   res.Enqueued,
			Tombstoned: res.Tombstoned,
			Imported:   res.Imported,
			Skipped:    res.Skipped,
			Errors:     res.Errors,
			Requeued:   res.Requeued,
		})
		out.Phase = "finalize"
		logSyncWeb(args.KnowledgeID, "finalize done requeued=%v elapsed=%s", res.Requeued, time.Since(batchStart).Round(time.Millisecond))
		return out, more, nil
	}

	if IsFreshWebSyncStart(args) {
		trigger := strings.TrimSpace(args.Trigger)
		if trigger == "" {
			trigger = IndexTriggerWebSync
		}
		lockOwner := pgText(k.IndexLockOwner)
		if lockOwner == IndexOwnerWebSync && IsKnowledgeIndexActive(k) {
			logSyncWeb(args.KnowledgeID, "resume crawl under existing web_sync index lock")
			UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
				"phase":         "list",
				"reason":        "resuming_crawl",
				"pages_fetched": args.PagesFetched,
				"frontier_size": len(args.Frontier),
			})
		} else {
			ok, err := BeginIndexRun(ctx, q, k.ID, IndexOwnerWebSync, trigger)
			if err != nil {
				return nil, false, err
			}
			if !ok {
				logSyncWeb(args.KnowledgeID, "index lock busy owner=%q, retry in 60s", lockOwner)
				UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
					"phase":      "list",
					"reason":     "index_lock_busy",
					"lock_owner": lockOwner,
				})
				_ = enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeWeb, k.ID, "list", args, 3, time.Now().Add(60*time.Second))
				return syncWebResultFromArgs(ctx, q, args, &SyncWebResult{Requeued: true}), true, nil
			}
			logSyncWeb(args.KnowledgeID, "index run started trigger=%s", trigger)
			args.SeenURLs = nil
			args.Frontier = nil
			args.PagesFetched = 0
			args.EnqueuedTotal = 0
		}
	}

	openedWeb, err := openInline(k.WebInlineConfig, k.WebInlineSecretEnc)
	if err != nil {
		return nil, false, err
	}
	cfg, err := WebConfigFromKnowledge(openedWeb)
	if err != nil {
		return nil, false, err
	}

	if phase == "tombstone" {
		logSyncWeb(args.KnowledgeID, "tombstone slice seen_urls=%d", len(args.SeenURLs))
		res, err := runWebTombstone(ctx, q, k, args.SeenURLs, args)
		if err != nil {
			return res, false, err
		}
		UpdateIndexRunProgress(ctx, q, k.ID, map[string]any{
			"phase":      "tombstone",
			"tombstoned": res.Tombstoned,
		})
		args.Phase = "finalize"
		_ = enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeWeb, k.ID, "finalize", args, 3, time.Time{})
		res.Requeued = true
		logSyncWeb(args.KnowledgeID, "tombstone done removed=%d → finalize", res.Tombstoned)
		return syncWebResultFromArgs(ctx, q, args, res), true, nil
	}

	if limits.MaxEnqueue > 0 && args.EnqueuedTotal >= limits.MaxEnqueue {
		args.Phase = "tombstone"
		_ = enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeWeb, k.ID, "tombstone", args, 3, time.Time{})
		return &SyncWebResult{SkippedOverLimit: 1, Requeued: true}, true, nil
	}

	batch := limits.EnqueueBatch
	if batch <= 0 {
		batch = 20
	}
	if batch > 50 {
		batch = 50
	}

	if len(args.Frontier) == 0 && args.PagesFetched == 0 {
		sitemapURLs, _ := discoverSitemapURLs(ctx, cfg)
		args.Frontier = expandWebFrontierFeeds(ctx, &cfg, buildInitialFrontier(cfg, sitemapURLs), newRobotsCache())
		logSyncWeb(args.KnowledgeID, "frontier seeded count=%d max_depth=%d max_pages=%d rate_rps=%.2f batch=%d",
			len(args.Frontier), cfg.MaxDepth, cfg.MaxPages, cfg.RateLimitRPS, batch)
	}

	res := &SyncWebResult{}
	enqueued := 0
	seen := append([]string(nil), args.SeenURLs...)
	visited := make(map[string]struct{}, len(seen))
	for _, u := range seen {
		visited[u] = struct{}{}
	}
	robots := newRobotsCache()
	rateDelay := time.Duration(0)
	if cfg.RateLimitRPS > 0 {
		rateDelay = time.Duration(float64(time.Second) / cfg.RateLimitRPS)
	}

	processed := 0
	for len(args.Frontier) > 0 && processed < batch {
		if cfg.MaxPages > 0 && args.PagesFetched >= cfg.MaxPages {
			break
		}
		item := args.Frontier[0]
		args.Frontier = args.Frontier[1:]
		if _, ok := visited[item.URL]; ok {
			continue
		}
		visited[item.URL] = struct{}{}
		processed++

		if rateDelay > 0 {
			select {
			case <-ctx.Done():
				return nil, false, ctx.Err()
			case <-time.After(rateDelay):
			}
		}

		page, err := fetchWebPageFn(ctx, cfg, item.URL, robots)
		if err != nil {
			if feedLinks, feedErr := discoverFeedEntryURLs(ctx, &cfg, item.URL, robots); feedErr == nil {
				for _, link := range feedLinks {
					if item.Depth >= cfg.MaxDepth {
						break
					}
					if _, ok := visited[link]; ok {
						continue
					}
					args.Frontier = append(args.Frontier, webFrontierItem{URL: link, Depth: item.Depth + 1})
				}
				logSyncWeb(args.KnowledgeID, "expanded feed %s → %d links", item.URL, len(feedLinks))
				continue
			}
			res.Skipped++
			continue
		}
		args.PagesFetched++
		sourceURI := SourceURIForWeb(page.FinalURL)
		seen = append(seen, page.FinalURL)
		fileName := fileNameFromWebURL(page.FinalURL)
		storeKey := storage.Key(storage.PrefixKnowledge, k.ID.String()+"/web", fileName)

		if storage.Default().Enabled() {
			_ = storage.Default().Put(ctx, storeKey, page.ContentType, page.Body)
		}

		doc, findErr := q.GetKnowledgeDocumentBySourceURI(ctx, db.GetKnowledgeDocumentBySourceURIParams{
			KnowledgeID: k.ID,
			SourceURI:   pgtype.Text{String: sourceURI, Valid: true},
		})
		needsIngest := true
		if findErr != nil {
			doc, err = q.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
				KnowledgeID:   k.ID,
				FileName:      fileName,
				ContentType:   pgtype.Text{String: page.ContentType, Valid: true},
				FileSize:      pgtype.Int8{Int64: int64(len(page.Body)), Valid: true},
				StorageKey:    pgtype.Text{String: storeKey, Valid: true},
				ExtractedText: pgtype.Text{},
				Status:        "pending",
				SourceURI:     pgtype.Text{String: sourceURI, Valid: true},
			})
			if err != nil {
				res.Errors++
				appendWebFrontierLinks(&args, cfg, item, page, visited)
				continue
			}
		} else {
			if webDocumentUnchanged(ctx, doc, page.Body) {
				res.Skipped++
				needsIngest = false
			} else {
				_ = q.CancelPendingIngestJobsForDocument(ctx, doc.ID)
				persistKey := storeKey
				if doc.StorageKey.Valid && doc.StorageKey.String != "" {
					persistKey = doc.StorageKey.String
				}
				if storage.Default().Enabled() {
					_ = storage.Default().Put(ctx, persistKey, page.ContentType, page.Body)
				}
				_, _ = q.UpdateKnowledgeDocument(ctx, db.UpdateKnowledgeDocumentParams{
					ID:            doc.ID,
					FileName:      fileName,
					ContentType:   pgtype.Text{String: page.ContentType, Valid: true},
					FileSize:      pgtype.Int8{Int64: int64(len(page.Body)), Valid: true},
					StorageKey:    pgtype.Text{String: persistKey, Valid: true},
					ExtractedText: pgtype.Text{},
					Status:        "pending",
					LastError:     pgtype.Text{},
				})
			}
		}

		if needsIngest {
			if limits.MaxEnqueue > 0 && args.EnqueuedTotal+enqueued >= limits.MaxEnqueue {
				res.SkippedOverLimit++
			} else if err := enqueueBackgroundJob(ctx, q, jobKindIngestKnowledgeDocument, map[string]uuid.UUID{
				"document_id": doc.ID,
			}, ingestJobMaxAttempts, time.Time{}); err != nil {
				res.Errors++
			} else {
				enqueued++
				res.Enqueued++
				res.Imported++
			}
		}

		appendWebFrontierLinks(&args, cfg, item, page, visited)
	}

	args.EnqueuedTotal += enqueued
	args.SeenURLs = seen
	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	_ = q.UpdateKnowledgeWebCrawlState(ctx, db.UpdateKnowledgeWebCrawlStateParams{
		ID:             k.ID,
		WebLastCrawlAt: now,
		WebPageCount:   int32(len(seen)),
	})

	pendingIngest, _ := q.CountPendingIngestJobsForKnowledge(ctx, k.ID)
	progress := map[string]any{
		"phase":           "list",
		"enqueued":        enqueued,
		"enqueued_total":  args.EnqueuedTotal,
		"pages_fetched":   args.PagesFetched,
		"frontier_size":   len(args.Frontier),
		"batch_processed": processed,
		"skipped":         res.Skipped,
		"errors":          res.Errors,
	}
	if pendingIngest > 0 {
		progress["waiting_for_ingest"] = pendingIngest
	}
	UpdateIndexRunProgress(ctx, q, k.ID, progress)

	moreWork := len(args.Frontier) > 0 && (cfg.MaxPages <= 0 || args.PagesFetched < cfg.MaxPages)
	if moreWork {
		progress["has_more"] = true
		logSyncWeb(args.KnowledgeID,
			"list batch done processed=%d enqueued=%d skipped=%d errors=%d pages_fetched=%d frontier=%d pending_ingest=%d elapsed=%s → requeue list",
			processed, enqueued, res.Skipped, res.Errors, args.PagesFetched, len(args.Frontier), pendingIngest, time.Since(batchStart).Round(time.Millisecond))
		_ = enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeWeb, k.ID, "list", args, 3, time.Time{})
		res.Requeued = true
		return syncWebResultFromArgs(ctx, q, args, res), true, nil
	}

	args.Phase = "tombstone"
	logSyncWeb(args.KnowledgeID,
		"list crawl complete pages_fetched=%d seen=%d → tombstone",
		args.PagesFetched, len(seen))
	_ = enqueueBackgroundJobIfNoPendingPhase(ctx, q, jobKindSyncKnowledgeWeb, k.ID, "tombstone", args, 3, time.Time{})
	res.Requeued = true
	return syncWebResultFromArgs(ctx, q, args, res), true, nil
}

// appendWebFrontierLinks enqueues same-host links for the next crawl batch.
// Must run even when ingest is skipped (unchanged page), or resync never expands.
func appendWebFrontierLinks(args *SyncWebJobArgs, cfg WebCrawlConfig, item webFrontierItem, page *webFetchResult, visited map[string]struct{}) {
	if item.Depth >= cfg.MaxDepth || page == nil {
		return
	}
	for _, link := range page.Links {
		if _, ok := visited[link]; ok {
			continue
		}
		if cfg.MaxPages > 0 && args.PagesFetched+len(args.Frontier) >= cfg.MaxPages {
			break
		}
		args.Frontier = append(args.Frontier, webFrontierItem{URL: link, Depth: item.Depth + 1})
	}
}

func runWebTombstone(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, seen []string, crawlArgs SyncWebJobArgs) (*SyncWebResult, error) {
	res := &SyncWebResult{}
	if skip, err := shouldSkipWebTombstone(ctx, q, k, seen, crawlArgs); err != nil {
		return res, err
	} else if skip {
		log.Printf("[WebTombstone] knowledge=%q id=%s skipped: partial crawl (seen=%d pages_fetched=%d frontier=%d)",
			k.Name, k.ID, len(seen), crawlArgs.PagesFetched, len(crawlArgs.Frontier))
		return res, nil
	}
	present := make(map[string]struct{}, len(seen))
	for _, u := range seen {
		if u != "" {
			present[u] = struct{}{}
		}
	}
	docs, err := q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		return res, err
	}
	for _, d := range docs {
		uri := strings.TrimSpace(pgText(d.SourceURI))
		if !strings.HasPrefix(uri, "web:") {
			continue
		}
		pageURL := webURLFromSourceURI(uri)
		if _, ok := present[pageURL]; ok || pageURL == "" {
			continue
		}
		_ = q.CancelPendingIngestJobsForDocument(ctx, d.ID)
		sk, errDel := q.DeleteKnowledgeDocument(ctx, d.ID)
		if errDel != nil {
			log.Printf("[WebTombstone] knowledge=%s doc=%s delete err=%v", k.ID, d.ID, errDel)
			continue
		}
		if sk.Valid && sk.String != "" && storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, sk.String)
		}
		log.Printf("[WebTombstone] knowledge=%q id=%s removed doc=%q uri=%s", k.Name, k.ID, d.FileName, uri)
		res.Tombstoned++
	}
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	return res, nil
}

// shouldSkipWebTombstone avoids deleting documents when a resync only revisited
// the seed page (unchanged HTML skipped link discovery before the fix, or a
// stuck crawl) and seen_urls no longer reflects the full site.
func shouldSkipWebTombstone(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, seen []string, crawlArgs SyncWebJobArgs) (bool, error) {
	if len(seen) > 1 {
		return false, nil
	}
	if crawlArgs.PagesFetched > 1 {
		return false, nil
	}
	if len(crawlArgs.Frontier) > 0 {
		return false, nil
	}
	n, err := q.CountKnowledgeDocuments(ctx, k.ID)
	if err != nil {
		return false, err
	}
	return n > 1, nil
}

// shouldAbortStaleManualWebSync drops queued chain steps left after a stop/reset.
// Manual collections only run while web_sync holds the index lock (active crawl).
// A fresh list-phase job (user clicked "Crawl website") must not be aborted.
func shouldAbortStaleManualWebSync(k db.GratiaKnowledge, args SyncWebJobArgs) bool {
	if !IsManualSyncSchedule(pgText(k.SyncSchedule)) {
		return false
	}
	if IsFreshWebSyncStart(args) {
		return false
	}
	owner := pgText(k.IndexLockOwner)
	if !IsKnowledgeIndexActive(k) {
		return true
	}
	return owner != IndexOwnerWebSync
}

func IsFreshWebSyncStart(args SyncWebJobArgs) bool {
	phase := strings.TrimSpace(args.Phase)
	if phase == "" {
		phase = "list"
	}
	return phase == "list" && args.EnqueuedTotal == 0 && args.PagesFetched == 0 && len(args.Frontier) == 0
}

// EnqueueKnowledgeWebSync schedules a full crawl for a web collection.
func EnqueueKnowledgeWebSync(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) error {
	if strings.TrimSpace(trigger) == "" {
		trigger = IndexTriggerWebSync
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
	args := SyncWebJobArgs{
		KnowledgeID: knowledgeID,
		Phase:       "list",
		Trigger:     trigger,
	}
	_, _ = q.CancelExtraPendingSyncJobsForKnowledge(ctx, db.CancelExtraPendingSyncJobsForKnowledgeParams{
		Kind:  jobKindSyncKnowledgeWeb,
		Kid:   knowledgeID,
		Phase: "list",
	})
	return finishEnqueueSync(ctx, knowledgeID, trigger, "web", enqueueBackgroundJob(ctx, q, jobKindSyncKnowledgeWeb, args, 3, time.Time{}))
}

func webDocumentUnchanged(ctx context.Context, doc db.GratiaKnowledgeDocument, body []byte) bool {
	if doc.Status != "ready" {
		return false
	}
	newHash := sha256.Sum256(body)
	if storage.Default().Enabled() && doc.StorageKey.Valid && doc.StorageKey.String != "" {
		stored, _, err := storage.Default().Get(ctx, doc.StorageKey.String)
		if err == nil && len(stored) > 0 {
			storedHash := sha256.Sum256(stored)
			return bytes.Equal(storedHash[:], newHash[:])
		}
	}
	if doc.FileSize.Valid && doc.FileSize.Int64 == int64(len(body)) {
		return true
	}
	return false
}

func isWebBatchIngest(ctx context.Context, q *db.Queries, k db.GratiaKnowledge) bool {
	if k.SourceType != "web" {
		return false
	}
	if IsKnowledgeIndexActive(k) && pgText(k.IndexLockOwner) == IndexOwnerWebSync {
		return true
	}
	n, err := q.CountPendingSyncJobsForKnowledge(ctx, k.ID)
	return err == nil && n > 0
}
