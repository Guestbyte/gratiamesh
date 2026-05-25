package knowledgesvc

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var syncableSuffixes = []string{".txt", ".md", ".markdown", ".pdf", ".json", ".html", ".htm", ".docx"}

// SyncS3Result summarizes an S3 prefix sync into a knowledge collection.
type SyncS3Result struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
	Errors   int `json:"errors"`
}

// SyncFromS3Prefix lists objects under the knowledge S3 config, stores copies, and reindexes.
func SyncFromS3Prefix(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, maxObjects int) (*SyncS3Result, error) {
	if !storage.Default().Enabled() {
		return nil, fmt.Errorf("object storage not configured")
	}
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return nil, err
	}
	if k.SourceType != "s3" {
		return nil, fmt.Errorf("knowledge source is not s3")
	}
	prefix := strings.TrimSpace(pgText(k.S3Prefix))
	if prefix == "" {
		return nil, fmt.Errorf("s3_prefix is required for s3 knowledge")
	}
	bucket := strings.TrimSpace(pgText(k.S3Bucket))

	objs, err := storage.ListPrefix(ctx, storage.Default(), bucket, prefix, int32(maxObjects))
	if err != nil {
		return nil, err
	}

	res := &SyncS3Result{}
	changed := false
	for _, obj := range objs {
		if !isSyncableKey(obj.Key) {
			res.Skipped++
			continue
		}
		sourceURI := "s3:" + obj.Key
		existing, findErr := q.GetKnowledgeDocumentBySourceURI(ctx, db.GetKnowledgeDocumentBySourceURIParams{
			KnowledgeID: knowledgeID,
			SourceURI:   pgtype.Text{String: sourceURI, Valid: true},
		})

		data, ct, err := storage.Default().Get(ctx, obj.Key)
		if err != nil {
			res.Errors++
			continue
		}
		if ct == "" {
			ct = guessContentType(filepath.Base(obj.Key))
		}
		text, err := extractText(ctx, ct, filepath.Base(obj.Key), data)
		if err != nil {
			res.Errors++
			continue
		}

		storeKey := storage.Key(storage.PrefixKnowledge, knowledgeID.String()+"/s3", filepath.Base(obj.Key))
		if err := storage.Default().Put(ctx, storeKey, ct, data); err != nil {
			res.Errors++
			continue
		}

		fileName := filepath.Base(obj.Key)
		if findErr != nil {
			_, err = q.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
				KnowledgeID:   knowledgeID,
				FileName:      fileName,
				ContentType:   pgtype.Text{String: ct, Valid: ct != ""},
				FileSize:      pgtype.Int8{Int64: int64(len(data)), Valid: true},
				StorageKey:    pgtype.Text{String: storeKey, Valid: true},
				ExtractedText: pgtype.Text{String: text, Valid: true},
				Status:        "pending",
				SourceURI:     pgtype.Text{String: sourceURI, Valid: true},
			})
			if err != nil {
				res.Errors++
				continue
			}
			changed = true
			res.Imported++
			continue
		}

		if existing.ExtractedText.Valid && existing.ExtractedText.String == text && existing.Status == "ready" {
			res.Skipped++
			continue
		}

		_, err = q.UpdateKnowledgeDocument(ctx, db.UpdateKnowledgeDocumentParams{
			ID:            existing.ID,
			FileName:      fileName,
			ContentType:   pgtype.Text{String: ct, Valid: ct != ""},
			FileSize:      pgtype.Int8{Int64: int64(len(data)), Valid: true},
			StorageKey:    pgtype.Text{String: storeKey, Valid: true},
			ExtractedText: pgtype.Text{String: text, Valid: true},
			Status:        "pending",
			LastError:     pgtype.Text{},
		})
		if err != nil {
			res.Errors++
			continue
		}
		changed = true
		res.Imported++
	}

	if changed {
		if err := ReindexKnowledge(ctx, q, knowledgeID); err != nil {
			return res, err
		}
	} else {
		_ = RefreshKnowledgeStatus(ctx, q, knowledgeID)
	}
	return res, nil
}

func isSyncableKey(key string) bool {
	kl := strings.ToLower(key)
	for _, suf := range syncableSuffixes {
		if strings.HasSuffix(kl, suf) {
			return true
		}
	}
	return false
}
