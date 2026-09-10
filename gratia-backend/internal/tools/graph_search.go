package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/graphsvc"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/graphrepo"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
)

// GraphNodeSearchHit is a graph node returned by hybrid search.
type GraphNodeSearchHit struct {
	ID          uuid.UUID       `json:"id"`
	KnowledgeID uuid.UUID       `json:"knowledge_id"`
	Label       string          `json:"label"`
	Name        string          `json:"name"`
	Properties  json.RawMessage `json:"properties,omitempty"`
	Score       float64         `json:"score,omitempty"`
	Semantic    bool            `json:"semantic_ranked,omitempty"`
}

// HybridSearchGraphNodes runs lexical search and, when enabled for a collection,
// fuses with semantic cosine+RRF via textgraphsvc.SemanticSearch.
// queryEmbedder, when non-nil, is used instead of resolving Bifrost (tests only).
func HybridSearchGraphNodes(
	ctx context.Context,
	q *db.Queries,
	repo *graphrepo.Repo,
	knowledgeIDs []uuid.UUID,
	query string,
	limit int,
	queryEmbedder textgraphsvc.Embedder,
) ([]GraphNodeSearchHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("query required")
	}
	if limit <= 0 {
		limit = 20
	}
	if repo == nil {
		return nil, fmt.Errorf("graph repo not configured")
	}

	poolLimit := limit * 2
	if poolLimit > 100 {
		poolLimit = 100
	}

	lexNodes, err := repo.SearchNodes(ctx, knowledgeIDs, query, poolLimit)
	if err != nil {
		return nil, err
	}

	semanticKids, embedder, modelKey, err := resolveGraphSemanticSearch(ctx, q, knowledgeIDs)
	if err != nil {
		return nil, err
	}
	if queryEmbedder != nil {
		embedder = queryEmbedder
		semanticKids = nil
		for _, kid := range knowledgeIDs {
			k, err := q.GetKnowledgeByID(ctx, kid)
			if err != nil {
				return nil, err
			}
			if graphsvc.ParseConfig(k.GraphConfig).EntityEmbeddingEnabled {
				semanticKids = append(semanticKids, kid)
			}
		}
		modelKey = ""
	}
	if embedder == nil || len(semanticKids) == 0 {
		return graphHitsFromLexical(lexNodes, limit), nil
	}

	embedRows, err := repo.ListNodeEmbeddings(ctx, semanticKids, modelKey)
	if err != nil {
		return nil, err
	}
	if len(embedRows) == 0 {
		return graphHitsFromLexical(lexNodes, limit), nil
	}

	lexResults := graphLexicalResults(lexNodes)
	inputs := graphEmbeddingInputs(embedRows)
	combined, err := textgraphsvc.SemanticSearch(ctx, embedder, query, inputs, lexResults, limit, 0.6, 0.4)
	if err != nil {
		return graphHitsFromLexical(lexNodes, limit), nil
	}

	nodeByID := map[string]graphrepo.Node{}
	for _, n := range lexNodes {
		nodeByID[n.ID.String()] = n
	}
	for _, row := range embedRows {
		if _, ok := nodeByID[row.NodeID.String()]; ok {
			continue
		}
		nodeByID[row.NodeID.String()] = graphrepo.Node{
			ID:          row.NodeID,
			KnowledgeID: row.KnowledgeID,
			Label:       row.Label,
			Name:        row.Name,
			Properties:  row.Properties,
		}
	}

	out := make([]GraphNodeSearchHit, 0, len(combined))
	for _, r := range combined {
		n, ok := nodeByID[r.NodeID]
		if !ok {
			continue
		}
		out = append(out, graphNodeHit(n, r.Score, true))
	}
	if len(out) == 0 {
		return graphHitsFromLexical(lexNodes, limit), nil
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func resolveGraphSemanticSearch(
	ctx context.Context,
	q *db.Queries,
	knowledgeIDs []uuid.UUID,
) (enabledIDs []uuid.UUID, embedder textgraphsvc.Embedder, modelKey string, err error) {
	if q == nil {
		return nil, nil, "", nil
	}
	for _, kid := range knowledgeIDs {
		k, err := q.GetKnowledgeByID(ctx, kid)
		if err != nil {
			return nil, nil, "", fmt.Errorf("load knowledge %s: %w", kid, err)
		}
		cfg := graphsvc.ParseConfig(k.GraphConfig)
		if !cfg.EntityEmbeddingEnabled {
			continue
		}
		if embedder == nil {
			spec, err := embedding.ResolveForKnowledge(ctx, q, k)
			if err != nil {
				return nil, nil, "", err
			}
			emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
			if emb == nil {
				continue
			}
			embedder = graphQueryEmbedder{emb: emb}
			modelKey = spec.StorageKey
		}
		enabledIDs = append(enabledIDs, kid)
	}
	return enabledIDs, embedder, modelKey, nil
}

type graphQueryEmbedder struct {
	emb *llmgateway.BifrostEmbedder
}

func (g graphQueryEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	if g.emb == nil {
		return nil, fmt.Errorf("embedder not configured")
	}
	v, err := g.emb.Embed(ctx, text)
	if err != nil {
		return nil, err
	}
	return v.Slice(), nil
}

func graphLexicalResults(nodes []graphrepo.Node) []textgraphsvc.SearchResult {
	out := make([]textgraphsvc.SearchResult, 0, len(nodes))
	for i, n := range nodes {
		out = append(out, textgraphsvc.SearchResult{
			NodeID: n.ID.String(),
			Name:   n.Name,
			Label:  n.Label,
			Rank:   i + 1,
		})
	}
	return out
}

func graphEmbeddingInputs(rows []graphrepo.NodeEmbeddingRow) []textgraphsvc.SearchInput {
	out := make([]textgraphsvc.SearchInput, 0, len(rows))
	for _, row := range rows {
		emb := make([]float32, len(row.Embedding))
		for i, v := range row.Embedding {
			emb[i] = float32(v)
		}
		out = append(out, textgraphsvc.SearchInput{
			NodeID:     row.NodeID.String(),
			Name:       row.Name,
			Label:      row.Label,
			Properties: string(row.Properties),
			Embedding:  emb,
		})
	}
	return out
}

func graphHitsFromLexical(nodes []graphrepo.Node, limit int) []GraphNodeSearchHit {
	if limit > len(nodes) {
		limit = len(nodes)
	}
	out := make([]GraphNodeSearchHit, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, graphNodeHit(nodes[i], 0, false))
	}
	return out
}

func graphNodeHit(n graphrepo.Node, score float64, semantic bool) GraphNodeSearchHit {
	props := json.RawMessage(nil)
	if len(n.Properties) > 0 {
		props = json.RawMessage(n.Properties)
	}
	return GraphNodeSearchHit{
		ID:          n.ID,
		KnowledgeID: n.KnowledgeID,
		Label:       n.Label,
		Name:        n.Name,
		Properties:  props,
		Score:       score,
		Semantic:    semantic,
	}
}
