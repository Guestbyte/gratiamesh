package handlers

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func patchAzureBlobKnowledgeConfig(
	ctx context.Context,
	q *db.Queries,
	current db.GratiaKnowledge,
	req UpdateKnowledgeRequest,
) (*db.GratiaKnowledge, error) {
	if len(req.AzureBlobInlineConfig) == 0 && req.AzureBlobConnectionMode == nil &&
		req.AzureBlobPrefix == nil && req.AzureBlobFilePattern == nil && req.DatasourceID == nil {
		return nil, nil
	}
	arg := db.UpdateKnowledgeAzureBlobConfigParams{ID: current.ID}
	if req.AzureBlobConnectionMode != nil {
		mode := strings.TrimSpace(*req.AzureBlobConnectionMode)
		if mode != "" {
			arg.AzureBlobConnectionMode = pgtype.Text{String: mode, Valid: true}
		}
	}
	if req.DatasourceID != nil {
		idStr := strings.TrimSpace(*req.DatasourceID)
		if idStr == "" {
			arg.DatasourceID = uuid.NullUUID{}
		} else {
			id, err := uuid.Parse(idStr)
			if err != nil {
				return nil, fmt.Errorf("invalid datasource_id")
			}
			arg.DatasourceID = uuid.NullUUID{UUID: id, Valid: true}
		}
	}
	if len(req.AzureBlobInlineConfig) > 0 {
		opened, err := knowledgesvc.OpenAzureBlobInlineConfig(current.AzureBlobInlineConfig, current.AzureBlobInlineSecretEnc)
		if err != nil {
			return nil, err
		}
		merged, err := knowledgesvc.MergeInlineAzureBlobConfig(opened, req.AzureBlobInlineConfig)
		if err != nil {
			return nil, fmt.Errorf("invalid azure_blob_inline_config")
		}
		if _, err := knowledgesvc.ParseAzureBlobInlineConfig(merged); err != nil {
			return nil, err
		}
		public, enc, err := knowledgesvc.SealInlineConfig(merged)
		if err != nil {
			return nil, fmt.Errorf("cannot seal azure blob credentials")
		}
		arg.AzureBlobInlineConfig = public
		arg.AzureBlobInlineSecretEnc = enc
	}
	if req.AzureBlobPrefix != nil {
		prefix := knowledgesvc.NormalizePrefix(*req.AzureBlobPrefix)
		arg.AzureBlobPrefix = pgtype.Text{String: strings.Trim(prefix, "/"), Valid: prefix != ""}
	}
	if req.AzureBlobFilePattern != nil {
		pattern := strings.TrimSpace(*req.AzureBlobFilePattern)
		if pattern == "" {
			pattern = "*"
		}
		arg.AzureBlobFilePattern = pgtype.Text{String: pattern, Valid: true}
	}
	k, err := q.UpdateKnowledgeAzureBlobConfig(ctx, arg)
	if err != nil {
		return nil, err
	}
	return &k, nil
}
