package graphsvc

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ApplyMutationBatch applies graph ops in a single transaction.
func ApplyMutationBatch(
	ctx context.Context,
	pool *pgxpool.Pool,
	q *db.Queries,
	repo *graphrepo.Repo,
	knowledgeID uuid.UUID,
	k db.GratiaKnowledge,
	ops []graphrepo.GraphOp,
	agentID, runID *uuid.UUID,
) error {
	cfg := ParseConfig(k.GraphConfig)
	if err := ValidateOps(ops, cfg); err != nil {
		return fmt.Errorf("%w: %v", ErrPermanent, err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tq := q.WithTx(tx)
	for _, op := range ops {
		if err := applyOneOp(ctx, tx, tq, repo, knowledgeID, op, agentID, runID, cfg); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit graph mutation: %w", err)
	}
	return nil
}

func applyOneOp(
	ctx context.Context,
	tx pgx.Tx,
	q *db.Queries,
	repo *graphrepo.Repo,
	knowledgeID uuid.UUID,
	op graphrepo.GraphOp,
	agentID, runID *uuid.UUID,
	cfg Config,
) error {
	switch op.Op {
	case graphrepo.OpAddNode:
		props, err := graphrepo.PropertiesJSON(op.Properties)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		label := strings.TrimSpace(op.Label)
		if label == "" {
			label = "Entity"
		}
		if !cfg.EntityTypeAllowed(label) {
			return fmt.Errorf("%w: entity type not allowed", ErrPermanent)
		}
		name := strings.TrimSpace(op.Name)
		// Upsert: parallel ExtractEntities chunks re-emit the same entity names.
		// Plain INSERT would abort the tx on UNIQUE and drop sibling add_edge ops.
		_, err = q.UpsertGraphNode(ctx, db.UpsertGraphNodeParams{
			KnowledgeID:   knowledgeID,
			Label:         label,
			Name:          name,
			Properties:    props,
			SourceAgentID: nullUUID(agentID),
			SourceRunID:   nullUUID(runID),
		})
		if err != nil {
			return fmt.Errorf("upsert node: %w", err)
		}
	case graphrepo.OpAddEdge:
		if !cfg.RelTypeAllowed(op.RelType) {
			return fmt.Errorf("%w: rel_type not allowed", ErrPermanent)
		}
		src, err := resolveNodeID(ctx, q, knowledgeID, op.SourceName, op.SourceNodeID)
		if err != nil {
			return fmt.Errorf("%w: source: %v", ErrPermanent, err)
		}
		tgt, err := resolveNodeID(ctx, q, knowledgeID, op.TargetName, op.TargetNodeID)
		if err != nil {
			return fmt.Errorf("%w: target: %v", ErrPermanent, err)
		}
		props, err := graphrepo.PropertiesJSON(op.Properties)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		w := op.Weight
		if w <= 0 {
			w = 1
		}
		if err := repo.UpsertEdge(ctx, tx, knowledgeID, src, tgt, strings.TrimSpace(op.RelType), props, w, agentID, runID); err != nil {
			return err
		}
	case graphrepo.OpUpdateNode:
		nodeID, err := resolveNodeID(ctx, q, knowledgeID, op.Name, op.NodeID)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		row, err := q.GetGraphNodeByID(ctx, db.GetGraphNodeByIDParams{ID: nodeID, KnowledgeID: knowledgeID})
		if err != nil {
			return fmt.Errorf("%w: node not found", ErrPermanent)
		}
		if op.ExpectedVersion > 0 && row.Version != op.ExpectedVersion {
			return fmt.Errorf("%w: version mismatch", ErrPermanent)
		}
		props, err := graphrepo.PropertiesJSON(op.Properties)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		name := row.Name
		if strings.TrimSpace(op.Name) != "" {
			name = strings.TrimSpace(op.Name)
		}
		label := row.Label
		if strings.TrimSpace(op.Label) != "" {
			label = strings.TrimSpace(op.Label)
			if !cfg.EntityTypeAllowed(label) {
				return fmt.Errorf("%w: entity type not allowed", ErrPermanent)
			}
		}
		_, err = q.UpdateGraphNode(ctx, db.UpdateGraphNodeParams{
			ID:          nodeID,
			KnowledgeID: knowledgeID,
			Label:       label,
			Name:        name,
			Properties:  props,
			Version:     row.Version,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: version conflict", ErrPermanent)
			}
			return fmt.Errorf("update node: %w", err)
		}
	case graphrepo.OpDeleteNode:
		nodeID, err := resolveNodeID(ctx, q, knowledgeID, op.Name, op.NodeID)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		if err := q.DeleteGraphNode(ctx, db.DeleteGraphNodeParams{ID: nodeID, KnowledgeID: knowledgeID}); err != nil {
			return fmt.Errorf("delete node: %w", err)
		}
	case graphrepo.OpDeleteEdge:
		if op.EdgeID != "" {
			eid, err := uuid.Parse(op.EdgeID)
			if err != nil {
				return fmt.Errorf("%w: invalid edge_id", ErrPermanent)
			}
			if err := q.DeleteGraphEdge(ctx, db.DeleteGraphEdgeParams{ID: eid, KnowledgeID: knowledgeID}); err != nil {
				return fmt.Errorf("delete edge: %w", err)
			}
			return nil
		}
		src, err := resolveNodeID(ctx, q, knowledgeID, op.SourceName, op.SourceNodeID)
		if err != nil {
			return fmt.Errorf("%w: source: %v", ErrPermanent, err)
		}
		tgt, err := resolveNodeID(ctx, q, knowledgeID, op.TargetName, op.TargetNodeID)
		if err != nil {
			return fmt.Errorf("%w: target: %v", ErrPermanent, err)
		}
		_, err = tx.Exec(ctx, `
			DELETE FROM gratia.knowledge_graph_edges
			WHERE knowledge_id = $1 AND source_node_id = $2 AND target_node_id = $3 AND rel_type = $4
		`, knowledgeID, src, tgt, strings.TrimSpace(op.RelType))
		if err != nil {
			return fmt.Errorf("delete edge by tuple: %w", err)
		}
	default:
		return fmt.Errorf("%w: unknown op", ErrPermanent)
	}
	return nil
}

func resolveNodeID(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, name, idStr string) (uuid.UUID, error) {
	if strings.TrimSpace(idStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(idStr))
		if err != nil {
			return uuid.Nil, fmt.Errorf("invalid node_id")
		}
		return id, nil
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, fmt.Errorf("node reference required")
	}
	row, err := q.GetGraphNodeByName(ctx, db.GetGraphNodeByNameParams{
		KnowledgeID: knowledgeID,
		Name:        name,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("node %q not found", name)
	}
	return row.ID, nil
}

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil || *id == uuid.Nil {
		return uuid.NullUUID{Valid: false}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// FailMutation marks a mutation row failed with message.
func FailMutation(ctx context.Context, q *db.Queries, mutationID uuid.UUID, msg string) error {
	return q.UpdateGraphMutationStatus(ctx, db.UpdateGraphMutationStatusParams{
		ID:     mutationID,
		Status: "failed",
		Error:  pgtype.Text{String: msg, Valid: msg != ""},
	})
}

// MarkMutationApplied sets mutation status to applied.
func MarkMutationApplied(ctx context.Context, q *db.Queries, mutationID uuid.UUID) error {
	return q.UpdateGraphMutationStatus(ctx, db.UpdateGraphMutationStatusParams{
		ID:     mutationID,
		Status: "applied",
		Error:  pgtype.Text{Valid: false},
	})
}
