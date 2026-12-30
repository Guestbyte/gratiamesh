// Package jobs — Fase 4 (docs/GRAPH_MEMORY_PLAN.md §T4.3).

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
)

// ExtractEntitiesJobArgs is the background_jobs payload.
type ExtractEntitiesJobArgs struct {
	GraphKnowledgeID  uuid.UUID `json:"graph_knowledge_id"`
	SourceKnowledgeID uuid.UUID `json:"source_knowledge_id"`
	ChunkID           uuid.UUID `json:"chunk_id"`
}

// extractEntitiesWorker runs one chunk through the extractor pipeline and
// enqueues a GraphMutationJob with the resulting ops.
type extractEntitiesWorker struct {
	q    *db.Queries
	load func(ctx context.Context, graphKnowledgeID, sourceKnowledgeID, chunkID uuid.UUID) (chunkText, knowledgeName, schemaHint, promptTemplate, extractionLLMID string, entityTypes, relTypes []string, err error)
	llm  func() textgraphsvc.LLMClient
}

func newExtractEntitiesWorker(q *db.Queries) *extractEntitiesWorker {
	return &extractEntitiesWorker{
		q:    q,
		load: loadChunkForExtraction,
		llm:  defaultExtractLLMClient,
	}
}

func defaultExtractLLMClient() textgraphsvc.LLMClient {
	base := llmgateway.BifrostHTTPBase()
	key := strings.TrimSpace(os.Getenv("BIFROST_API_KEY"))
	return textgraphsvc.NewHTTPLLMClient(base, key)
}

// Work runs one extraction run.
func (w *extractEntitiesWorker) Work(ctx context.Context, job *Job) error {
	var args ExtractEntitiesJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.GraphKnowledgeID == uuid.Nil || args.ChunkID == uuid.Nil {
		return fmt.Errorf("%w: graph_knowledge_id and chunk_id required", ErrPermanent)
	}
	sourceID := args.SourceKnowledgeID
	if sourceID == uuid.Nil {
		sourceID = args.GraphKnowledgeID
	}

	start := time.Now()
	chunkText, knowledgeName, schemaHint, promptTemplate, extractionLLMID, entityTypes, relTypes, err := w.load(
		ctx, args.GraphKnowledgeID, sourceID, args.ChunkID,
	)
	if err != nil {
		return fmt.Errorf("%w: load chunk: %v", ErrPermanent, err)
	}

	systemPrompt := promptTemplate
	if strings.TrimSpace(systemPrompt) == "" {
		systemPrompt = textgraphsvc.RenderDefaultPrompt(knowledgeName, schemaHint, entityTypes, relTypes)
	}
	userPrompt := textgraphsvc.RenderUserMessage(promptTemplate, knowledgeName, schemaHint, entityTypes, relTypes, chunkText)

	llmClient, modelID := w.resolveLLM(ctx, sourceID, extractionLLMID)
	if strings.TrimSpace(modelID) == "" {
		log.Printf("[ExtractEntities] job_id=%d graph=%s chunk=%s skipped: no extraction LLM configured",
			job.ID, args.GraphKnowledgeID, args.ChunkID)
		return fmt.Errorf("%w: no extraction LLM configured", ErrPermanent)
	}
	result, resp, err := textgraphsvc.Extract(ctx, llmClient, textgraphsvc.CompletionRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		Model:        modelID,
		JSONMode:     true,
		Temperature:  0.0,
	})
	if err != nil {
		classifyAndCount(err)
		log.Printf("[ExtractEntities] job_id=%d graph=%s chunk=%s model=%s err=%v elapsed=%s",
			job.ID, args.GraphKnowledgeID, args.ChunkID, modelID, err, time.Since(start).Round(time.Millisecond))
		if textgraphsvc.IsPermanent(err) {
			return fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		return fmt.Errorf("transient: %w", err)
	}

	metrics.AddGraphExtractionOk()
	metrics.AddGraphExtractionTokensIn(resp.TokensIn)
	metrics.AddGraphExtractionTokensOut(resp.TokensOut)

	filterCfg := graphsvc.Config{
		AllowedEntityTypes: entityTypes,
		AllowedRelTypes:    relTypes,
	}
	ops, droppedEnt, droppedRel := textgraphsvc.BuildFilteredOps(result, filterCfg)
	if droppedEnt > 0 || droppedRel > 0 {
		log.Printf("[ExtractEntities] job_id=%d graph=%s chunk=%s dropped_entities=%d dropped_rels=%d",
			job.ID, args.GraphKnowledgeID, args.ChunkID, droppedEnt, droppedRel)
	}
	if len(ops) == 0 {
		log.Printf("[ExtractEntities] job_id=%d graph=%s chunk=%s empty elapsed=%s",
			job.ID, args.GraphKnowledgeID, args.ChunkID, time.Since(start).Round(time.Millisecond))
		return nil
	}
	input := textgraphsvc.ExtractionJobInput{
		KnowledgeID: args.GraphKnowledgeID,
		ChunkID:     args.ChunkID,
		Ops:         ops,
	}
	if _, err := textgraphsvc.EnqueueExtraction(ctx, w.q, input); err != nil {
		return fmt.Errorf("enqueue extraction: %w", err)
	}

	log.Printf("[ExtractEntities] job_id=%d graph=%s chunk=%s ops=%d in=%d out=%d model=%s elapsed=%s",
		job.ID, args.GraphKnowledgeID, args.ChunkID,
		len(ops), resp.TokensIn, resp.TokensOut, modelID,
		time.Since(start).Round(time.Millisecond))
	return nil
}

