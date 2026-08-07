package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/agents/memory"
	"gratia/internal/observability"
	"gratia/internal/retrieval"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

type ToolFunc func(ctx context.Context, args json.RawMessage) (string, error)

type Tool struct {
	Name        string
	Description string
	Parameters  map[string]interface{}
	Run         ToolFunc
}

type SupervisorConfig struct {
	AgentID      uuid.UUID
	AgentName    string
	SystemPrompt string
	Tools        []Tool
	SubAgents    map[string]*SubAgent
	MessageStore memory.Store
	Retriever    *retrieval.EinoHybridRetriever
	ChatModel    model.ToolCallingChatModel
	// RagMode controls pre-inject retrieval (always / tool_only / auto).
	RagMode string
	// MaxToolIters caps ReAct-style tool rounds on leaf agents (default 10).
	MaxToolIters int
}

type SubAgent struct {
	Indicator string
	Name      string
	Prompt    string
	Run       func(ctx context.Context, messages []*schema.Message) (*schema.Message, error)
}

type SupervisorGraph struct {
	config SupervisorConfig
}

func NewSupervisorGraph(config SupervisorConfig) *SupervisorGraph {
	return &SupervisorGraph{config: config}
}

type SupervisorInput struct {
	SessionID uuid.UUID
	UserQuery string
}

type SupervisorOutput struct {
	Message         *schema.Message
	ToolCalls       []schema.ToolCall
	CalledAgent     string
	CalledAgentName string
	KnowledgeIDs    []string
	KnowledgeHits   []KnowledgeHit
}

func (g *SupervisorGraph) Invoke(ctx context.Context, input SupervisorInput) (*SupervisorOutput, error) {
	msgs, err := g.config.MessageStore.GetMessages(ctx, input.SessionID, 20)
	if err != nil {
		return nil, fmt.Errorf("load memory: %w", err)
	}

	// User turn is persisted by the handler (with optional vision attachments).
	if strings.TrimSpace(input.UserQuery) != "" {
		msgs = append(msgs, &schema.Message{
			Role:    schema.User,
			Content: input.UserQuery,
		})
	}

	if g.config.SystemPrompt != "" {
		sys := &schema.Message{
			Role:    schema.System,
			Content: g.config.SystemPrompt,
		}
		msgs = append([]*schema.Message{sys}, msgs...)
	}

	retrievalQuery := strings.TrimSpace(input.UserQuery)
	if retrievalQuery == "" {
		for i := len(msgs) - 1; i >= 0; i-- {
			if msgs[i].Role == schema.User && strings.TrimSpace(msgs[i].Content) != "" {
				retrievalQuery = msgs[i].Content
				break
			}
		}
	}

	if g.config.Retriever != nil && retrievalQuery != "" && ShouldPreInjectRAG(g.config.RagMode, retrievalQuery) {
		docs, err := g.config.Retriever.Retrieve(ctx, retrievalQuery)
		switch {
		case err != nil:
			log.Printf("[agents/supervisor] retrieval failed agent=%s query_chars=%d: %v",
				g.config.AgentID, len(retrievalQuery), err)
		case len(docs) == 0:
			log.Printf("[agents/supervisor] retrieval returned 0 chunks agent=%s query_chars=%d",
				g.config.AgentID, len(retrievalQuery))
		default:
			knowledgeIDs := make(map[string]int, 4)
			totalChars := 0
			for _, d := range docs {
				if d == nil {
					continue
				}
				totalChars += len(d.Content)
				if id, ok := knowledgeIDFromDocMeta(d); ok {
					knowledgeIDs[id]++
				}
			}
			// Attribute only collections with strong semantic signal — not every
			// weak RRF/trigram hit across all linked knowledges.
			RecordKnowledgeDocs(ctx, docs, KnowledgeViaPreinject, MinVectorScorePreinject)
			log.Printf("[agents/supervisor] retrieval ok agent=%s query_chars=%d docs=%d context_chars=%d knowledge_ids=%v attributed=%v",
				g.config.AgentID, len(retrievalQuery), len(docs), totalChars, knowledgeIDs, RunTraceFromContext(ctx).KnowledgeIDsCopy())
			ctxText := "Retrieved context:\n"
			for _, d := range docs {
				ctxText += "- " + d.Content + "\n"
			}
			msgs = append(msgs, &schema.Message{
				Role:    schema.System,
				Content: ctxText,
			})
		}
	}

	var out *SupervisorOutput
	var invokeErr error
	if g.config.ChatModel != nil {
		if len(g.config.SubAgents) > 0 {
			out, invokeErr = g.invokeWithRouting(ctx, msgs, retrievalQuery)
		} else {
			out, invokeErr = g.invokeLeaf(ctx, msgs)
		}
	} else {
		out = &SupervisorOutput{
			Message: &schema.Message{
				Role:    schema.Assistant,
				Content: "No LLM configured for this agent.",
			},
		}
	}
	if invokeErr != nil {
		return nil, invokeErr
	}
	if out != nil {
		if hits := RunTraceFromContext(ctx).KnowledgeHitsCopy(); len(hits) > 0 {
			ids := make([]string, len(hits))
			for i, h := range hits {
				ids[i] = h.ID
			}
			out.KnowledgeIDs = ids
			out.KnowledgeHits = hits
		}
	}
	return out, nil
}

