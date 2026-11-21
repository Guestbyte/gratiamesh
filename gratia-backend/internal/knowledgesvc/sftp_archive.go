package knowledgesvc

import (
	"context"
	"log"
	"sort"
	"time"

	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/storage"
)

// runSFTPArchive applies Seaweed retention for mirror-mode collections (delete oldest).
// ponytail: archive_action=prefix collapses to delete for now (no storage_key rewrite query).
func runSFTPArchive(ctx context.Context, q *db.Queries, k db.GratiaKnowledge, cfg *SFTPInlineConfig) (int, error) {
	if cfg == nil || cfg.BlobMode != SFTPBlobMirror {
		return 0, nil
	}
	if cfg.ArchiveAfterDays <= 0 && cfg.ArchiveMaxBytes <= 0 {
		return 0, nil
	}
	docs, err := q.ListKnowledgeDocuments(ctx, k.ID)
	if err != nil {
		return 0, err
	}
	type item struct {
		doc  db.GratiaKnowledgeDocument
		size int64
		at   time.Time
	}
	var items []item
	var total int64
	for _, d := range docs {
		if !(d.StorageKey.Valid && d.StorageKey.String != "") {
			continue
		}
		sz := int64(0)
		if d.FileSize.Valid {
			sz = d.FileSize.Int64
		}
		at := time.Time{}
		if d.CreatedAt.Valid {
			at = d.CreatedAt.Time
		}
		items = append(items, item{doc: d, size: sz, at: at})
		total += sz
	}

	cutAge := time.Time{}
	if cfg.ArchiveAfterDays > 0 {
		cutAge = time.Now().UTC().Add(-time.Duration(cfg.ArchiveAfterDays) * 24 * time.Hour)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].at.Before(items[j].at)
	})

	deleted := 0
	for _, it := range items {
		byAge := !cutAge.IsZero() && !it.at.IsZero() && it.at.Before(cutAge)
		bySize := cfg.ArchiveMaxBytes > 0 && total > cfg.ArchiveMaxBytes
		if !byAge && !bySize {
			continue
		}
		_ = q.CancelPendingIngestJobsForDocument(ctx, it.doc.ID)
		sk, errDel := q.DeleteKnowledgeDocument(ctx, it.doc.ID)
		if errDel != nil {
			log.Printf("[sftp archive] knowledge=%s doc=%s: %v", k.ID, it.doc.ID, errDel)
			continue
		}
		if sk.Valid && sk.String != "" && storage.Default().Enabled() {
			_ = storage.Default().Delete(ctx, sk.String)
		}
		deleted++
		total -= it.size
		metrics.AddSFTPArchive(1)
	}
	_ = RefreshKnowledgeStatus(ctx, q, k.ID)
	return deleted, nil
}
