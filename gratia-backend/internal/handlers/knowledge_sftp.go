package handlers

import (
	"context"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
)

func patchSFTPKnowledgeConfig(
	ctx context.Context,
	q *db.Queries,
	current db.GratiaKnowledge,
	req UpdateKnowledgeRequest,
) (*db.GratiaKnowledge, error) {
	if len(req.SFTPInlineConfig) == 0 {
		return nil, nil
	}
	opened, err := knowledgesvc.OpenSFTPInlineConfig(current.SftpInlineConfig, current.SftpInlineSecretEnc)
	if err != nil {
		return nil, err
	}
	merged, err := knowledgesvc.MergeInlineSFTPConfig(opened, req.SFTPInlineConfig)
	if err != nil {
		return nil, fmt.Errorf("invalid sftp_inline_config")
	}
	if _, err := knowledgesvc.ParseSFTPInlineConfig(merged); err != nil {
		return nil, err
	}
	public, enc, err := knowledgesvc.SealInlineConfig(merged)
	if err != nil {
		return nil, fmt.Errorf("cannot seal sftp credentials")
	}
	k, err := q.UpdateKnowledgeSFTPConfig(ctx, db.UpdateKnowledgeSFTPConfigParams{
		ID:                  current.ID,
		SftpInlineConfig:    public,
		SftpInlineSecretEnc: enc,
	})
	if err != nil {
		return nil, err
	}
	return &k, nil
}
