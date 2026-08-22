package agents

import (
	"context"
	"strings"
	"testing"

	"gratia/internal/agents/memory"
	"gratia/internal/guardrails"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// Simulates an LLM stuck repeating the same tool+args; the 3rd identical call is
// blocked synthetically (threshold=3) without hitting the real tool backend.
func TestSupervisor_DoomLoopBlocksRepeatedToolCall(t *testing.T) {
	var addCalls [][]float64
	var fetchCalls []int
	sameArgs := `{"numbers":[99]}`

	mock := &scriptedToolModel{steps: []*schema.Message{
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{toolCall("c1", "add", sameArgs)}},
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{toolCall("c2", "add", sameArgs)}},
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{toolCall("c3", "add", sameArgs)}},
		{Role: schema.Assistant, Content: "done after nudge"},
	}}

	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "poc-echo",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "repeat add forever"},
		}),
		ChatModel: mock,
		Tools:     pocEchoTools(t, &addCalls, &fetchCalls),
		RunBudget: &guardrails.RunBudget{
			DoomLoopThreshold:    3,
			DoomLoopThresholdSet: true,
		},
	})

	ctx, trace := WithRunTrace(context.Background())
	out, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New(), UserQuery: ""})
	if err != nil {
		t.Fatal(err)
	}
	if len(addCalls) != 2 {
		t.Fatalf("real add executions=%d want 2 (3rd blocked)", len(addCalls))
	}
	if out.Message.Content != "done after nudge" {
		t.Fatalf("content=%q", out.Message.Content)
	}

	execs := trace.ToolExecutionsCopy()
	var synthetic int
	for _, e := range execs {
		if IsDoomLoopSynthetic(e.Result) {
			synthetic++
		}
	}
	if synthetic != 1 {
		t.Fatalf("synthetic doom-loop results=%d want 1; execs=%v", synthetic, execs)
	}
}

func TestSupervisor_DoomLoopDisabledByDefault(t *testing.T) {
	var addCalls [][]float64
	var fetchCalls []int
	sameArgs := `{"numbers":[1]}`

	mock := &scriptedToolModel{steps: []*schema.Message{
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{toolCall("c1", "add", sameArgs)}},
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{toolCall("c2", "add", sameArgs)}},
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{toolCall("c3", "add", sameArgs)}},
		{Role: schema.Assistant, Content: "ok"},
	}}

	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "poc-echo",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "repeat"},
		}),
		ChatModel: mock,
		Tools:     pocEchoTools(t, &addCalls, &fetchCalls),
	})

	ctx, _ := WithRunTrace(context.Background())
	_, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New(), UserQuery: ""})
	if err != nil {
		t.Fatal(err)
	}
	if len(addCalls) != 3 {
		t.Fatalf("with doom loop off, all 3 calls should run; got %d", len(addCalls))
	}
}

func TestSupervisor_ParallelFetchDifferentArgsNotBlocked(t *testing.T) {
	// Same as golden sum-userIds turn: 5 distinct post_ids in one batch must not trigger doom loop.
	var addCalls [][]float64
	var fetchCalls []int

	mock := &scriptedToolModel{steps: []*schema.Message{
		{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{
				toolCall("f2", "fetch_post", `{"post_id":2}`),
				toolCall("f23", "fetch_post", `{"post_id":23}`),
				toolCall("f29", "fetch_post", `{"post_id":29}`),
			},
		},
		{Role: schema.Assistant, Content: "fetched three"},
	}}

	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "poc-echo",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "fetch posts"},
		}),
		ChatModel: mock,
		Tools:     pocEchoTools(t, &addCalls, &fetchCalls),
		RunBudget: &guardrails.RunBudget{
			DoomLoopThreshold:    3,
			DoomLoopThresholdSet: true,
		},
	})

	ctx, trace := WithRunTrace(context.Background())
	out, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New(), UserQuery: ""})
	if err != nil {
		t.Fatal(err)
	}
	if len(fetchCalls) != 3 {
		t.Fatalf("fetchCalls=%v", fetchCalls)
	}
	for _, e := range trace.ToolExecutionsCopy() {
		if IsDoomLoopSynthetic(e.Result) {
			t.Fatalf("unexpected doom loop on distinct args: %q", e.Result)
		}
	}
	if !strings.Contains(out.Message.Content, "fetched") {
		t.Fatalf("content=%q", out.Message.Content)
	}
}
