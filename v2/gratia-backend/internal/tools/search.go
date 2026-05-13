package tools

import (
	"context"
	"encoding/json"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/retrieval"

	"github.com/cloudwego/eino/schema"
)

func DefaultSearchTool(queries *db.Queries, vectors *retrieval.EinoHybridRetriever) agents.Tool {
	_ = queries
	return agents.Tool{
		Name:        "search_knowledge",
		Description: "Search the knowledge base for relevant documents using semantic + lexical hybrid retrieval.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"query": map[string]interface{}{
					"type":        "string",
					"description": "The search query",
				},
			},
			"required": []string{"query"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				Query string `json:"query"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return "", err
			}
			docs, err := vectors.Retrieve(ctx, params.Query)
			if err != nil {
				return "", err
			}
			result, _ := json.Marshal(docs)
			return string(result), nil
		},
	}
}

func DefaultCallAgentTool(indicator string, runFn func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error)) agents.Tool {
	return agents.Tool{
		Name:        "call_agent_" + indicator,
		Description: "Delegate the task to the '" + indicator + "' sub-agent.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"query": map[string]interface{}{
					"type":        "string",
					"description": "The query to pass to the sub-agent",
				},
			},
			"required": []string{"query"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				Query string `json:"query"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return "", err
			}
			msgs := []*schema.Message{{
				Role:    schema.User,
				Content: params.Query,
			}}
			resp, err := runFn(ctx, msgs)
			if err != nil {
				return "", err
			}
			return resp.Content, nil
		},
	}
}
