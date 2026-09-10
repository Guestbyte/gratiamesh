package graphsvc

import (
	"context"
	"errors"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/jobqueue"

	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// KindGraphMutation is the background_jobs kind for graph memory writes.
const KindGraphMutation = "GraphMutationJob"

// GraphMutationJobArgs is the background_jobs payload.
type GraphMutationJobArgs struct {
	MutationID  uuid.UUID `json:"mutation_id"`
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	AgentID     uuid.UUID `json:"agent_id"`
	RunID       uuid.UUID `json:"run_id"`
	ChunkID     uuid.UUID `json:"chunk_id,omitempty"`
}

// EnqueueMutation persists a pending mutation and enqueues GraphMutationJob.
func EnqueueMutation(
	ctx context.Context,
	q *db.Queries,
	knowledgeID uuid.UUID,
	agentID, runID uuid.UUID,
	ops []graphrepo.GraphOp,
) (db.GratiaKnowledgeGraphMutation, error) {
	return enqueueMutation(ctx, q, knowledgeID, agentID, runID, uuid.Nil, ops, true)
}

// EnqueueAutoMutation enqueues a system-driven mutation (e.g. text-graph
// extraction) without requiring graph_write_enabled on the collection.
func EnqueueAutoMutation(
	ctx context.Context,
	q *db.Queries,
	knowledgeID uuid.UUID,
	agentID, runID, chunkID uuid.UUID,
	ops []graphrepo.GraphOp,
) (db.GratiaKnowledgeGraphMutation, error) {
	return enqueueMutation(ctx, q, knowledgeID, agentID, runID, chunkID, ops, false)
}

func enqueueMutation(
	ctx context.Context,
	q *db.Queries,
	knowledgeID uuid.UUID,
	agentID, runID, chunkID uuid.UUID,
	ops []graphrepo.GraphOp,
	requireAgentWrite bool,
) (db.GratiaKnowledgeGraphMutation, error) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("get knowledge: %w", err)
	}
	if k.SourceType != "graph" {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("%w: not a graph collection", ErrPermanent)
	}
	if requireAgentWrite && !k.GraphWriteEnabled {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("%w: graph writes disabled", ErrPermanent)
	}
	cfg := ParseConfig(k.GraphConfig)
	if err := ValidateOps(ops, cfg); err != nil {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("%w: %v", ErrPermanent, err)
	}

	key := MakeMutationIdempotencyKey(agentID, runID, ops)
	if existing, err := q.GetGraphMutationByIdempotencyKey(ctx, key); err == nil {
		return existing, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("idempotency lookup: %w", err)
	}

	rawOps, err := OpsToJSON(ops)
	if err != nil {
		return db.GratiaKnowledgeGraphMutation{}, err
	}

	m, err := q.InsertGraphMutation(ctx, db.InsertGraphMutationParams{
		KnowledgeID:    knowledgeID,
		AgentID:        nullableAgentID(agentID),
		RunID:          nullableRunID(runID),
		IdempotencyKey: key,
		Ops:            rawOps,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return q.GetGraphMutationByIdempotencyKey(ctx, key)
		}
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("insert mutation: %w", err)
	}

	// Pass the struct; jobqueue.Enqueue marshals args itself (do not pre-Marshal).
	// System extraction IDs are for idempotency only — store Nil in job args so
	// ApplyMutationBatch does not write fake FKs into source_agent_id / source_run_id.
	jobAgentID := agentID
	if jobAgentID == SystemExtractionAgentID {
		jobAgentID = uuid.Nil
	}
	jobRunID := runID
	if jobRunID == SystemExtractionRunID {
		jobRunID = uuid.Nil
	}
	if err := jobqueue.Enqueue(ctx, q, KindGraphMutation, GraphMutationJobArgs{
		MutationID:  m.ID,
		KnowledgeID: knowledgeID,
		AgentID:     jobAgentID,
		RunID:       jobRunID,
		ChunkID:     chunkID,
	}, 5); err != nil {
		_ = FailMutation(ctx, q, m.ID, err.Error())
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("enqueue graph mutation: %w", err)
	}

	return m, nil
}
