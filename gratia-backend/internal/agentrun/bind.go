package agentrun

import (
	"gratia/internal/agents"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
)

func bindTools(chatModel *llmgateway.BifrostChatModel, toolList []agents.Tool) *llmgateway.BifrostChatModel {
	if chatModel == nil || len(toolList) == 0 {
		return chatModel
	}
	toolInfos := make([]*schema.ToolInfo, 0, len(toolList))
	for _, t := range toolList {
		info := &schema.ToolInfo{
			Name: t.Name,
			Desc: t.Description,
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"query": {
					Type:     schema.String,
					Desc:     "The task or question to pass to the tool or sub-agent",
					Required: true,
				},
			}),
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
