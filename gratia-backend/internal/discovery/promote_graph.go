package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/graphsvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// promoteRelationship materializes a named edge into a graph knowledge
// collection when the finding's knowledge is source_type=graph. Returns the
// edge id when created, or uuid.Nil when the knowledge is not a graph
// (relationship stays catalog-free — same as before for document collections).
func promoteRelationship(ctx context.Context, q *db.Queries, finding db.GratiaDiscoveryFinding, payload map[string]any) (uuid.UUID, error) {
	if q == nil {
		return uuid.Nil, fmt.Errorf("queries required")
	}
	k, err := q.GetKnowledgeByID(ctx, finding.KnowledgeID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("load knowledge: %w", err)
	}
	if !graphsvc.IsGraphCapable(k) {
		return uuid.Nil, nil
	}
	rel := firstNonEmpty(stringField(payload, "rel_type"), stringField(payload, "relation"), stringField(payload, "name"))
	src := firstNonEmpty(stringField(payload, "source"), stringField(payload, "from"), stringField(payload, "source_name"))
	tgt := firstNonEmpty(stringField(payload, "target"), stringField(payload, "to"), stringField(payload, "target_name"))
	if rel == "" || src == "" || tgt == "" {
		return uuid.Nil, fmt.Errorf("relationship finding needs rel_type, source, and target")
	}
	srcLabel := firstNonEmpty(stringField(payload, "source_label"), "entity")
	tgtLabel := firstNonEmpty(stringField(payload, "target_label"), "entity")
	cfg := graphsvc.ParseConfig(k.GraphConfig)
	if !cfg.EntityTypeAllowed(srcLabel) || !cfg.EntityTypeAllowed(tgtLabel) || !cfg.RelTypeAllowed(rel) {
		log.Printf("[discovery.promoteRelationship] skipped finding=%s knowledge=%s src_label=%q tgt_label=%q rel=%q: disallowed by graph_config",
			finding.ID, finding.KnowledgeID, srcLabel, tgtLabel, rel)
		return uuid.Nil, nil
	}
	derived := false
	if d, ok := payload["derived"].(bool); ok {
		derived = d
	}

	srcNode, err := upsertGraphNode(ctx, q, finding.KnowledgeID, srcLabel, src)
	if err != nil {
		return uuid.Nil, err
	}
	tgtNode, err := upsertGraphNode(ctx, q, finding.KnowledgeID, tgtLabel, tgt)
	if err != nil {
		return uuid.Nil, err
	}
	props := map[string]any{}
	if derived {
		props["derived"] = true
	}
	props["promoted_from_finding"] = finding.ID.String()
	raw, _ := json.Marshal(props)
	edge, err := q.InsertGraphEdge(ctx, db.InsertGraphEdgeParams{
		KnowledgeID:   finding.KnowledgeID,
		SourceNodeID:  srcNode.ID,
		TargetNodeID:  tgtNode.ID,
		RelType:       rel,
		Properties:    raw,
		Weight:        1,
		SourceAgentID: uuid.NullUUID{},
		SourceRunID:   uuid.NullUUID{},
	})
	if err != nil {
		if isUniqueViolation(err) {
			// Edge already exists — treat as success for promote idempotency.
			return finding.ID, nil
		}
		return uuid.Nil, fmt.Errorf("insert graph edge: %w", err)
	}
	return edge.ID, nil
}

// MaybeMaterializeGraphEntity upserts a typed vertex when the knowledge
// collection is a graph — bridging Gold entity DPs into agent-addressable nodes.
func MaybeMaterializeGraphEntity(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, kind, displayName, slug string) error {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return err
	}
	if !graphsvc.IsGraphCapable(k) {
		return nil
	}
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = strings.TrimSpace(slug)
	}
	if name == "" {
		return nil
	}
	label := strings.TrimSpace(kind)
	if label == "" {
		label = "entity"
	}
	if cfg := graphsvc.ParseConfig(k.GraphConfig); !cfg.EntityTypeAllowed(label) {
		log.Printf("[discovery.MaybeMaterializeGraphEntity] skipped knowledge=%s name=%q label=%q: entity type not allowed",
			knowledgeID, name, label)
		return nil
	}
	_, err = upsertGraphNode(ctx, q, knowledgeID, label, name)
	return err
}

func upsertGraphNode(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, label, name string) (db.GratiaKnowledgeGraphNode, error) {
	existing, err := q.GetGraphNodeByName(ctx, db.GetGraphNodeByNameParams{
		KnowledgeID: knowledgeID,
		Name:        name,
	})
	if err == nil {
		return existing, nil
	}
	props, _ := json.Marshal(map[string]any{"source": "discovery_promote"})
	row, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID:   knowledgeID,
		Label:         label,
		Name:          name,
		Properties:    props,
		SourceAgentID: uuid.NullUUID{},
		SourceRunID:   uuid.NullUUID{},
	})
	if err != nil {
		if isUniqueViolation(err) {
			return q.GetGraphNodeByName(ctx, db.GetGraphNodeByNameParams{
				KnowledgeID: knowledgeID,
				Name:        name,
			})
		}
		return db.GratiaKnowledgeGraphNode{}, fmt.Errorf("insert graph node %q: %w", name, err)
	}
	return row, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