func (g *SupervisorGraph) invokeWithRouting(ctx context.Context, msgs []*schema.Message, userQuery string) (*SupervisorOutput, error) {
	supervisorName := strings.TrimSpace(g.config.AgentName)
	if supervisorName == "" {
		supervisorName = "supervisor"
	}

	routeCtx, routeSpan := observability.StartSpan(ctx, "Supervisor: routing decision",
		attribute.String("langfuse.trace.name", "Supervisor: "+supervisorName),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("supervisor.name", supervisorName),
		attribute.String("supervisor.available_subagents", subAgentSummary(g.config.SubAgents)),
	)
	defer routeSpan.End()

	if userQuery != "" {
		observability.AnnotateObservationIO(routeSpan, userQuery, "")
	}

	resp, err := g.config.ChatModel.Generate(routeCtx, msgs)
	if err != nil {
		routeSpan.RecordError(err)
		return nil, fmt.Errorf("model generate: %w", err)
	}

	if len(resp.ToolCalls) > 0 {
		tc := resp.ToolCalls[0]
		routeSpan.SetAttributes(
			attribute.String("supervisor.decision", "delegate"),
			attribute.String("supervisor.selected_tool", tc.Function.Name),
		)
		observability.AnnotateObservationIO(routeSpan, userQuery, tc.Function.Arguments)
		return g.handleToolCalls(routeCtx, resp, msgs)
	}

	routeSpan.SetAttributes(attribute.String("supervisor.decision", "direct_reply"))
	if resp != nil && strings.TrimSpace(resp.Content) != "" {
		observability.AnnotateObservationIO(routeSpan, userQuery, resp.Content)
	}
	return &SupervisorOutput{Message: resp}, nil
}

func subAgentSummary(subAgents map[string]*SubAgent) string {
	if len(subAgents) == 0 {
		return ""
	}
	parts := make([]string, 0, len(subAgents))
	for toolName, sub := range subAgents {
		name := strings.TrimSpace(sub.Name)
		if name == "" {
			name = sub.Indicator
		}
		parts = append(parts, name+" ["+toolName+"]")
	}
	return strings.Join(parts, "; ")
}

func (g *SupervisorGraph) invokeLeaf(ctx context.Context, msgs []*schema.Message) (*SupervisorOutput, error) {
	resp, err := g.config.ChatModel.Generate(ctx, msgs)
	if err != nil {
		return nil, fmt.Errorf("model generate: %w", err)
	}
	if len(resp.ToolCalls) == 0 {
		return &SupervisorOutput{Message: resp}, nil
	}
	out, err := g.handleToolCalls(ctx, resp, msgs)
	if err != nil {
		return nil, err
	}
	out.ToolCalls = nil
	return out, nil
}

