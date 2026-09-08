package agents

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"gratia/internal/agents/memory"
	"gratia/internal/metrics"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// expandScriptModel: turn1 calls discover; turn2 calls the newly injected tool; turn3 final.
type expandScriptModel struct {
	n         atomic.Int32
	lastTools atomic.Value // []*schema.ToolInfo
	pingRuns  *atomic.Int32
}

func (m *expandScriptModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	step := m.n.Add(1)
	switch step {
	case 1:
		return &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID: "c1",
				Function: schema.FunctionCall{
					Name:      DiscoverToolsName,
					Arguments: `{"query":"ping"}`,
				},
			}},
		}, nil
	case 2:
		tools, _ := m.lastTools.Load().([]*schema.ToolInfo)
		hasPing := false
		for _, t := range tools {
			if t != nil && t.Name == "ping_tool" {
				hasPing = true
				break
			}
		}
		if !hasPing {
			return &schema.Message{Role: schema.Assistant, Content: "ping_tool missing from bound tools"}, nil
		}
		return &schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				ID:       "c2",
				Function: schema.FunctionCall{Name: "ping_tool", Arguments: `{}`},
			}},
		}, nil
	default:
		return &schema.Message{Role: schema.Assistant, Content: "done"}, nil
	}
}

func (m *expandScriptModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}
func (m *expandScriptModel) BindTools([]*schema.ToolInfo) error { return nil }
func (m *expandScriptModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	// Mutate in place — copying expandScriptModel would copy embedded
	// sync/atomic values (vet: assignment copies lock value).
	m.lastTools.Store(tools)
	return m, nil
}

func TestInvokeLeaf_DiscoverExpandsToolsMidRun(t *testing.T) {
	before := metrics.ContextPolicyToolsExpanded()
	pingRuns := &atomic.Int32{}
	model := &expandScriptModel{pingRuns: pingRuns}

	discover := Tool{
		Name:        DiscoverToolsName,
		Description: "discover",
		Parameters:  map[string]interface{}{"type": "object"},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			return encodeDiscoverFixture(), nil
		},
	}
	ping := Tool{
		Name:        "ping_tool",
		Description: "ping",
		Parameters:  map[string]interface{}{"type": "object"},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			pingRuns.Add(1)
			return `{"ok":true}`, nil
		},
	}
	// Active starts without ping_tool; catalog has it.
	g := NewSupervisorGraph(SupervisorConfig{
		AgentID:              uuid.New(),
		AgentName:            "test",
		Tools:                []Tool{discover},
		ToolCatalog:          []Tool{discover, ping},
		MaxExpandPerDiscover: 8,
		MessageStore:         memory.NewSliceMessageStore(nil),
		ChatModel:            model,
		MaxToolIters:         5,
	})
	// Seed bound tools on model
	bound, err := RebindChatModelTools(model, []Tool{discover})
	if err != nil {
		t.Fatal(err)
	}
	g.config.ChatModel = bound

	out, err := g.Invoke(context.Background(), SupervisorInput{
		SessionID: uuid.Nil,
		UserQuery: "please ping",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Message == nil || out.Message.Content != "done" {
		t.Fatalf("out=%+v", out.Message)
	}
	if pingRuns.Load() != 1 {
		t.Fatalf("ping tool should have run once, got %d", pingRuns.Load())
	}
	if metrics.ContextPolicyToolsExpanded() <= before {
		t.Fatal("expected expand metric increment")
	}
}

func encodeDiscoverFixture() string {
	b, _ := json.Marshal(map[string]any{
		"ok": true,
		"injectable": []map[string]string{
			{"name": "ping_tool"},
		},
		"tools": []map[string]string{
			{"name": "ping_tool"},
		},
	})
	return string(b)
}
