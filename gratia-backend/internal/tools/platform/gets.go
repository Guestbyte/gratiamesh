package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/sandbox/operator"

	"github.com/google/uuid"
)

func init() {
	register("agents.get", actionGetAgent)
	register("llms.get", actionGetLLM)
	register("knowledge.get", actionGetKnowledge)
	register("sandboxes.get", actionGetSandbox)
	register("sandboxes.logs", actionSandboxLogs)
}

func actionGetAgent(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID        string `json:"id"`
		Indicator string `json:"indicator"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	var agent db.GratiaAgent
	var err error
	switch {
	case strings.TrimSpace(params.ID) != "":
		id, perr := uuid.Parse(strings.TrimSpace(params.ID))
		if perr != nil {
			return "", fmt.Errorf("invalid id")
		}
		agent, err = queries.GetAgentByID(ctx, id)
	case strings.TrimSpace(params.Indicator) != "":
		agent, err = queries.GetAgentByIndicator(ctx, strings.TrimSpace(params.Indicator))
	default:
		return "", fmt.Errorf("provide id or indicator")
	}
	if err != nil {
		return "", fmt.Errorf("agent not found")
	}
	out := map[string]interface{}{
		"id":              agent.ID.String(),
		"indicator":       agent.Indicator,
		"name":            agent.Name,
		"agentType":       agent.AgentType,
		"enabled":         agent.Enabled,
		"chatMemoryLimit": agent.ChatMemoryLimit,
		"ragMode":         agent.RagMode,
		"knowledgeIds":    uuidStrings(agent.KnowledgeIds),
	}
	if agent.LLMID.Valid {
		out["llmId"] = agent.LLMID.UUID.String()
	}
	if agent.Description.Valid {
		out["description"] = agent.Description.String
	}
	if agent.SystemPrompt.Valid {
		out["systemPrompt"] = truncate(agent.SystemPrompt.String, 2000)
	}
	if agent.UpdatedAt.Valid {
		out["updatedAt"] = agent.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return encodeJSON(out)
}

func actionGetLLM(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	var llm db.GratiaLLM
	var err error
	switch {
	case strings.TrimSpace(params.ID) != "":
		id, perr := uuid.Parse(strings.TrimSpace(params.ID))
		if perr != nil {
			return "", fmt.Errorf("invalid id")
		}
		llm, err = queries.GetLLMByID(ctx, id)
	case strings.TrimSpace(params.Name) != "":
		llm, err = queries.GetLLMByName(ctx, strings.TrimSpace(params.Name))
	default:
		return "", fmt.Errorf("provide id or name")
	}
	if err != nil {
		return "", fmt.Errorf("llm not found")
	}
	out := map[string]interface{}{
		"id":        llm.ID.String(),
		"name":      llm.Name,
		"provider":  llm.Provider,
		"modelName": llm.ModelName,
		"enabled":   llm.Enabled,
		"hasApiKey": llm.APIKey.Valid && llm.APIKey.String != "",
	}
	if llm.BaseURL.Valid && llm.BaseURL.String != "" {
		out["baseUrl"] = llm.BaseURL.String
	}
	if llm.UpdatedAt.Valid {
		out["updatedAt"] = llm.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return encodeJSON(out)
}

func actionGetKnowledge(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	var k db.GratiaKnowledge
	var err error
	if strings.TrimSpace(params.ID) != "" {
		id, perr := uuid.Parse(strings.TrimSpace(params.ID))
		if perr != nil {
			return "", fmt.Errorf("invalid id")
		}
		k, err = queries.GetKnowledgeByID(ctx, id)
	} else if strings.TrimSpace(params.Name) != "" {
		// Resolve by scanning recent list (no GetKnowledgeByName in queries).
		rows, lerr := queries.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: maxListLimit, Offset: 0})
		if lerr != nil {
			return "", lerr
		}
		want := strings.TrimSpace(params.Name)
		found := false
		for _, row := range rows {
			if row.Name == want {
				k = row
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("knowledge not found")
		}
	} else {
		return "", fmt.Errorf("provide id or name")
	}
	if err != nil {
		return "", fmt.Errorf("knowledge not found")
	}
	out := map[string]interface{}{
		"id":         k.ID.String(),
		"name":       k.Name,
		"sourceType": k.SourceType,
		"status":     k.Status,
	}
	if k.Description.Valid {
		out["description"] = k.Description.String
	}
	if k.LastError.Valid && k.LastError.String != "" {
		out["lastError"] = truncate(k.LastError.String, 500)
	}
	if k.UpdatedAt.Valid {
		out["updatedAt"] = k.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return encodeJSON(out)
}

func actionGetSandbox(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	var s db.GratiaSandbox
	var err error
	switch {
	case strings.TrimSpace(params.ID) != "":
		id, perr := uuid.Parse(strings.TrimSpace(params.ID))
		if perr != nil {
			return "", fmt.Errorf("invalid id")
		}
		s, err = queries.GetSandboxByID(ctx, id)
	case strings.TrimSpace(params.Name) != "":
		s, err = queries.GetSandboxByName(ctx, strings.TrimSpace(params.Name))
	default:
		return "", fmt.Errorf("provide id or name")
	}
	if err != nil {
		return "", fmt.Errorf("sandbox not found")
	}
	out := map[string]interface{}{
		"id":              s.ID.String(),
		"name":            s.Name,
		"runtimeLanguage": s.RuntimeLanguage,
		"status":          s.Status,
		"published":       len(s.PublishedSnapshot) > 0,
	}
	if s.InternalBaseURL.Valid {
		out["internalBaseUrl"] = s.InternalBaseURL.String
	}
	if s.MCPServerID.Valid {
		out["mcpServerId"] = s.MCPServerID.UUID.String()
	}
	if s.UpdatedAt.Valid {
		out["updatedAt"] = s.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return encodeJSON(out)
}

func actionSandboxLogs(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Tail int    `json:"tail"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	op := operator.Default()
	if !op.Enabled() {
		return "", fmt.Errorf("sandbox operator disabled")
	}
	var s db.GratiaSandbox
	var err error
	switch {
	case strings.TrimSpace(params.ID) != "":
		id, perr := uuid.Parse(strings.TrimSpace(params.ID))
		if perr != nil {
			return "", fmt.Errorf("invalid id")
		}
		s, err = queries.GetSandboxByID(ctx, id)
	case strings.TrimSpace(params.Name) != "":
		s, err = queries.GetSandboxByName(ctx, strings.TrimSpace(params.Name))
	default:
		return "", fmt.Errorf("provide id or name")
	}
	if err != nil {
		return "", fmt.Errorf("sandbox not found")
	}
	tail := int64(100)
	if params.Tail > 0 {
		tail = int64(params.Tail)
	}
	if tail > 500 {
		tail = 500
	}
	internalURL := ""
	if s.InternalBaseURL.Valid {
		internalURL = s.InternalBaseURL.String
	}
	cfg := operator.ParseDeployConfig(s.Config, s.Name, internalURL, s.RuntimeLanguage)
	logs, err := op.Logs(ctx, cfg.K8sName, tail)
	if err != nil {
		return "", err
	}
	return encodeJSON(map[string]interface{}{
		"sandboxId":   s.ID.String(),
		"sandboxName": s.Name,
		"k8sName":     cfg.K8sName,
		"tail":        tail,
		"logs":        truncate(logs, 12000),
	})
}

const timeRFC3339 = "2006-01-02T15:04:05Z07:00"

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
