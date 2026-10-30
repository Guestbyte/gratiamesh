package agents

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gratia/internal/agents/memory"
	"gratia/internal/runstep"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

func TestSupervisorLeafEmitsLocalizedSteps(t *testing.T) {
	var got []runstep.Step
	ctx := runstep.Bind(context.Background(), "es", func(s runstep.Step) {
		got = append(got, s)
	})
	mock := &leafToolMockModel{}
	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID: uuid.New(),
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "Quiero consultar el manual"},
		}),
		ChatModel: mock,
		Tools: []Tool{{
			Name: "search_knowledge",
			Run: func(context.Context, json.RawMessage) (string, error) {
				return `[{"content":"ok"}]`, nil
			},
		}},
	})
	if _, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New()}); err != nil {
		t.Fatal(err)
	}
	compact := runstep.Compact(got)
	if len(compact) != 1 {
		t.Fatalf("steps=%+v", got)
	}
	if compact[0].Status != "done" || !strings.Contains(compact[0].Label, "completada") {
		t.Fatalf("step=%+v", compact[0])
	}
	if !strings.Contains(compact[0].Label, "search knowledge") {
		t.Fatalf("display=%q", compact[0].Label)
	}
}
