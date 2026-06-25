package agentrun

import (
	"context"
	"testing"

	"gratia/internal/agents"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type stubChatModel struct{}

func (stubChatModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, nil
}

func (stubChatModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (stubChatModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return stubChatModel{}, nil
}

func TestBuildRouterADK_RequiresName(t *testing.T) {
	_, err := BuildRouterADK(context.Background(), RouterConfig{
		ChatModel: stubChatModel{},
	})
	if err == nil {
		t.Fatal("expected error for missing name (validator fires before children check)")
	}
}

func TestBuildRouterADK_RequiresModel(t *testing.T) {
	_, err := BuildRouterADK(context.Background(), RouterConfig{
		Name: "r",
	})
	if err == nil {
		t.Fatal("expected error for nil ChatModel")
	}
}

var (
	_ adk.Agent
	_ agents.Tool
)
