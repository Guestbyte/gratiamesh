package agentrun

import (
	"context"
	"fmt"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/retrieval"
	"gratia/internal/tools"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// BuildToolset assembles the list of tools (RAG + sub-agent callers) and
// the matching SubAgent map for a primary agent.
//
//   - retriever may be nil; when present, the default RAG search tool is added.
//   - Every OTHER enabled agent becomes a callable sub-agent so the primary
//     can delegate ("call_agent <indicator>") instead of answering itself.
//
// Returning both slices/maps together keeps the call sites in runner.go
// linear: one helper, two results, no implicit ordering between them.
func BuildToolset(ctx context.Context, queries *db.Queries, primaryID uuid.UUID, retriever *retrieval.EinoHybridRetriever) ([]agents.Tool, map[string]*agents.SubAgent) {
	toolList := []agents.Tool{}
	subAgents := map[string]*agents.SubAgent{}

	if retriever != nil {
		toolList = append(toolList, tools.DefaultSearchTool(queries, retriever))
	}

	siblings, _ := queries.ListAgents(ctx, db.ListAgentsParams{Limit: 100, Offset: 0})
	for _, sibling := range siblings {
		if sibling.ID == primaryID || !sibling.Enabled {
			continue
		}
		indicator := sibling.Indicator
		oa := sibling
		subAgents[indicator] = &agents.SubAgent{
			Indicator: indicator,
			Prompt:    oa.SystemPrompt.String,
			Run: func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
				m := BuildChatModel(ctx, queries, oa)
				if m == nil {
					return &schema.Message{
						Role:    schema.Assistant,
						Content: fmt.Sprintf("[Sub-agent %s: no llm configured]", indicator),
					}, nil
				}
				return m.Generate(ctx, msgs)
			},
		}
		toolList = append(toolList, tools.DefaultCallAgentTool(indicator, subAgents[indicator].Run))
	}
	return toolList, subAgents
}
