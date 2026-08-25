package agentrun

import (
	"context"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/observability"
	"gratia/internal/repository/graphrepo"
	"gratia/internal/retrieval"
	"gratia/internal/tools"
	"gratia/internal/tools/platform"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

// runDelegatedLeaf executes a child agent with its own RAG, system prompt, and tools.
func runDelegatedLeaf(ctx context.Context, queries *db.Queries, child db.GratiaAgent, query string) (*schema.Message, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		query = "execute"
	}

	displayName := strings.TrimSpace(child.Name)
	if displayName == "" {
		displayName = child.Indicator
	}
	ctx, span := observability.StartSpan(ctx, "Sub-agent: "+displayName,
		attribute.String("langfuse.trace.name", "Sub-agent: "+displayName),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("subagent.name", displayName),
		attribute.String("subagent.indicator", child.Indicator),
	)
	defer span.End()
	observability.AnnotateObservationIO(span, query, "")

	store := memory.NewSliceMessageStore([]*schema.Message{{
		Role:    schema.User,
		Content: query,
	}})
	result, err := runLeaf(ctx, queries, child, Options{
		SessionID: uuid.Nil,
		Store:     store,
	}, nil)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	if result.Message != nil && strings.TrimSpace(result.Message.Content) != "" {
		observability.AnnotateObservationIO(span, query, result.Message.Content)
	}
	return result.Message, nil
}

func extractDelegateQuery(msgs []*schema.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == schema.User && strings.TrimSpace(msgs[i].Content) != "" {
			return msgs[i].Content
		}
	}
	return ""
}

// BuildToolset assembles tools for an agent run.
//
//   - retriever may be nil; when present, search_knowledge is added for RAG.
//   - delegateIDs lists child agents (supervisor only); leaf agents pass nil.
//   - runID is used for graph mutation idempotency (may be uuid.Nil).
func BuildToolset(
	ctx context.Context,
	queries *db.Queries,
	primary db.GratiaAgent,
	retriever *retrieval.EinoHybridRetriever,
	delegateIDs []uuid.UUID,
	runID uuid.UUID,
) ([]agents.Tool, map[string]*agents.SubAgent) {
	toolList := []agents.Tool{}
	subAgents := map[string]*agents.SubAgent{}

	if retriever != nil {
		toolList = append(toolList, tools.DefaultSearchTool(queries, retriever))
	}

	_, graphIDs, err := graphsvc.PartitionKnowledgeIDs(ctx, queries, primary.KnowledgeIds)
	if err == nil && len(graphIDs) > 0 && db.Pool != nil {
		write := anyGraphWriteEnabled(ctx, queries, graphIDs)
		repo := graphrepo.New(db.Pool)
		toolList = append(toolList, tools.GraphTools(tools.GraphToolDeps{
			Queries:    queries,
			Repo:       repo,
			AgentID:    primary.ID,
			RunID:      runID,
			GraphIDs:   graphIDs,
			WriteGraph: write,
		})...)
	}

	if queries != nil {
		assignedTools, err := queries.ListEffectiveToolsForAgent(ctx, primary.ID)
		if err == nil {
			for _, row := range assignedTools {
				var tool agents.Tool
				var buildErr error
				switch row.ToolType {
				case "mcp":
					tool, buildErr = tools.MCPTool(ctx, queries, row)
				case "platform":
					tool, buildErr = platform.PlatformTool(ctx, queries, row)
				default:
					continue
				}
				if buildErr != nil {
					continue
				}
				toolList = append(toolList, tool)
			}
		}
	}

	if len(delegateIDs) == 0 {
		return toolList, subAgents
	}

	seenToolNames := map[string]struct{}{}

	for _, childID := range delegateIDs {
		if childID == primary.ID {
			continue
		}
		sibling, err := queries.GetAgentByID(ctx, childID)
		if err != nil || !sibling.Enabled {
			continue
		}
		child := sibling
		toolName := agents.CallAgentToolNameForAgent(child.Name, child.Indicator)
		if _, exists := seenToolNames[toolName]; exists {
			toolName = agents.CallAgentToolName(
				agents.DelegateToolSlug(child.Name, child.Indicator) + "_" + agents.DelegateToolSlug("", child.Indicator),
			)
		}
		seenToolNames[toolName] = struct{}{}

		description := agents.DelegateToolDescription(child.Name, agentDomainSummary(child))
		subAgents[toolName] = &agents.SubAgent{
			Indicator: child.Indicator,
			Name:      child.Name,
			Prompt:    child.SystemPrompt.String,
			Run: func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
				return runDelegatedLeaf(ctx, queries, child, extractDelegateQuery(msgs))
			},
		}
		toolList = append(toolList, tools.DefaultCallAgentTool(toolName, description, subAgents[toolName].Run))
	}

	return toolList, subAgents
}

func agentDomainSummary(agent db.GratiaAgent) string {
	if agent.Description.Valid {
		if s := strings.TrimSpace(agent.Description.String); s != "" {
			return s
		}
	}
	if agent.SystemPrompt.Valid {
		if s := strings.TrimSpace(agent.SystemPrompt.String); s != "" {
			return s
		}
	}
	return ""
}

func anyGraphWriteEnabled(ctx context.Context, q *db.Queries, graphIDs []uuid.UUID) bool {
	for _, id := range graphIDs {
		k, err := q.GetKnowledgeByID(ctx, id)
		if err == nil && k.GraphWriteEnabled {
			return true
		}
	}
	return false
}

func enrichSystemPromptWithGraph(ctx context.Context, q *db.Queries, base string, agent db.GratiaAgent) string {
	_, graphIDs, err := graphsvc.PartitionKnowledgeIDs(ctx, q, agent.KnowledgeIds)
	if err != nil || len(graphIDs) == 0 {
		return base
	}
	var b strings.Builder
	if strings.TrimSpace(base) != "" {
		b.WriteString(strings.TrimSpace(base))
		b.WriteString("\n\n")
	}
	b.WriteString("Linked graph memories:\n")
	for _, id := range graphIDs {
		k, err := q.GetKnowledgeByID(ctx, id)
		if err != nil {
			continue
		}
		b.WriteString("- ")
		b.WriteString(k.Name)
		cfg := graphsvc.ParseConfig(k.GraphConfig)
		if cfg.SchemaHint != "" {
			b.WriteString(" (")
			b.WriteString(cfg.SchemaHint)
			b.WriteString(")")
		}
		b.WriteString("\n")
	}
	b.WriteString("Use search_graph_nodes and traverse_graph to query graph memory.")
	return b.String()
}
