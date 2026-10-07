package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/db"
	"gratia/internal/platformassist"
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

func init() {
	register("tools.discover", actionDiscoverTools)
}

func crossAgentDiscoverRequiredPermission(context.Context) string {
	return rbac.PermUIAdminAccess
}

func actionDiscoverTools(ctx context.Context, q *db.Queries, args json.RawMessage) (string, error) {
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

	target, crossAgent, err := resolveDiscoverTarget(ctx, q, p.AgentID, p.AgentIndicator)
	if err != nil {
		return "", err
	}
	if crossAgent {
		// Cross-agent discovery is intentionally stricter than the caller's
		// tools.read action permission; do not inherit the action permission
		// context used by nested requireAdmin checks.
		if err := requirePerm(ctx, q, crossAgentDiscoverRequiredPermission(ctx)); err != nil {
			return "", fmt.Errorf("cross-agent discover requires admin: %w", err)
		}
	}

	rows, err := q.ListEffectiveToolsForAgent(ctx, target.ID)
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
	pol, err := contextpolicy.Parse(target.ContextPolicy)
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
		agents.DiscoverToolsName:   {},
	}
	idxs := contextpolicy.FilterTools(metas, query, pol, always)
	type hit struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		ToolType    string `json:"toolType"`
	}
	matched := make([]hit, 0, len(idxs))
	injectable := make([]hit, 0, len(idxs))
	for _, i := range idxs {
		row := rows[i]
		desc := ""
		if row.Description.Valid {
			desc = truncate(row.Description.String, 240)
		}
		h := hit{Name: row.Name, Description: desc, ToolType: row.ToolType}
		matched = append(matched, h)
		if !agents.IsDiscoverToolName(row.Name) && row.Name != "gm_list_platform_actions" {
			injectable = append(injectable, h)
		}
	}
	return encodeJSON(map[string]any{
		"ok":         true,
		"agentId":    target.ID.String(),
		"indicator":  target.Indicator,
		"query":      query,
		"topK":       pol.ToolTopK,
		"total":      len(rows),
		"matched":    len(matched),
		"tools":      matched,
		"injectable": injectable,
		"note":       "Runtime injects injectable schemas into this run after this tool returns (Tool RAG mid-run).",
	})
}

// resolveDiscoverTarget picks the agent whose effective catalog to search.
// Self (omit target, or target == run agent) does not require admin.
// Explicit other agent requires admin (checked by caller).
func resolveDiscoverTarget(ctx context.Context, q *db.Queries, idStr, indicator string) (agent db.GratiaAgent, crossAgent bool, err error) {
	scope, hasScope := agents.ToolInvocationScopeFromContext(ctx)
	idStr = strings.TrimSpace(idStr)
	indicator = strings.TrimSpace(indicator)

	if idStr == "" && indicator == "" {
		if hasScope && scope.AgentID != uuid.Nil {
			a, gerr := q.GetAgentByID(ctx, scope.AgentID)
			if gerr != nil {
				return db.GratiaAgent{}, false, fmt.Errorf("run agent not found")
			}
			return a, false, nil
		}
		// Fallback: platform assistant catalog inspection.
		a, rerr := resolveAgent(ctx, q, "", platformassist.Indicator)
		if rerr != nil {
			return db.GratiaAgent{}, false, rerr
		}
		cross := !hasScope || scope.AgentID != a.ID
		return a, cross, nil
	}

	a, rerr := resolveAgent(ctx, q, idStr, indicator)
	if rerr != nil {
		return db.GratiaAgent{}, false, rerr
	}
	if hasScope && scope.AgentID != uuid.Nil && scope.AgentID == a.ID {
		return a, false, nil
	}
	return a, true, nil
}
