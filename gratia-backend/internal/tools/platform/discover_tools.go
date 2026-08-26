package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/db"
	"gratia/internal/platformassist"
)

func init() {
	register("tools.discover", actionDiscoverTools)
}

func actionDiscoverTools(ctx context.Context, q *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, q); err != nil {
		return "", err
	}
	var p struct {
		AgentID        string `json:"agent_id"`
		AgentIndicator string `json:"agent_indicator"`
		Query          string `json:"query"`
		TopK           *int   `json:"top_k"`
	}
	if err := json.Unmarshal(emptyArgs(args), &p); err != nil {
		return "", err
	}
	query := strings.TrimSpace(p.Query)
	if query == "" {
		return "", fmt.Errorf("query is required")
	}
	lookup := strings.TrimSpace(p.AgentIndicator)
	if lookup == "" {
		lookup = platformassist.Indicator
	}
	agent, err := resolveAgent(ctx, q, p.AgentID, lookup)
	if err != nil {
		return "", err
	}
	rows, err := q.ListEffectiveToolsForAgent(ctx, agent.ID)
	if err != nil {
		return "", fmt.Errorf("list tools: %w", err)
	}
	metas := make([]contextpolicy.ToolMeta, len(rows))
	for i, row := range rows {
		desc := ""
		if row.Description.Valid {
			desc = row.Description.String
		}
		metas[i] = contextpolicy.ToolMeta{Name: row.Name, Description: desc}
	}
	pol, err := contextpolicy.Parse(agent.ContextPolicy)
	if err != nil {
		return "", err
	}
	if pol.ToolRetrieval == contextpolicy.ToolRetrievalOff {
		pol.ToolRetrieval = contextpolicy.ToolRetrievalSemantic
	}
	if p.TopK != nil && *p.TopK > 0 {
		pol.ToolTopK = *p.TopK
	}
	always := map[string]struct{}{
		"gm_list_platform_actions": {},
		"gm_discover_tools":        {},
	}
	idxs := contextpolicy.FilterTools(metas, query, pol, always)
	type hit struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		ToolType    string `json:"toolType"`
	}
	out := make([]hit, 0, len(idxs))
	for _, i := range idxs {
		row := rows[i]
		desc := ""
		if row.Description.Valid {
			desc = truncate(row.Description.String, 240)
		}
		out = append(out, hit{
			Name:        row.Name,
			Description: desc,
			ToolType:    row.ToolType,
		})
	}
	return encodeJSON(map[string]any{
		"ok":        true,
		"agentId":   agent.ID.String(),
		"query":     query,
		"topK":      pol.ToolTopK,
		"total":     len(rows),
		"matched":   len(out),
		"tools":     out,
		"note":      "Discovery lists permitted tools; schemas are injected on the next turn via Tool RAG policy.",
	})
}