func (g *SupervisorGraph) handleToolCalls(ctx context.Context, resp *schema.Message, baseHistory []*schema.Message) (*SupervisorOutput, error) {
	if len(resp.ToolCalls) == 0 {
		return &SupervisorOutput{Message: resp}, nil
	}

	output := &SupervisorOutput{
		Message:   resp,
		ToolCalls: resp.ToolCalls,
	}
	history := append(append([]*schema.Message(nil), baseHistory...), resp)
	toolExecuted := false

	for _, tc := range resp.ToolCalls {
		toolName := tc.Function.Name
		args := tc.Function.Arguments

		if sub, ok := g.config.SubAgents[toolName]; ok {
			displayName := strings.TrimSpace(sub.Name)
			if displayName == "" {
				displayName = sub.Indicator
			}

			spanName := "Delegate → " + displayName
			delegateCtx, span := observability.StartSpan(ctx, spanName,
				attribute.String("langfuse.trace.name", spanName),
				attribute.String("langfuse.observation.type", "span"),
				attribute.String("subagent.tool", toolName),
				attribute.String("subagent.name", displayName),
				attribute.String("subagent.indicator", sub.Indicator),
				attribute.String("langfuse.observation.metadata.subagent_name", displayName),
				attribute.String("langfuse.observation.metadata.subagent_tool", toolName),
			)

			output.CalledAgent = toolName
			output.CalledAgentName = displayName

			var query string
			_ = json.Unmarshal([]byte(args), &struct{ Query *string }{Query: &query})
			if query == "" {
				query = "execute"
			}
			observability.AnnotateObservationIO(span, query, "")

			subResp, err := sub.Run(delegateCtx, []*schema.Message{{
				Role:    schema.User,
				Content: query,
			}})
			if err != nil {
				span.RecordError(err)
				span.End()
				return nil, fmt.Errorf("sub-agent %s (%s): %w", displayName, toolName, err)
			}
			if subResp != nil && strings.TrimSpace(subResp.Content) != "" {
				observability.AnnotateObservationIO(span, query, subResp.Content)
			}
			span.End()
			output.Message = subResp
			return output, nil
		}

		for _, t := range g.config.Tools {
			if t.Name != toolName {
				continue
			}
			result, err := t.Run(ctx, json.RawMessage(args))
			if err != nil {
				return nil, fmt.Errorf("tool %s: %w", toolName, err)
			}
			history = append(history, &schema.Message{
				Role:       schema.Tool,
				Content:    result,
				ToolCallID: tc.ID,
				Name:       toolName,
			})
			toolExecuted = true
			break
		}
	}

	if g.config.ChatModel != nil && toolExecuted {
		final, err := g.config.ChatModel.Generate(ctx, history)
		if err != nil {
			return nil, fmt.Errorf("model after tools: %w", err)
		}
		output.Message = final
		output.ToolCalls = nil
	}

	return output, nil
}

// knowledgeIDFromDocMeta extracts the knowledge_id from a retriever document
// metadata map (set by internal/retrieval/eino_adapter.go). Returns
// ("", false) when the doc has no metadata or no recognisable id. Used by
// the retrieval logging block above to report which knowledges contributed
// chunks to the prompt.
func knowledgeIDFromDocMeta(d *schema.Document) (string, bool) {
	if d == nil || d.MetaData == nil {
		return "", false
	}
	v, ok := d.MetaData["knowledge_id"]
	if !ok {
		return "", false
	}
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return "", false
		}
		return s, true
	case fmt.Stringer:
		s := strings.TrimSpace(x.String())
		if s == "" {
			return "", false
		}
		return s, true
	}
	return "", false
}
