package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/knowledgesnap"
	"gratia/internal/storage"

	"github.com/google/uuid"
)

type knowledgeSnapshotArgs struct {
	KnowledgeID string `json:"knowledge_id"`
	Version     string `json:"version,omitempty"`
}

// KnowledgeEmbeddingSnapshotWorker writes a Parquet snapshot of one collection.
type KnowledgeEmbeddingSnapshotWorker struct {
	Queries *db.Queries
}

func (w *KnowledgeEmbeddingSnapshotWorker) Work(ctx context.Context, job *Job) error {
	args, err := parseSnapshotArgs(job)
	if err != nil {
		return err
	}
	_, err = knowledgesnap.Export(ctx, db.Pool, w.Queries, storage.Default(), args)
	return err
}

// KnowledgeEmbeddingRestoreWorker reloads a snapshot. Model mismatch is permanent.
type KnowledgeEmbeddingRestoreWorker struct {
	Queries *db.Queries
}

func (w *KnowledgeEmbeddingRestoreWorker) Work(ctx context.Context, job *Job) error {
	id, version, err := parseRestoreArgs(job)
	if err != nil {
		return err
	}
	err = knowledgesnap.Restore(ctx, db.Pool, w.Queries, storage.Default(), id, version)
	if errors.Is(err, knowledgesnap.ErrModelMismatch) {
		return fmt.Errorf("%w: %v", ErrPermanent, err)
	}
	return err
}

func parseSnapshotArgs(job *Job) (uuid.UUID, error) {
	var args knowledgeSnapshotArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return uuid.Nil, fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	id, err := uuid.Parse(args.KnowledgeID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: knowledge_id required", ErrPermanent)
	}
	return id, nil
}

func parseRestoreArgs(job *Job) (uuid.UUID, string, error) {
	var args knowledgeSnapshotArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return uuid.Nil, "", fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	id, err := uuid.Parse(args.KnowledgeID)
	if err != nil || args.Version == "" {
		return uuid.Nil, "", fmt.Errorf("%w: knowledge_id and version required", ErrPermanent)
	}
	return id, args.Version, nil
}
