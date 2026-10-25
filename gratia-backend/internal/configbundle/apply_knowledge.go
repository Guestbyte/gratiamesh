package configbundle

import (
	"context"
	"fmt"
	"gratia/internal/datasources"
	"gratia/internal/db"
	"gratia/internal/slugutil"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func applyKnowledge(ctx context.Context, q *db.Queries, defs []KnowledgeDef, mode SecretsMode) error {
	for _, d := range defs {
		var emb uuid.NullUUID
		if d.EmbeddingLLM != "" {
			if llm, err := q.GetLLMByName(ctx, d.EmbeddingLLM); err == nil {
				emb = uuid.NullUUID{UUID: llm.ID, Valid: true}
			}
		}
		var dsID uuid.NullUUID
		if d.DatasourceName != "" {
			if row, ok, err := resolveDatasource(ctx, q, d.DatasourceName, d.DatasourceName); err == nil && ok {
				dsID = uuid.NullUUID{UUID: row.ID, Valid: true}
			}
		}
		s3cfg := mapJSON(d.S3InlineConfig)
		drive := mapJSON(d.DriveInlineConfig)
		git := mapJSON(d.GitInlineConfig)
		web := mapJSON(d.WebInlineConfig)
		m365 := mapJSON(d.Microsoft365InlineConfig)
		existing, found, err := resolveKnowledge(ctx, q, d.Slug, d.Name)
		if err != nil {
			return err
		}
		if !found {
			slug := strings.TrimSpace(d.Slug)
			if slug == "" {
				slug = slugutil.FromName(d.Name, "knowledge")
			} else {
				slug = slugutil.Normalize(slug, "knowledge")
			}
			_, err = q.CreateKnowledgeCollection(ctx, db.CreateKnowledgeCollectionParams{
				Name: d.Name, Slug: slug, Description: textOrNull(d.Description), SourceType: d.SourceType,
				S3Prefix: textOrNull(d.S3Prefix), S3Bucket: textOrNull(d.S3Bucket),
				EmbeddingLLMID: emb, S3ConnectionMode: textOrNull(d.S3ConnectionMode),
				DatasourceID: dsID, S3InlineConfig: s3cfg, SyncSchedule: textOrNull(d.SyncSchedule),
				DriveConnectionMode: textOrNull(d.DriveConnectionMode), DriveInlineConfig: drive,
				DriveFolderID: textOrNull(d.DriveFolderID), GitConnectionMode: textOrNull(d.GitConnectionMode),
				GitInlineConfig: git, GitPathPrefix: textOrNull(d.GitPathPrefix), GitBranch: textOrNull(d.GitBranch),
				WebInlineConfig: web, Microsoft365ConnectionMode: textOrNull(d.Microsoft365ConnectionMode),
				Microsoft365InlineConfig: m365, Microsoft365FolderPath: textOrNull(d.Microsoft365FolderPath),
				Microsoft365FilePattern: d.Microsoft365FilePattern, Microsoft365Recursive: d.Microsoft365Recursive,
				ExtractionMode: d.ExtractionMode, DiscoveryProfile: d.DiscoveryProfile,
			})
			if err != nil {
				return fmt.Errorf("create knowledge %s: %w", d.Name, err)
			}
			continue
		}
		if mode == SecretsOmit {
			s3cfg, _ = datasources.MergeSecrets(s3cfg, existing.S3InlineConfig)
			drive, _ = datasources.MergeSecrets(drive, existing.DriveInlineConfig)
			git, _ = datasources.MergeSecrets(git, existing.GitInlineConfig)
			web, _ = datasources.MergeSecrets(web, existing.WebInlineConfig)
			m365, _ = datasources.MergeSecrets(m365, existing.Microsoft365InlineConfig)
		}
		slugArg := pgtype.Text{}
		if s := strings.TrimSpace(d.Slug); s != "" {
			slugArg = pgtype.Text{String: slugutil.Normalize(s, "knowledge"), Valid: true}
		}
		_, err = q.UpdateKnowledgeCollection(ctx, db.UpdateKnowledgeCollectionParams{
			ID: existing.ID, Name: d.Name, Slug: slugArg, Description: textOrNull(d.Description), SourceType: d.SourceType,
			S3Prefix: textOrNull(d.S3Prefix), S3Bucket: textOrNull(d.S3Bucket), EmbeddingLLMID: emb,
			S3InlineConfig: s3cfg, DriveInlineConfig: drive, DriveFolderID: textOrNull(d.DriveFolderID),
			GitInlineConfig: git, GitPathPrefix: textOrNull(d.GitPathPrefix), GitBranch: textOrNull(d.GitBranch),
			WebInlineConfig: web, Microsoft365InlineConfig: m365,
			Microsoft365FolderPath:  textOrNull(d.Microsoft365FolderPath),
			Microsoft365FilePattern: textOrNull(d.Microsoft365FilePattern),
			Microsoft365Recursive:   pgtype.Bool{Bool: d.Microsoft365Recursive, Valid: true},
			ExtractionMode:          textOrNull(d.ExtractionMode), ExtractionOcrMode: textOrNull(d.ExtractionOcrMode),
			DiscoveryProfile: textOrNull(d.DiscoveryProfile),
		})
		if err != nil {
			return fmt.Errorf("update knowledge %s: %w", d.Name, err)
		}
	}
	return nil
}

func resolveKnowledge(ctx context.Context, q *db.Queries, slug, name string) (db.GratiaKnowledge, bool, error) {
	if s := strings.TrimSpace(slug); s != "" {
		row, err := q.GetKnowledgeBySlug(ctx, s)
		if err == nil {
			return row, true, nil
		}
		if err != pgx.ErrNoRows {
			return db.GratiaKnowledge{}, false, err
		}
	}
	row, n, err := firstKnowledgeByName(ctx, q, name)
	if err != nil {
		return db.GratiaKnowledge{}, false, err
	}
	return row, n > 0, nil
}

func firstKnowledgeByName(ctx context.Context, q *db.Queries, name string) (db.GratiaKnowledge, int, error) {
	n := 0
	var first db.GratiaKnowledge
	offset := int32(0)
	for {
		rows, err := q.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: 500, Offset: offset})
		if err != nil {
			return db.GratiaKnowledge{}, 0, err
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			if r.Name == name {
				if n == 0 {
					first = r
				}
				n++
			}
		}
		if int32(len(rows)) < 500 {
			break
		}
		offset += 500
	}
	return first, n, nil
}
