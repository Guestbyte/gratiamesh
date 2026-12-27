package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
)

type llmAgentRefResponse struct {
	ID        string `json:"id"`
	Indicator string `json:"indicator"`
	Name      string `json:"name"`
	AgentType string `json:"agent_type"`
	Enabled   bool   `json:"enabled"`
}

type llmKnowledgeRefResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type llmReferencesResponse struct {
	Agents         []llmAgentRefResponse     `json:"agents"`
	Knowledge      []llmKnowledgeRefResponse `json:"knowledge"`
	Pools          []llmPoolRefResponse      `json:"pools"`
	AgentCount     int64                     `json:"agent_count"`
	KnowledgeCount int64                     `json:"knowledge_count"`
	PoolCount      int64                     `json:"pool_count"`
	CanDelete      bool                      `json:"can_delete"`
}

// LLMReferences lists agents and knowledge collections linked to an LLM.
func LLMReferences(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)

	if _, err := queries.GetLLMByID(ctx, id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	resp, err := buildLLMReferences(ctx, queries, id)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_references", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func buildLLMReferences(ctx context.Context, q *db.Queries, llmID uuid.UUID) (llmReferencesResponse, error) {
	llmRef := uuid.NullUUID{UUID: llmID, Valid: true}

	agentCount, err := q.CountAgentsUsingLLM(ctx, llmRef)
	if err != nil {
		return llmReferencesResponse{}, err
	}
	knowledgeCount, err := q.CountKnowledgeUsingLLM(ctx, llmRef)
	if err != nil {
		return llmReferencesResponse{}, err
	}

	agents, err := q.ListAgentsForLLM(ctx, llmRef)
	if err != nil {
		return llmReferencesResponse{}, err
	}
	knowledge, err := q.ListKnowledgeForLLM(ctx, llmRef)
	if err != nil {
		return llmReferencesResponse{}, err
	}

	pools, err := findPoolsReferencingLLM(ctx, q, llmID)
	if err != nil {
		return llmReferencesResponse{}, err
	}
	if pools == nil {
		pools = []llmPoolRefResponse{}
	}
	poolCount := int64(len(pools))
	out := llmReferencesResponse{
		Agents:         make([]llmAgentRefResponse, 0, len(agents)),
		Knowledge:      make([]llmKnowledgeRefResponse, 0, len(knowledge)),
		Pools:          pools,
		AgentCount:     agentCount,
		KnowledgeCount: knowledgeCount,
		PoolCount:      poolCount,
		CanDelete:      agentCount == 0 && knowledgeCount == 0 && poolCount == 0,
	}
	for _, a := range agents {
		out.Agents = append(out.Agents, llmAgentRefResponse{
			ID:        a.ID.String(),
			Indicator: a.Indicator,
			Name:      a.Name,
			AgentType: a.AgentType,
			Enabled:   a.Enabled,
		})
	}
	for _, k := range knowledge {
		out.Knowledge = append(out.Knowledge, llmKnowledgeRefResponse{
			ID:   k.ID.String(),
			Name: k.Name,
		})
	}
	return out, nil
}

func loadLLMReferenceCounts(ctx context.Context) (map[uuid.UUID]int64, map[uuid.UUID]int64, error) {
	agentCounts := make(map[uuid.UUID]int64)
	knowledgeCounts := make(map[uuid.UUID]int64)

	rows, err := db.Pool.Query(ctx,
		`SELECT llm_id, COUNT(*)::bigint FROM gratia.agents WHERE llm_id IS NOT NULL GROUP BY llm_id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return nil, nil, err
		}
		agentCounts[id] = n
	}
	rows.Close()

	rows2, err := db.Pool.Query(ctx,
		`SELECT embedding_llm_id, COUNT(*)::bigint FROM gratia.knowledge WHERE embedding_llm_id IS NOT NULL GROUP BY embedding_llm_id`)
	if err != nil {
		return nil, nil, err
	}
	for rows2.Next() {
		var id uuid.UUID
		var n int64
		if err := rows2.Scan(&id, &n); err != nil {
			rows2.Close()
			return nil, nil, err
		}
		knowledgeCounts[id] = n
	}
	rows2.Close()

	return agentCounts, knowledgeCounts, nil
}
