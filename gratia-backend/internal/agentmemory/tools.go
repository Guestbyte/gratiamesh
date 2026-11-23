package agentmemory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/tools"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

var allowedToolNames = map[string]struct{}{
	"memory_query":        {},
	"memory_write_page":   {},
	"memory_recent":       {},
	"memory_message_send": {},
	"memory_message_pop":  {},
}

// ToolsForAgent returns MCP-backed memory tools for ready memberships.
func ToolsForAgent(ctx context.Context, q *db.Queries, agentID uuid.UUID) ([]agents.Tool, error) {
	cfgRaw, err := q.GetMemoryConfig(ctx)
	if err != nil {
		return nil, err
	}
	cfg, err := ParseRuntimeConfig(cfgRaw)
	if err != nil || !cfg.Enabled {
		return nil, nil
	}
	rows, err := q.ListMemoriesForAgent(ctx, agentID)
	if err != nil {
		return nil, err
	}
	cred, err := q.GetAgentMemoryCredential(ctx, agentID)
	if err != nil {
		return nil, nil
	}
	if cred.Status != "ready" || len(cred.APIKeyEnc) == 0 {
		return nil, nil
	}
	token, err := webhooks.DecryptSecret(cred.APIKeyEnc)
	if err != nil {
		return nil, err
	}
	mcpURL := MCPURL(cfg.BackendURL)
	serverCfg, _ := json.Marshal(map[string]string{
		"auth_type":   "bearer",
		"auth_secret": token,
	})

	var out []agents.Tool
	for _, mem := range rows {
		project := mem.BackendProject.String
		if !mem.BackendProject.Valid || project == "" {
			project = "memory-" + mem.Slug
		}
		workspace := strings.TrimSpace(mem.BackendWorkspace)
		if workspace == "" {
			workspace = "default"
		}
		memoryID := mem.MemoryID
		memoryIDStr := memoryID.String()
		memoryName := mem.Name
		canWrite := mem.Access == "write"
		writeBudget := int(mem.WriteBudgetPerRun)
		registerWriteBudget(ctx, memoryID, writeBudget)

		toolNames := []string{"memory_query", "memory_write_page", "memory_recent", "memory_message_send", "memory_message_pop"}
		for _, tn := range toolNames {
			if _, ok := allowedToolNames[tn]; !ok {
				continue
			}
			if !canWrite && (tn == "memory_write_page" || tn == "memory_message_send" || tn == "memory_message_pop") {
				continue
			}
			name := fmt.Sprintf("%s__%s", tn, mem.Slug)
			ws, proj := workspace, project
			mid, mname := memoryIDStr, memoryName
			memSlug := mem.Slug
			budget := writeBudget
			desc := memoryToolDescription(tn, mname, mem.Slug)
			out = append(out, agents.Tool{
				Name:        name,
				Description: desc,
				Parameters:  memoryToolSchema(mid, mem.Slug),
				Run: func(ctx context.Context, args json.RawMessage) (string, error) {
					if isMemoryWriteTool(tn) {
						if err := consumeWriteBudget(ctx, memoryID, memSlug, budget); err != nil {
							return "", err
						}
					}
					ctx = agents.WithToolExecMeta(ctx, agents.ToolExecMeta{Backend: "memory", MCPCommand: tn})
					payload, err := injectMemoryScope(args, mid, ws, proj)
					if err != nil {
						return "", err
					}
					text, err := tools.InvokeMCPToolAtURLWithConfig(ctx, mcpURL, tn, payload, 60000, serverCfg)
					if err != nil {
						return "", err
					}
					return WrapUntrusted(mname, tn, text), nil
				},
			})
		}
	}
	return out, nil
}

func memoryToolDescription(baseName, memoryName, slug string) string {
	switch baseName {
	case "memory_query":
		return fmt.Sprintf("Search team-shared memory %q (%s) for stored pages and notes. Prefer this for client/project facts (e.g. ACME). If hits contain the answer, stop and reply from snippets.", memoryName, slug)
	case "memory_recent":
		return fmt.Sprintf("List recent pages in shared memory %q (%s). Use when the user asks what was stored recently.", memoryName, slug)
	case "memory_write_page":
		return fmt.Sprintf("Write or update a page in shared memory %q (%s). Write access only.", memoryName, slug)
	default:
		return fmt.Sprintf("Shared agent memory %q (%s): %s", memoryName, slug, baseName)
	}
}

func memoryToolSchema(memoryID, slug string) map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"memory_id": map[string]interface{}{
				"type":        "string",
				"enum":        []string{memoryID},
				"description": "Bound memory (server-enforced)",
			},
			"query":   map[string]interface{}{"type": "string"},
			"path":    map[string]interface{}{"type": "string"},
			"body":    map[string]interface{}{"type": "string"},
			"message": map[string]interface{}{"type": "string"},
		},
		"required": []string{"memory_id"},
	}
}

func injectMemoryScope(args json.RawMessage, memoryID, workspace, project string) (json.RawMessage, error) {
	var m map[string]interface{}
	if len(args) > 0 {
		if err := json.Unmarshal(args, &m); err != nil {
			return nil, err
		}
	} else {
		m = map[string]interface{}{}
	}
	if got, _ := m["memory_id"].(string); strings.TrimSpace(got) != "" && got != memoryID {
		return nil, fmt.Errorf("memory_id not allowed for this agent")
	}
	m["memory_id"] = memoryID
	m["workspace"] = workspace
	m["project"] = project
	return json.Marshal(m)
}
