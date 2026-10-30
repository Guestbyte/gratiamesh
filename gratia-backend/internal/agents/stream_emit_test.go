package agents

import (
	"context"
	"strings"
	"testing"

	"gratia/internal/agents/memory"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type streamChatModel struct {
	chunks []string
}

func (m *streamChatModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return &schema.Message{Role: schema.Assistant, Content: strings.Join(m.chunks, "")}, nil
}

func (m *streamChatModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	reader, writer := schema.Pipe[*schema.Message](len(m.chunks))
	go func() {
		defer writer.Close()
		for _, c := range m.chunks {
			if writer.Send(&schema.Message{Role: schema.Assistant, Content: c}, nil) {
				return
			}
		}
	}()
	return reader, nil
}

func (m *streamChatModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func TestInvokeEmitsAssistantDeltas(t *testing.T) {
	var got []string
	store := memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "hi"}})
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		MessageStore: store,
		ChatModel:    &streamChatModel{chunks: []string{"Hel", "lo"}},
		StreamEmit: func(m *schema.Message) {
			got = append(got, m.Content)
		},
	})
	out, err := graph.Invoke(context.Background(), SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if out.Message == nil || out.Message.Content != "Hello" {
		t.Fatalf("content=%q", out.Message)
	}
	if strings.Join(got, "") != "Hello" {
		t.Fatalf("deltas=%v", got)
	}
}