func (w *extractEntitiesWorker) resolveLLM(ctx context.Context, sourceID uuid.UUID, extractionLLMID string) (textgraphsvc.LLMClient, string) {
	if id, err := uuid.Parse(strings.TrimSpace(extractionLLMID)); err == nil && id != uuid.Nil {
		if c, mid, err := LLMClientForUUID(ctx, w.q, id); err == nil {
			if _, ok := c.(*poolRouteLLMClient); ok {
				if sk, err := w.q.GetKnowledgeByID(ctx, sourceID); err == nil {
					setPoolClientOwner(c, sk.OwnerUserID)
				}
			}
			return c, mid
		}
	}
	if sk, err := w.q.GetKnowledgeByID(ctx, sourceID); err == nil {
		if c, mid, err := LLMClientForKnowledgeDI(ctx, w.q, sk); err == nil {
			return c, mid
		}
	}
	return w.llm(), resolveEntityExtractionModel(ctx, w.q, extractionLLMID)
}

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

func loadChunkForExtraction(
	ctx context.Context,
	graphKnowledgeID, sourceKnowledgeID, chunkID uuid.UUID,
) (chunkText, knowledgeName, schemaHint, promptTemplate, extractionLLMID string, entityTypes, relTypes []string, err error) {
	q := db.New(db.Pool)
	if q == nil {
		return "", "", "", "", "", nil, nil, fmt.Errorf("db not configured")
	}
	graphKnow, err := q.GetKnowledgeByID(ctx, graphKnowledgeID)
	if err != nil {
		return "", "", "", "", "", nil, nil, fmt.Errorf("get graph knowledge: %w", err)
	}
	embeddedDI := graphKnowledgeID == sourceKnowledgeID && graphsvc.EmbeddedDIGraph(graphKnow)
	if !graphsvc.IsGraphCapable(graphKnow) {
		return "", "", "", "", "", nil, nil, fmt.Errorf("not a graph collection")
	}
	cfg := graphsvc.ParseConfig(graphKnow.GraphConfig)
	chunk, err := q.GetChunkByID(ctx, chunkID)
	if err != nil {
		return "", "", "", "", "", nil, nil, fmt.Errorf("load chunk: %w", err)
	}
	if chunk.KnowledgeID != sourceKnowledgeID {
		return "", "", "", "", "", nil, nil, fmt.Errorf("chunk knowledge mismatch")
	}
	extractionLLMID = cfg.ExtractionLLMID
	if embeddedDI && graphKnow.DiLLMID.Valid {
		extractionLLMID = graphKnow.DiLLMID.UUID.String()
	}
	return chunk.Content, graphKnow.Name, cfg.SchemaHint, cfg.PromptTemplate, extractionLLMID, cfg.AllowedEntityTypes, cfg.AllowedRelTypes, nil
}
