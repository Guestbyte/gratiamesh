package textgraphsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
)

// SyntheticAgentID is an alias for graphsvc.SystemExtractionAgentID.
var SyntheticAgentID = graphsvc.SystemExtractionAgentID

// syntheticExtractionRunID is an alias for graphsvc.SystemExtractionRunID.
var syntheticExtractionRunID = graphsvc.SystemExtractionRunID

// ExtractionJobInput is the per-chunk input we accumulate into ops and
// hand to the existing GraphMutationJob worker. The worker does not
// care whether the source is an agent tool call or our extraction
// pipeline because it relies solely on (mutation_id, knowledge_id,
// agent_id, run_id, ops).
type ExtractionJobInput struct {
	KnowledgeID uuid.UUID
	ChunkID     uuid.UUID // soft FK; recorded in knowledge_graph_chunk_links
	Ops         []graphrepo.GraphOp
	RunID       uuid.UUID // uuid.Nil if no agent-run context
}

// EnqueueExtraction persists a pending mutation (auto-generated
// idempotency_key, ops, agent_id = SyntheticAgentID) and queues the
// existing GraphMutationJob. Returns the resulting row so callers can
// correlate logs and DLQ entries.
//
// The idempotency key is derived from (knowledge_id, chunk_id,
// canonical_ops). A duplicate call for the same chunk + ops is a no-op
// (the underlying EnqueueMutation short-circuits on existing row).
func EnqueueExtraction(ctx context.Context, q *db.Queries, input ExtractionJobInput) (db.GratiaKnowledgeGraphMutation, error) {
	if input.KnowledgeID == uuid.Nil {
		return db.GratiaKnowledgeGraphMutation{}, perm(fmt.Errorf("textgraphsvc.EnqueueExtraction: nil knowledge_id"), ErrPermanent)
	}
	if len(input.Ops) == 0 {
		// Nothing to enqueue — not an error, just no-op.
		return db.GratiaKnowledgeGraphMutation{}, nil
	}
	runID := input.RunID
	if runID == uuid.Nil {
		runID = syntheticExtractionRunID
	}
	return graphsvc.EnqueueAutoMutation(ctx, q, input.KnowledgeID, SyntheticAgentID, runID, input.ChunkID, input.Ops)
}

// BuildOps converts the LLM extraction result into graph ops. The
// transformation rules live here so the same logic is exercised by the
// worker (real ingestion) and any future testing scaffold.
//
// Per-entity ops:
//   - one add_node op per ExtractedEntity. Name/label carried verbatim.
//     Empty label becomes "Concept" (graphsvc's applyOneOp already
//     fills the default; we keep the per-call assertion for clarity).
//
// Per-relationship ops:
//   - one add_edge op. rel_type passed through verbatim (worker applies
//     the graph_config.allowed_rel_types filter; non-allowed rel_types
//     are dropped with a warning metric, not a hard error).
//   - weight preserved; invalid weights are clamped to 1.0 silently.
func BuildOps(result ExtractionResult) []graphrepo.GraphOp {
	ops, _, _ := BuildFilteredOps(result, graphsvc.Config{})
	return ops
}

// BuildFilteredOps converts an extraction result into graph ops while dropping
// disallowed entity types (along with relationships touching dropped entities)
// and disallowed relationship types so one invalid item never fails the batch.
func BuildFilteredOps(result ExtractionResult, cfg graphsvc.Config) (ops []graphrepo.GraphOp, droppedEntities int, droppedRels int) {
	ops = make([]graphrepo.GraphOp, 0, len(result.Entities)+len(result.Relationships))
	keptNames := make(map[string]struct{}, len(result.Entities))
	droppedNames := make(map[string]struct{})
	for _, e := range result.Entities {
		name := strings.TrimSpace(e.Name)
		if name == "" {
			continue
		}
		label := strings.TrimSpace(e.Label)
		if label == "" {
			label = "Concept"
		}
		key := strings.ToLower(name)
		if !cfg.EntityTypeAllowed(label) {
			droppedEntities++
			droppedNames[key] = struct{}{}
			continue
		}
		keptNames[key] = struct{}{}
		ops = append(ops, graphrepo.GraphOp{
			Op:         graphrepo.OpAddNode,
			Name:       name,
			Label:      label,
			Properties: e.Properties,
		})
	}
	for _, r := range result.Relationships {
		src := strings.TrimSpace(r.Source)
		dst := strings.TrimSpace(r.Target)
		rel := strings.TrimSpace(r.RelType)
		if src == "" || dst == "" || rel == "" || src == dst {
			continue
		}
		srcKey, dstKey := strings.ToLower(src), strings.ToLower(dst)
		if _, bad := droppedNames[srcKey]; bad {
			if _, ok := keptNames[srcKey]; !ok {
				droppedRels++
				continue
			}
		}
		if _, bad := droppedNames[dstKey]; bad {
			if _, ok := keptNames[dstKey]; !ok {
				droppedRels++
				continue
			}
		}
		if !cfg.RelTypeAllowed(rel) {
			droppedRels++
			continue
		}
		weight := r.Weight
		if weight < 0 || weight > 100 || math.IsNaN(weight) {
			weight = 1.0
		}
		ops = append(ops, graphrepo.GraphOp{
			Op:         graphrepo.OpAddEdge,
			SourceName: src,
			TargetName: dst,
			RelType:    rel,
			Properties: r.Properties,
			Weight:     float32(weight),
		})
	}
	return ops, droppedEntities, droppedRels
}

// ChunkOpsIdempotencyKey is a stable hash for (knowledge_id, chunk_id,
// ops). The worker calls EnqueueExtraction which computes the same key
// downstream via graphsvc.MakeMutationIdempotencyKey, but exporting
// this here lets tests assert the key without going through the DB.
func ChunkOpsIdempotencyKey(knowledgeID, chunkID uuid.UUID, ops []graphrepo.GraphOp) string {
	h := sha256.New()
	h.Write(knowledgeID[:])
	h.Write(chunkID[:])
	// Canonical-ish ops hash: re-marshal after sorting op fields is
	// overkill for our purposes (we don't cross-chunk for the same
	// knowledge), so a length-prefixed concat is enough.
	for _, op := range ops {
		h.Write([]byte(op.Op))
		h.Write([]byte{0})
		h.Write([]byte(op.Name))
		h.Write([]byte{0})
		h.Write([]byte(op.SourceName))
		h.Write([]byte(op.TargetName))
		h.Write([]byte(op.RelType))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
