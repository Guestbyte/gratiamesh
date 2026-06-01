package agents

import (
	"context"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
)

func BuildRAGGraph(r retriever.Retriever, m model.ToolCallingChatModel) func(ctx context.Context, query string, messages []*schema.Message) (*schema.Message, error) {
	return func(ctx context.Context, query string, messages []*schema.Message) (*schema.Message, error) {
		docs, err := r.Retrieve(ctx, query)
		if err != nil {
			return nil, err
		}
		for _, doc := range docs {
			messages = append(messages, &schema.Message{
				Role:    schema.System,
				Content: "Retrieved context: " + doc.Content,
			})
		}
		return m.Generate(ctx, messages)
	}
}
