package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/agents/memory"
	"gratia/internal/retrieval"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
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
	SystemPrompt string
	Tools        []Tool
	SubAgents    map[string]*SubAgent
	MessageStore *memory.PostgresMessageStore
	Retriever    *retrieval.EinoHybridRetriever
	ChatModel    model.ToolCallingChatModel
}

type SubAgent struct {
	Indicator string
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
	Message     *schema.Message
	ToolCalls   []schema.ToolCall
	CalledAgent string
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

	if g.config.Retriever != nil && retrievalQuery != "" {
		docs, err := g.config.Retriever.Retrieve(ctx, retrievalQuery)
		switch {
		case err != nil:
			log.Printf("[agents/supervisor] retrieval failed agent=%s: %v", g.config.AgentID, err)
		case len(docs) == 0:
			log.Printf("[agents/supervisor] retrieval returned 0 chunks agent=%s query_chars=%d",
				g.config.AgentID, len(retrievalQuery))
		default:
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

	if g.config.ChatModel != nil {
		resp, err := g.config.ChatModel.Generate(ctx, msgs)
		if err != nil {
			return nil, fmt.Errorf("model generate: %w", err)
		}

		if len(resp.ToolCalls) > 0 {
			return g.handleToolCalls(ctx, resp, msgs)
		}

		return &SupervisorOutput{Message: resp}, nil
	}

	return &SupervisorOutput{
		Message: &schema.Message{
			Role:    schema.Assistant,
			Content: "No LLM configured for this agent.",
		},
	}, nil
}

func (g *SupervisorGraph) handleToolCalls(ctx context.Context, resp *schema.Message, history []*schema.Message) (*SupervisorOutput, error) {
	if len(resp.ToolCalls) == 0 {
		return &SupervisorOutput{Message: resp}, nil
	}

	output := &SupervisorOutput{
		Message:   resp,
		ToolCalls: resp.ToolCalls,
	}

	for _, tc := range resp.ToolCalls {
		toolName := tc.Function.Name
		args := tc.Function.Arguments

		if sub, ok := g.config.SubAgents[toolName]; ok {
			output.CalledAgent = toolName
			var query string
			_ = json.Unmarshal([]byte(args), &struct{ Query *string }{Query: &query})
			if query == "" {
				query = "execute"
			}
			subMsgs := append(history, &schema.Message{
				Role:    schema.User,
				Content: query,
			})
			subResp, err := sub.Run(ctx, subMsgs)
			if err != nil {
				return nil, fmt.Errorf("sub-agent %s: %w", toolName, err)
			}
			output.Message = subResp
			return output, nil
		}

		for _, t := range g.config.Tools {
			if t.Name == toolName {
				result, err := t.Run(ctx, json.RawMessage(args))
				if err != nil {
					return nil, fmt.Errorf("tool %s: %w", toolName, err)
				}
				history = append(history, &schema.Message{
					Role:       schema.Tool,
					Content:    result,
					ToolCallID: tc.ID,
				})
				break
			}
		}
	}

	if g.config.ChatModel != nil && len(history) > 0 {
		final, err := g.config.ChatModel.Generate(ctx, history)
		if err != nil {
			return nil, fmt.Errorf("model after tools: %w", err)
		}
		output.Message = final
	}

	return output, nil
}
