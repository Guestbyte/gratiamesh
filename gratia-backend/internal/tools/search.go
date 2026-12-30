package tools

import (
	"context"
	"encoding/json"

	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"gratia/internal/agents"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/guardrails"
)

func DefaultSearchTool(queries *db.Queries, vectors retriever.Retriever) agents.Tool {
	return DefaultSearchToolWithPII(queries, vectors, "")
}

func DefaultSearchToolWithPII(queries *db.Queries, vectors retriever.Retriever, piiPolicy string) agents.Tool {
	_ = queries
	denyPII := guardrails.NormalizePIIPolicy(piiPolicy) == "deny"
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
			if denyPII {
				masked := make([]*schema.Document, len(docs))
				for i, d := range docs {
					if d == nil {
						continue
					}
					cp := *d
					cp.Content = dataproducts.MaskTextPII(d.Content)
					masked[i] = &cp
				}
				docs = masked
			}
			agents.RecordKnowledgeDocs(ctx, docs, agents.KnowledgeViaTool, agents.MinVectorScoreTool)
			result, _ := json.Marshal(docs)
			return agents.WrapUntrustedRAG(string(result)), nil
		},
	}
}

func DefaultCallAgentTool(toolName, description string, runFn func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error)) agents.Tool {
	return agents.Tool{
		Name:        toolName,
		Description: description,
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
