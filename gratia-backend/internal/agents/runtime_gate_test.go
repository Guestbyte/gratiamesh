package agents

import (
	"context"
	"errors"
	"testing"

	"gratia/internal/agents/memory"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type runtimeGateTestStore struct{ reads int }

func (s *runtimeGateTestStore) GetMessages(context.Context, uuid.UUID, int32) ([]*schema.Message, error) {
	s.reads++
	return nil, nil
}
func (*runtimeGateTestStore) Append(context.Context, uuid.UUID, *schema.Message) error { return nil }

type runtimeGateTestModel struct{ calls int }

func (m *runtimeGateTestModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	m.calls++
	return &schema.Message{Role: schema.Assistant, Content: "should not run"}, nil
}
func (m *runtimeGateTestModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.calls++
	return nil, nil
}
func (m *runtimeGateTestModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}
func (*runtimeGateTestModel) BindTools([]*schema.ToolInfo) error { return nil }

var _ memory.Store = (*runtimeGateTestStore)(nil)

func TestSupervisorExecutionGateRunsBeforeLoadingOrCallingModel(t *testing.T) {
	store := &runtimeGateTestStore{}
	model := &runtimeGateTestModel{}
	blocked := errors.New("global execution disabled")
	graph := NewSupervisorGraph(SupervisorConfig{
		MessageStore:  store,
		ChatModel:     model,
		ExecutionGate: func(context.Context) error { return blocked },
	})
	_, err := graph.Invoke(context.Background(), SupervisorInput{SessionID: uuid.New()})
	if !errors.Is(err, blocked) {
		t.Fatalf("Invoke error = %v, want gate error", err)
	}
	if store.reads != 0 || model.calls != 0 {
		t.Fatalf("gate ran too late: store reads=%d model calls=%d", store.reads, model.calls)
	}
}
