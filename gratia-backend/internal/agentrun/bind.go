package agentrun

import (
	"encoding/json"
	"fmt"

	"gratia/internal/agents"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

func bindTools(chatModel *llmgateway.BifrostChatModel, toolList []agents.Tool) *llmgateway.BifrostChatModel {
	if chatModel == nil || len(toolList) == 0 {
		return chatModel
	}
	toolInfos := make([]*schema.ToolInfo, 0, len(toolList))
	for _, t := range toolList {
		params, err := toolParamsSchema(t.Parameters)
		if err != nil {
			params = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"query": {
					Type:     schema.String,
					Desc:     "The task or question to pass to the tool or sub-agent",
					Required: true,
				},
			})
		}
		info := &schema.ToolInfo{
			Name:        t.Name,
			Desc:        t.Description,
			ParamsOneOf: params,
		}
		toolInfos = append(toolInfos, info)
	}
	bound, err := chatModel.WithTools(toolInfos)
	if err != nil {
		return chatModel
	}
	if m, ok := bound.(*llmgateway.BifrostChatModel); ok {
		return m
	}
	return chatModel
}

func toolParamsSchema(params map[string]interface{}) (*schema.ParamsOneOf, error) {
	if len(params) == 0 {
		return nil, fmt.Errorf("empty parameters")
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal params: %w", err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("unmarshal params: %w", err)
	}
	return schema.NewParamsOneOfByJSONSchema(&s), nil
}
