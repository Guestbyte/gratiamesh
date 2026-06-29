// Package jobs — Fase 4 (docs/GRAPH_MEMORY_PLAN.md §T4.3).

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/metrics"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
)

// KindExtractEntities identifies the background job that extracts entities
// from one chunk. The runner dispatches by kind.
const KindExtractEntities = "ExtractEntitiesJob"

// ExtractEntitiesJobArgs is the background_jobs payload.
type ExtractEntitiesJobArgs struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	ChunkID     uuid.UUID `json:"chunk_id"`
}

// extractEntitiesWorker runs one chunk through the extractor pipeline and
// enqueues a GraphMutationJob with the resulting ops. Kept deliberately
// small — the heavy lifting lives in textgraphsvc.
type extractEntitiesWorker struct {
	q    *db.Queries
	load func(ctx context.Context, knowledgeID, chunkID uuid.UUID) (text, string, string, error)
}

// text is the chunk text. other two returned strings are knowledge name
// and the schema_hint embedded in graph_config. empty strings are fine.
type text = string

func newExtractEntitiesWorker(q *db.Queries) *extractEntitiesWorker {
	return &extractEntitiesWorker{
		q: q,
		load: func(ctx context.Context, knowledgeID, chunkID uuid.UUID) (string, string, string, error) {
			t, h, n, err := loadChunkForExtraction(ctx, q, knowledgeID, chunkID)
			return t, n, h, err
		},
	}
}

// Work runs one extraction run. Errors:
//   - Permanent (caller-bug, invalid knowledge): return ErrPermanent. DLQ.
//   - Transient (Bifrost 5xx, network): bare error -> retry with backoff.
func (w *extractEntitiesWorker) Work(ctx context.Context, job *Job) error {
	var args ExtractEntitiesJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.KnowledgeID == uuid.Nil || args.ChunkID == uuid.Nil {
		return fmt.Errorf("%w: knowledge_id and chunk_id required", ErrPermanent)
	}

	start := time.Now()
	chunkText, knowledgeName, schemaHint, err := w.load(ctx, args.KnowledgeID, args.ChunkID)
	if err != nil {
		// load failures are caller-bug (chunk not in DB / wrong type).
		return fmt.Errorf("%w: load chunk: %v", ErrPermanent, err)
	}

	// Render prompt + call LLM.
	llmClient := textgraphsvc.NewHTTPLLMClient("", "") // configured by the worker owner
	systemPrompt := textgraphsvc.RenderDefaultPrompt(knowledgeName, schemaHint, nil, nil)
	userPrompt := textgraphsvc.RenderUserMessage("", knowledgeName, schemaHint, nil, nil, chunkText)

	result, resp, err := textgraphsvc.Extract(ctx, llmClient, textgraphsvc.CompletionRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		JSONMode:     true,
		Temperature:  0.0,
	})
	if err != nil {
		classifyAndCount(err)
		log.Printf("[ExtractEntities] job_id=%d knowledge_id=%s chunk_id=%s err=%v elapsed=%s",
			job.ID, args.KnowledgeID, args.ChunkID, err, time.Since(start).Round(time.Millisecond))
		if textgraphsvc.IsPermanent(err) {
			return fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		return fmt.Errorf("transient: %w", err)
	}

	// Record token use on the happy path.
	metrics.AddGraphExtractionOk()
	metrics.AddGraphExtractionTokensIn(resp.TokensIn)
	metrics.AddGraphExtractionTokensOut(resp.TokensOut)

	// Convert to ops and enqueue via the existing GraphMutation pipeline.
	ops := textgraphsvc.BuildOps(result)
	if len(ops) == 0 {
		// No entities in this chunk. Not an error — just no work to do.
		log.Printf("[ExtractEntities] job_id=%d knowledge_id=%s chunk_id=%s empty (no entities) elapsed=%s",
			job.ID, args.KnowledgeID, args.ChunkID, time.Since(start).Round(time.Millisecond))
		return nil
	}
	input := textgraphsvc.ExtractionJobInput{
		KnowledgeID: args.KnowledgeID,
		ChunkID:     args.ChunkID,
		Ops:         ops,
		RunID:       uuid.Nil,
	}
	if _, err := textgraphsvc.EnqueueExtraction(ctx, w.q, input); err != nil {
		return fmt.Errorf("enqueue extraction: %w", err)
	}

	log.Printf("[ExtractEntities] job_id=%d knowledge_id=%s chunk_id=%s ops=%d in=%d out=%d elapsed=%s",
		job.ID, args.KnowledgeID, args.ChunkID,
		len(ops), resp.TokensIn, resp.TokensOut,
		time.Since(start).Round(time.Millisecond))
	return nil
}

// classifyAndCount updates the per-class Prometheus counter so operators
// can spot upstream saturation without grepping DLQs.
func classifyAndCount(err error) {
	switch {
	case err == nil:
		return
	case errors.Is(err, textgraphsvc.ErrLLMOutput),
		errors.Is(err, textgraphsvc.ErrLLMResponseTooLarge):
		metrics.AddGraphExtractionInvalidJSON()
	case textgraphsvc.IsPermanent(err):
		metrics.AddGraphExtractionInvalidJSON()
	default:
		metrics.AddGraphExtractionTransient()
	}
}

// loadChunkForExtraction fetches the chunk text, knowledge name, and
// graph schema_hint from PG. Returns ErrPermanent if the knowledge is
// not a graph collection or the chunk cannot be located. The reader
// does not need to know where chunks live (they are heterogeneous per
// source_type); for Fase 4 we read them via the existing retrieval
// package's helper.
func loadChunkForExtraction(ctx context.Context, q *db.Queries, knowledgeID, chunkID uuid.UUID) (text, name, schemaHint string, err error) {
	know, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return "", "", "", fmt.Errorf("get knowledge: %w", err)
	}
	if know.SourceType != "graph" {
		return "", "", "", fmt.Errorf("not a graph collection (source_type=%s)", know.SourceType)
	}
	cfg := graphsvc.ParseConfig(know.GraphConfig)
	// Chunk storage is heterogeneous per source_type; for Fase 4 we
	// read it via the same sqlc query used by the ingestion pipeline.
	chunk, err := q.GetChunkByID(ctx, chunkID)
	if err != nil {
		return "", "", "", fmt.Errorf("load chunk: %w", err)
	}
	return chunk.Content, know.Name, cfg.SchemaHint, nil
}
