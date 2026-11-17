package agentrun

import (
	"context"
	"fmt"
	"log"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/toolrepo"

	"github.com/google/uuid"
)

// Max tools to embed per request so a cold catalog does not block the run
// (remaining rows fill on later turns). Keyword FilterTools remains the fallback.
const toolEmbedBatchLimit = 32

type catalogItem struct {
	id   uuid.UUID
	tool agents.Tool
}

// rankToolsByEmbedding scores tools with pgvector when embeddings exist; returns indices.
func rankToolsByEmbedding(ctx context.Context, queries *db.Queries, items []catalogItem, query string, pol *contextpolicy.Policy, always map[string]struct{}) ([]int, bool) {
	if db.Pool == nil || queries == nil || len(items) == 0 || strings.TrimSpace(query) == "" {
		return nil, false
	}
	spec, _ := embedding.ResolveForToolRAG(ctx, queries)
	model := spec.StorageKey
	embedder := embedding.NewEmbedderFromGateway(spec.BifrostModel)
	if embedder == nil {
		return nil, false
	}
	repo := toolrepo.New(db.Pool)
	inputs := make([]toolrepo.ToolEmbedInput, len(items))
	ids := make([]uuid.UUID, len(items))
	for i, it := range items {
		ids[i] = it.id
		inputs[i] = toolrepo.ToolEmbedInput{
			ID:          it.id,
			Name:        it.tool.Name,
			Description: it.tool.Description,
		}
	}
	missing, err := repo.MissingToolIDs(ctx, model, ids)
	if err != nil {
		log.Printf("[tool_rag] MissingToolIDs model=%q: %v", model, err)
	} else if len(missing) > 0 {
		batch := missing
		if len(batch) > toolEmbedBatchLimit {
			batch = batch[:toolEmbedBatchLimit]
		}
		if err := ensureToolEmbeddings(ctx, repo, embedder, model, inputs, batch); err != nil {
			// Degrade to keyword ranking; next request retries the backlog.
			log.Printf("[tool_rag] ensureToolEmbeddings model=%q missing=%d batch=%d: %v",
				model, len(missing), len(batch), err)
		}
	}
	qvec, err := embedder.Embed(ctx, query)
	if err != nil {
		log.Printf("[tool_rag] query embed model=%q: %v", model, err)
		return nil, false
	}
	rankedIDs, err := repo.RankToolsByQuery(ctx, model, qvec, ids, len(ids))
	if err != nil || len(rankedIDs) == 0 {
		if err != nil {
			log.Printf("[tool_rag] RankToolsByQuery model=%q: %v", model, err)
		}
		return nil, false
	}
	idToIdx := map[uuid.UUID]int{}
	for i, it := range items {
		idToIdx[it.id] = i
	}
	coreSet := map[string]struct{}{}
	for _, n := range pol.ToolCore {
		n = strings.TrimSpace(n)
		if n != "" {
			coreSet[n] = struct{}{}
		}
	}
	selected := map[int]struct{}{}
	for i, it := range items {
		if _, ok := always[it.tool.Name]; ok {
			selected[i] = struct{}{}
		}
		if _, ok := coreSet[it.tool.Name]; ok {
			selected[i] = struct{}{}
		}
	}
	k := pol.ToolTopK
	if k <= 0 {
		k = 5
	}
	added := 0
	for _, id := range rankedIDs {
		idx, ok := idToIdx[id]
		if !ok {
			continue
		}
		if _, ok := selected[idx]; ok {
			continue
		}
		selected[idx] = struct{}{}
		added++
		if added >= k {
			break
		}
	}
	if len(selected) == 0 {
		return nil, false
	}
	out := make([]int, 0, len(selected))
	for i := range items {
		if _, ok := selected[i]; ok {
			out = append(out, i)
		}
	}
	return out, true
}

func ensureToolEmbeddings(ctx context.Context, repo *toolrepo.ToolRepo, embedder *llmgateway.BifrostEmbedder, model string, all []toolrepo.ToolEmbedInput, missing []uuid.UUID) error {
	missSet := map[uuid.UUID]struct{}{}
	for _, id := range missing {
		missSet[id] = struct{}{}
	}
	var batchItems []toolrepo.ToolEmbedInput
	var texts []string
	for _, it := range all {
		if _, ok := missSet[it.ID]; !ok {
			continue
		}
		batchItems = append(batchItems, it)
		texts = append(texts, toolrepo.ToolEmbedText(it.Name, it.Description))
	}
	if len(batchItems) == 0 {
		return nil
	}
	vectors, err := embedder.EmbedBatch(ctx, texts)
	if err != nil {
		return fmt.Errorf("embed tools: %w", err)
	}
	return repo.BulkUpsertToolEmbeddings(ctx, model, batchItems, vectors)
}
