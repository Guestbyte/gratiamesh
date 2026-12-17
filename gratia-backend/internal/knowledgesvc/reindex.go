package knowledgesvc

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/extraction"
	"gratia/internal/jobcontrol"
	"gratia/internal/repository/vectorrepo"

	"github.com/google/uuid"
)

const (
	chunkSize    = 800
	chunkOverlap = 100
)

// ReindexResult carries diagnostic counters from a full reindex so the
// caller (handler / front-end) can surface meaningful feedback even on
// partial failures.
type ReindexResult struct {
	Documents      int    `json:"documents_reindexed"`
	Chunks         int    `json:"chunks_created"`
	Status         string `json:"status"`
	EmbeddingError string `json:"embedding_error,omitempty"`
}

// ReindexKnowledge rebuilds chunks and embeddings under an exclusive index lock.
// Embedding failures are soft: chunks remain searchable (trigram); the collection
// becomes "degraded" and EmbeddingError is set, but the index lock is always
// released so the UI does not stay stuck on "processing".
func ReindexKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (ReindexResult, error) {
	ok, err := BeginIndexRun(ctx, q, knowledgeID, IndexOwnerReindex, IndexTriggerReindex)
	if err != nil {
		return ReindexResult{}, err
	}
	if !ok {
		RecordIndexRunSkipped(ctx, q, knowledgeID, IndexTriggerReindex, ErrIndexInProgress.Error())
		return ReindexResult{}, ErrIndexInProgress
	}
	start := time.Now()
	res, reErr := reindexKnowledgeUnlocked(ctx, q, knowledgeID)
	finish := IndexRunFinish{
		Status: IndexRunStatusCompleted,
		Details: map[string]any{
			"documents_reindexed": res.Documents,
			"chunks_created":      res.Chunks,
			"knowledge_status":    res.Status,
		},
	}
	if reErr != nil {
		if errors.Is(reErr, ErrEmbeddingUnavailable) {
			if res.EmbeddingError == "" {
				res.EmbeddingError = reErr.Error()
			}
			finish.Details["embedding_error"] = res.EmbeddingError
			// Soft-fail like sync finalize / ingest: keep completed run, unlock.
			reErr = nil
		} else {
			finish.Status = IndexRunStatusFailed
			finish.Error = reErr.Error()
			if res.EmbeddingError != "" {
				finish.Details["embedding_error"] = res.EmbeddingError
			}
		}
	} else if res.EmbeddingError != "" {
		finish.Details["embedding_error"] = res.EmbeddingError
	}

	// Always release the lock even if the HTTP request context was cancelled
	// (timeout / client abort); otherwise the UI stays on "processing".
	endCtx := context.WithoutCancel(ctx)
	_ = EndIndexRun(endCtx, q, knowledgeID, IndexOwnerReindex, time.Since(start), finish)
	_ = RefreshKnowledgeStatus(endCtx, q, knowledgeID)
	if k, e := q.GetKnowledgeByID(endCtx, knowledgeID); e == nil {
		res.Status = k.Status
	}
	if reErr == nil && res.EmbeddingError == "" {
		_ = q.ClearKnowledgeLastError(endCtx, knowledgeID)
	}
	return res, reErr
}

