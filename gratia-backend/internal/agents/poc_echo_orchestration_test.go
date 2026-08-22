package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gratia/internal/agents/memory"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// Temporary Phase -1 PoC Echo coverage (seed MCP commands + leaf tool loop).
// Runs under the normal package suite (`make test` → go test ./...); remove when
// the durable LLM/agent/tool/MCP path has equivalent coverage.

// scriptedToolModel returns predetermined assistant turns (tool_calls then text).
// Used to assert tool orchestration without a live LLM.
type scriptedToolModel struct {
	steps []*schema.Message
	idx   int
	calls int
}

func (m *scriptedToolModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.calls++
	if m.idx >= len(m.steps) {
		return nil, fmt.Errorf("scriptedToolModel: unexpected Generate call #%d", m.calls)
	}
	out := m.steps[m.idx]
	m.idx++
	return out, nil
}

func (m *scriptedToolModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func (m *scriptedToolModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

func (m *scriptedToolModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func toolCall(id, name, args string) schema.ToolCall {
	return schema.ToolCall{
		ID:   id,
		Type: "function",
		Function: schema.FunctionCall{
			Name:      name,
			Arguments: args,
		},
	}
}

// Golden userIds for posts 2,23,29,44,50 (JSONPlaceholder) → sum 17.
var pocEchoGoldenPosts = map[int]map[string]any{
	2:  {"id": 2, "userId": 1, "title": "qui est esse", "body": "body-2", "source": "https://jsonplaceholder.typicode.com/posts/2"},
	23: {"id": 23, "userId": 3, "title": "t23", "body": "b23", "source": "https://jsonplaceholder.typicode.com/posts/23"},
	29: {"id": 29, "userId": 3, "title": "t29", "body": "b29", "source": "https://jsonplaceholder.typicode.com/posts/29"},
	44: {"id": 44, "userId": 5, "title": "t44", "body": "b44", "source": "https://jsonplaceholder.typicode.com/posts/44"},
	50: {"id": 50, "userId": 5, "title": "t50", "body": "b50", "source": "https://jsonplaceholder.typicode.com/posts/50"},
}

func pocEchoTools(t *testing.T, addCalls *[][]float64, fetchCalls *[]int) []Tool {
	t.Helper()
	return []Tool{
		{
			Name:        "add",
			Description: "sum",
			Run: func(_ context.Context, args json.RawMessage) (string, error) {
				var p struct {
					Numbers []float64 `json:"numbers"`
					A       *float64  `json:"a"`
					B       *float64  `json:"b"`
				}
				if err := json.Unmarshal(args, &p); err != nil {
					return "", err
				}
				if len(p.Numbers) > 0 {
					*addCalls = append(*addCalls, append([]float64(nil), p.Numbers...))
					sum := 0.0
					for _, n := range p.Numbers {
						sum += n
					}
					out, _ := json.Marshal(map[string]any{
						"ok": true,
						"data": map[string]any{
							"sum":     int(sum),
							"numbers": p.Numbers,
							"count":   len(p.Numbers),
						},
					})
					return string(out), nil
				}
				if p.A == nil || p.B == nil {
					return `{"ok":false,"error":"need numbers or a+b"}`, nil
				}
				*addCalls = append(*addCalls, []float64{*p.A, *p.B})
				sum := *p.A + *p.B
				out, _ := json.Marshal(map[string]any{
					"ok":   true,
					"data": map[string]any{"sum": int(sum), "a": *p.A, "b": *p.B},
				})
				return string(out), nil
			},
		},
		{
			Name:        "fetch_post",
			Description: "fetch",
			Run: func(_ context.Context, args json.RawMessage) (string, error) {
				var p struct {
					PostID int `json:"post_id"`
				}
				if err := json.Unmarshal(args, &p); err != nil {
					return "", err
				}
				*fetchCalls = append(*fetchCalls, p.PostID)
				post, ok := pocEchoGoldenPosts[p.PostID]
				if !ok {
					return fmt.Sprintf(`{"ok":false,"error":"unknown post %d"}`, p.PostID), nil
				}
				out, _ := json.Marshal(map[string]any{"ok": true, "data": post})
				return string(out), nil
			},
		},
	}
}

func TestPoCEcho_FetchPost2_FullFields(t *testing.T) {
	var addCalls [][]float64
	var fetchCalls []int

	mock := &scriptedToolModel{steps: []*schema.Message{
		{
			Role:      schema.Assistant,
			ToolCalls: []schema.ToolCall{toolCall("c1", "fetch_post", `{"post_id":2}`)},
		},
		{
			Role:    schema.Assistant,
			Content: "id=2 userId=1 title=qui est esse body=body-2 source=https://jsonplaceholder.typicode.com/posts/2",
		},
	}}

	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "poc-echo",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "dame el post 2"},
		}),
		ChatModel: mock,
		Tools:     pocEchoTools(t, &addCalls, &fetchCalls),
	})

	out, err := graph.Invoke(context.Background(), SupervisorInput{
		SessionID: uuid.New(),
		UserQuery: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(fetchCalls) != 1 || fetchCalls[0] != 2 {
		t.Fatalf("fetchCalls=%v want [2]", fetchCalls)
	}
	if len(addCalls) != 0 {
		t.Fatalf("unexpected addCalls=%v", addCalls)
	}
	if !strings.Contains(out.Message.Content, "qui est esse") {
		t.Fatalf("expected full post fields in reply, got %q", out.Message.Content)
	}
	if mock.calls != 2 {
		t.Fatalf("model calls=%d want 2", mock.calls)
	}
}

func TestPoCEcho_AddThreeNumbers(t *testing.T) {
	var addCalls [][]float64
	var fetchCalls []int
	mock := &scriptedToolModel{steps: []*schema.Message{
		{
			Role:      schema.Assistant,
			ToolCalls: []schema.ToolCall{toolCall("c1", "add", `{"numbers":[4,8,10]}`)},
		},
		{Role: schema.Assistant, Content: "22"},
	}}

	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "poc-echo",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "cuanto es 4 + 8 + 10?"},
		}),
		ChatModel: mock,
		Tools:     pocEchoTools(t, &addCalls, &fetchCalls),
	})

	out, err := graph.Invoke(context.Background(), SupervisorInput{
		SessionID: uuid.New(),
		UserQuery: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(fetchCalls) != 0 {
		t.Fatalf("unexpected fetchCalls=%v", fetchCalls)
	}
	if len(addCalls) != 1 || len(addCalls[0]) != 3 {
		t.Fatalf("addCalls=%v", addCalls)
	}
	if out.Message.Content != "22" {
		t.Fatalf("content=%q want 22", out.Message.Content)
	}
}

func TestPoCEcho_SumUserIds_FiveFetchOneAdd(t *testing.T) {
	var addCalls [][]float64
	var fetchCalls []int

	// Parallel multi-tool turn (5 fetch_post) then one add — matches playground Tools (6).
	mock := &scriptedToolModel{steps: []*schema.Message{
		{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{
				toolCall("f2", "fetch_post", `{"post_id":2}`),
				toolCall("f23", "fetch_post", `{"post_id":23}`),
				toolCall("f29", "fetch_post", `{"post_id":29}`),
				toolCall("f44", "fetch_post", `{"post_id":44}`),
				toolCall("f50", "fetch_post", `{"post_id":50}`),
			},
		},
		{
			Role:      schema.Assistant,
			ToolCalls: []schema.ToolCall{toolCall("a1", "add", `{"numbers":[1,3,3,5,5]}`)},
		},
		{
			Role:    schema.Assistant,
			Content: "La suma de los userId de los posts 2, 23, 29, 44 y 50 es 17.",
		},
	}}

	graph := NewSupervisorGraph(SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "poc-echo",
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{
			{Role: schema.User, Content: "quiero que sumes los valores del parametro userId de los posts 2, 23, 29, 44 y 50"},
		}),
		ChatModel: mock,
		Tools:     pocEchoTools(t, &addCalls, &fetchCalls),
	})

	out, err := graph.Invoke(context.Background(), SupervisorInput{
		SessionID: uuid.New(),
		UserQuery: "",
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(fetchCalls) != 5 {
		t.Fatalf("fetchCalls=%v want 5", fetchCalls)
	}
	wantIDs := map[int]bool{2: true, 23: true, 29: true, 44: true, 50: true}
	for _, id := range fetchCalls {
		if !wantIDs[id] {
			t.Fatalf("unexpected post_id %d in %v", id, fetchCalls)
		}
	}
	if len(addCalls) != 1 {
		t.Fatalf("addCalls=%v want 1", addCalls)
	}
	got := addCalls[0]
	wantNums := []float64{1, 3, 3, 5, 5}
	if len(got) != len(wantNums) {
		t.Fatalf("numbers=%v want %v", got, wantNums)
	}
	for i := range wantNums {
		if got[i] != wantNums[i] {
			t.Fatalf("numbers=%v want %v", got, wantNums)
		}
	}
	if !strings.Contains(out.Message.Content, "17") {
		t.Fatalf("reply=%q want contains 17", out.Message.Content)
	}
	// 1 multi-fetch turn + 1 add turn + 1 final text = 3 model calls; 6 tool executions.
	if mock.calls != 3 {
		t.Fatalf("model calls=%d want 3", mock.calls)
	}
	toolExecs := len(fetchCalls) + len(addCalls)
	if toolExecs != 6 {
		t.Fatalf("tool executions=%d want 6", toolExecs)
	}
}

// TestPoCEcho_SeedCommands runs the seed fixture's Python execute() bodies
// (add / fetch_post) so make test covers MCP command logic without a Makefile target.
func TestPoCEcho_SeedCommands(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available")
	}
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	script := filepath.Join(repoRoot, "sandbox", "mcp-runner-py", "test_seed_commands.py")
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("seed command test script: %v", err)
	}
	cmd := exec.Command(python, script)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("seed command tests failed: %v\n%s", err, out)
	}
}
