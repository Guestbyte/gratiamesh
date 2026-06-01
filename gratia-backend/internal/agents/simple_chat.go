package agents

import (
	"context"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func BuildSimpleChatGraph(m model.ToolCallingChatModel) func(ctx context.Context, messages []*schema.Message) (*schema.Message, error) {
	return func(ctx context.Context, messages []*schema.Message) (*schema.Message, error) {
		return m.Generate(ctx, messages)
	}
}
