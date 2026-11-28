package jobs

import (
	"context"
	"encoding/json"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/graphsvc"

	"github.com/google/uuid"
)

// ReembedGraphEntitiesJobArgs re-embeds all nodes in a graph collection.
type ReembedGraphEntitiesJobArgs struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
}

// ReembedGraphEntitiesWorker recomputes node embeddings after model change.
type ReembedGraphEntitiesWorker struct {
	Queries *db.Queries
}

func (w *ReembedGraphEntitiesWorker) Work(ctx context.Context, job *Job) error {
	var args ReembedGraphEntitiesJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.KnowledgeID == uuid.Nil {
		return fmt.Errorf("%w: knowledge_id required", ErrPermanent)
	}
	if db.Pool == nil {
		return fmt.Errorf("db pool not initialised")
	}
	k, err := w.Queries.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		return fmt.Errorf("%w: knowledge not found", ErrPermanent)
	}
	if !graphsvc.IsGraphCapable(k) {
		return fmt.Errorf("%w: not a graph collection", ErrPermanent)
	}
	return graphsvc.ReembedAllNodes(ctx, w.Queries, db.Pool, args.KnowledgeID)
}

// EnqueueReembedGraphEntities schedules a full node re-embedding run.
func EnqueueReembedGraphEntities(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) error {
	// Pass the struct; jobqueue marshals args itself (a pre-marshaled []byte
	// would be re-encoded as a base64 string and the worker would reject it).
	return Enqueue(ctx, q, KindReembedGraphEntities, ReembedGraphEntitiesJobArgs{KnowledgeID: knowledgeID}, 3)
}
