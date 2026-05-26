package knowledgesvc

import (
	"context"
	"fmt"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/extraction"
	"gratia/internal/repository/vectorrepo"

	"github.com/google/uuid"
)

const (
	chunkSize    = 800
	chunkOverlap = 100
)

// ReindexKnowledge rebuilds every chunk + embedding for a collection.
// Steps:
//  1. Wipe existing chunks and embeddings (atomic-ish; chunks first since
//     embeddings reference them by knowledge_id).
//  2. Re-chunk each document that already has extracted text.
//  3. Re-embed the whole collection in one batch.
//  4. Aggregate per-document status back onto the knowledge row.
//
// If embedding fails the chunks are still persisted so trigram search
// keeps working; the returned error wraps ErrEmbeddingUnavailable so the
// caller can surface a partial-success response.
func ReindexKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) error {
	if err := q.DeleteChunksByKnowledgeID(ctx, knowledgeID); err != nil {
		return err
	}
	if err := q.DeleteEmbeddingsByKnowledgeID(ctx, knowledgeID); err != nil {
		return err
	}

	docs, err := q.ListKnowledgeDocuments(ctx, knowledgeID)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		text := strings.ToValidUTF8(strings.TrimSpace(pgText(doc.ExtractedText)), "")
		if text == "" {
			continue
		}
		if err := appendDocumentChunks(ctx, q, knowledgeID, doc.ID, text); err != nil {
			return err
		}
		_ = q.UpdateKnowledgeDocumentStatus(ctx, db.UpdateKnowledgeDocumentStatusParams{ID: doc.ID, Status: "ready"})
	}
	if err := embedKnowledge(ctx, q, knowledgeID); err != nil {
		_ = RefreshKnowledgeStatus(ctx, q, knowledgeID)
		return err
	}
	return RefreshKnowledgeStatus(ctx, q, knowledgeID)
}

// appendDocumentChunks slices a single document's text and appends the
// chunks at the end of the collection's existing ord range. docID is
// only used for log correlation; the chunk row itself only references
// the parent knowledge_id (per schema constraint).
func appendDocumentChunks(ctx context.Context, q *db.Queries, knowledgeID, docID uuid.UUID, text string) error {
	parts := extraction.Chunk(text, chunkSize, chunkOverlap)
	if len(parts) == 0 {
		return nil
	}
	existing, err := q.ListChunksByKnowledgeID(ctx, knowledgeID)
	if err != nil {
		return err
	}
	startOrd := int32(len(existing))
	for i, part := range parts {
		part = strings.ToValidUTF8(part, "")
		_, err := q.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: knowledgeID,
			Ord:         startOrd + int32(i),
			Content:     part,
			CharCount:   int32(len(part)),
		})
		if err != nil {
			return err
		}
	}
	_ = docID
	return nil
}

// embedKnowledge resolves the collection's embedding spec from the
// LLM-providers config and indexes every chunk. Wraps gateway errors
// with ErrEmbeddingUnavailable so callers can branch on a sentinel
// rather than substring-matching log lines.
func embedKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) error {
	if db.Pool == nil {
		return nil
	}
	spec, err := embedding.ResolveForKnowledgeID(ctx, q, knowledgeID)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrEmbeddingUnavailable, err)
	}
	emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
	if emb == nil {
		return fmt.Errorf("%w: embedder not configured", ErrEmbeddingUnavailable)
	}
	vec := vectorrepo.NewVectorRepo(db.Pool)
	if err := embedding.IndexKnowledgeChunks(ctx, q, vec, emb, knowledgeID, spec.StorageKey); err != nil {
		log.Printf("[knowledgesvc] embedding failed knowledge=%s model=%s: %v", knowledgeID, spec.BifrostModel, err)
		return fmt.Errorf("%w: %w", ErrEmbeddingUnavailable, err)
	}
	return nil
}