// reindexKnowledgeUnlocked rebuilds every chunk + embedding for a collection.
func reindexKnowledgeUnlocked(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (ReindexResult, error) {
	var res ReindexResult
	err := withKnowledgeReindexLock(ctx, knowledgeID, func() error {
		var innerErr error
		res, innerErr = reindexKnowledgeUnlockedLocked(ctx, q, knowledgeID)
		return innerErr
	})
	if err != nil {
		return res, err
	}
	return res, nil
}

func reindexKnowledgeUnlockedLocked(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (ReindexResult, error) {
	var res ReindexResult

	if err := q.DeleteChunksByKnowledgeID(ctx, knowledgeID); err != nil {
		return res, err
	}
	if err := q.DeleteEmbeddingsByKnowledgeID(ctx, knowledgeID); err != nil {
		return res, err
	}

	docs, err := q.ListKnowledgeDocuments(ctx, knowledgeID)
	if err != nil {
		return res, err
	}

	var nextOrd int32
	for _, doc := range docs {
		text := strings.ToValidUTF8(strings.TrimSpace(pgText(doc.ExtractedText)), "")
		if text == "" {
			continue
		}
		n, err := appendDocumentChunksFromOrd(ctx, q, knowledgeID, doc.ID, text, &nextOrd)
		if err != nil {
			return res, err
		}
		res.Chunks += n
		res.Documents++
		_ = q.UpdateKnowledgeDocumentStatus(ctx, db.UpdateKnowledgeDocumentStatusParams{ID: doc.ID, Status: "ready"})
	}

	if err := embedKnowledge(ctx, q, knowledgeID); err != nil {
		_ = RefreshKnowledgeStatus(ctx, q, knowledgeID)
		if k, e := q.GetKnowledgeByID(ctx, knowledgeID); e == nil {
			res.Status = k.Status
		}
		res.EmbeddingError = err.Error()
		// ponytail: no DI/extract without embeddings — avoids LLM burn + job storms
		// when the embed key is exhausted. Trip circuit so pending extract/discover
		// stop claiming until admin resumes.
		if jobcontrol.IsProviderQuotaError(err) {
			jobcontrol.TripLLMKinds(ctx, q, err.Error())
		}
		return res, err
	}

	enqueueGraphExtractionJobs(ctx, q, knowledgeID)

	_ = RefreshKnowledgeStatus(ctx, q, knowledgeID)
	MaybeEnqueueDiscoverKnowledge(ctx, q, knowledgeID, "reindex")
	MaybeEnqueueMaterializeRecords(ctx, q, knowledgeID)
	if k, e := q.GetKnowledgeByID(ctx, knowledgeID); e == nil {
		res.Status = k.Status
	}
	return res, nil
}

// appendDocumentChunks slices text and appends chunks at the end of the collection ord range.
func appendDocumentChunks(ctx context.Context, q *db.Queries, knowledgeID, docID uuid.UUID, text string) (int, error) {
	existing, err := q.ListChunksByKnowledgeID(ctx, knowledgeID)
	if err != nil {
		return 0, err
	}
	startOrd := int32(len(existing))
	return appendDocumentChunksFromOrd(ctx, q, knowledgeID, docID, text, &startOrd)
}

func appendDocumentChunksFromOrd(ctx context.Context, q *db.Queries, knowledgeID, docID uuid.UUID, text string, nextOrd *int32) (int, error) {
	parts := extraction.Chunk(text, chunkSize, chunkOverlap)
	if len(parts) == 0 {
		return 0, nil
	}
	docRef := uuid.NullUUID{}
	if docID != uuid.Nil {
		docRef = uuid.NullUUID{UUID: docID, Valid: true}
	}
	for i, part := range parts {
		part = strings.ToValidUTF8(part, "")
		_, err := q.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: knowledgeID,
			Ord:         *nextOrd + int32(i),
			Content:     part,
			CharCount:   int32(len(part)),
			DocumentID:  docRef,
		})
		if err != nil {
			return 0, err
		}
	}
	n := len(parts)
	*nextOrd += int32(n)
	return n, nil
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
	emb, err := embedding.NewEmbedderForKnowledge(ctx, q, knowledgeID, spec)
	if err != nil || emb == nil {
		return fmt.Errorf("%w: embedder not configured", ErrEmbeddingUnavailable)
	}
	vec := vectorrepo.NewVectorRepo(db.Pool)
	if err := embedding.IndexKnowledgeChunks(ctx, q, vec, emb, knowledgeID, spec.StorageKey); err != nil {
		log.Printf("[knowledgesvc] embedding failed knowledge=%s model=%s: %v", knowledgeID, spec.BifrostModel, err)
		return fmt.Errorf("%w: %w", ErrEmbeddingUnavailable, err)
	}
	return nil
}
