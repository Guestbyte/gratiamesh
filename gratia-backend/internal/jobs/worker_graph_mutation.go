package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/metrics"
	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
)

// GraphMutationWorker applies queued graph memory mutations.
type GraphMutationWorker struct {
	Queries *db.Queries
}

func (w *GraphMutationWorker) Work(ctx context.Context, job *Job) error {
	var args graphsvc.GraphMutationJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	m, err := w.Queries.GetGraphMutationByID(ctx, db.GetGraphMutationByIDParams{
		ID:          args.MutationID,
		KnowledgeID: args.KnowledgeID,
	})
	if err != nil {
		return fmt.Errorf("%w: mutation not found: %w", ErrPermanent, err)
	}
	if m.Status == "applied" {
		return nil
	}

	k, err := w.Queries.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		_ = graphsvc.FailMutation(ctx, w.Queries, m.ID, err.Error())
		alerts.MaybeKnowledgeGraphMutationFailed(ctx, w.Queries, m.ID, args.KnowledgeID, err.Error())
		return fmt.Errorf("%w: knowledge not found", ErrPermanent)
	}

	ops, err := graphsvc.OpsFromJSON(m.Ops)
	if err != nil {
		_ = graphsvc.FailMutation(ctx, w.Queries, m.ID, err.Error())
		alerts.MaybeKnowledgeGraphMutationFailed(ctx, w.Queries, m.ID, args.KnowledgeID, err.Error())
		return fmt.Errorf("%w: %v", ErrPermanent, err)
	}

	if db.Pool == nil {
		_ = graphsvc.FailMutation(ctx, w.Queries, m.ID, "db pool not initialised")
		alerts.MaybeKnowledgeGraphMutationFailed(ctx, w.Queries, m.ID, args.KnowledgeID, "db pool not initialised")
		return fmt.Errorf("db pool not initialised")
	}

	repo := graphrepo.New(db.Pool)
	var agentID, runID *uuid.UUID
	if args.AgentID != uuid.Nil && args.AgentID != graphsvc.SystemExtractionAgentID {
		agentID = &args.AgentID
	}
	if args.RunID != uuid.Nil && args.RunID != graphsvc.SystemExtractionRunID {
		runID = &args.RunID
	}

	applyErr := graphsvc.ApplyMutationBatch(ctx, db.Pool, w.Queries, repo, args.KnowledgeID, k, ops, agentID, runID)
	if applyErr != nil {
		_ = graphsvc.FailMutation(ctx, w.Queries, m.ID, applyErr.Error())
		alerts.MaybeKnowledgeGraphMutationFailed(ctx, w.Queries, m.ID, args.KnowledgeID, applyErr.Error())
		metrics.AddGraphMutationFailed()
		if graphsvc.IsPermanent(applyErr) {
			return fmt.Errorf("%w: %v", ErrPermanent, applyErr)
		}
		return applyErr
	}

	if err := graphsvc.MarkMutationApplied(ctx, w.Queries, m.ID); err != nil {
		return fmt.Errorf("mark mutation applied: %w", err)
	}

	w.postApply(ctx, args, ops)

	metrics.AddGraphMutationApplied()
	log.Printf("[GraphMutation] mutation_id=%s knowledge_id=%s ops=%d", m.ID, args.KnowledgeID, len(ops))
	return nil
}

func (w *GraphMutationWorker) postApply(ctx context.Context, args graphsvc.GraphMutationJobArgs, ops []graphrepo.GraphOp) {
	var nodes []db.GratiaKnowledgeGraphNode
	for _, op := range ops {
		if op.Op != graphrepo.OpAddNode {
			continue
		}
		name := strings.TrimSpace(op.Name)
		if name == "" {
			continue
		}
		label := strings.TrimSpace(op.Label)
		if label == "" {
			label = "Concept"
		}
		if args.ChunkID != uuid.Nil {
			_ = w.Queries.InsertGraphChunkLink(ctx, db.InsertGraphChunkLinkParams{
				KnowledgeID: args.KnowledgeID,
				ChunkID:     args.ChunkID,
				EntityName:  name,
				EntityLabel: label,
			})
		}
		node, err := w.Queries.GetGraphNodeByName(ctx, db.GetGraphNodeByNameParams{
			KnowledgeID: args.KnowledgeID,
			Name:        name,
		})
		if err != nil {
			continue
		}
		nodes = append(nodes, node)
	}
	if len(nodes) > 0 {
		if err := graphsvc.EmbedNodeTexts(ctx, w.Queries, db.Pool, args.KnowledgeID, nodes); err != nil {
			log.Printf("[GraphMutation] embed nodes knowledge=%s: %v", args.KnowledgeID, err)
		}
	}
}
