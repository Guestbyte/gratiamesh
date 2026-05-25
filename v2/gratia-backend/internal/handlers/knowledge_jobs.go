package handlers

import (
	"context"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/jobs"

	"github.com/google/uuid"
)

func enqueueKnowledgeEmbeddings(ctx context.Context, knowledgeID uuid.UUID) {
	if db.Pool == nil {
		return
	}
	q := db.New(db.Pool)
	spec, err := embedding.ResolveForKnowledgeID(ctx, q, knowledgeID)
	if err != nil {
		return
	}
	_ = jobs.Enqueue(ctx, q, jobs.KindReindexEmbeddings, map[string]interface{}{
		"knowledge_id":    knowledgeID.String(),
		"embedding_model": spec.StorageKey,
	}, 3)
}
