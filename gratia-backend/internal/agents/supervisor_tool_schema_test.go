package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"gratia/internal/agents/memory"
	"gratia/internal/guardrails"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type schemaValidationModel struct {
	calls           int
	feedback        string
	arguments       string
	toolName        string
	repeatArguments string
	repeatToolCall  bool
}

func (m *schemaValidationModel) Generate(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.calls++
	if m.calls == 1 || (m.repeatToolCall && m.calls == 2) {
		args := m.arguments
		if m.calls == 2 && m.repeatToolCall {
			args = m.repeatArguments
		}
		if args == "" {
			args = `{"amount":"not-a-number","customer_note":"private text"}`
		}
		name := m.toolName
		if name == "" {
			name = "charge_account"
		}
		return &schema.Message{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{
			ID: "invalid-call", Type: "function",
			Function: schema.FunctionCall{
				Name:      name,
				Arguments: args,
			},
		}}}, nil
	}
	for _, msg := range msgs {
		if msg != nil && msg.Role == schema.Tool {
			m.feedback = msg.Content
		}
	}
	return &schema.Message{Role: schema.Assistant, Content: "I will correct the request."}, nil
}

func (*schemaValidationModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}
func (m *schemaValidationModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}
func (*schemaValidationModel) BindTools([]*schema.ToolInfo) error { return nil }

func TestSupervisorRejectsInvalidSubAgentQueryBeforeExecution(t *testing.T) {
	model := &schemaValidationModel{toolName: "delegate", arguments: `{"query":17}`}
	runs := 0
	graph := NewSupervisorGraph(SupervisorConfig{
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "delegate"}}),
		ChatModel:    model,
		SubAgents: map[string]*SubAgent{
			"delegate": {
				Indicator: "child",
				Run: func(context.Context, []*schema.Message) (*schema.Message, error) {
					runs++
					return &schema.Message{Role: schema.Assistant, Content: "ran"}, nil
				},
			},
		},
	})
	_, err := graph.Invoke(context.Background(), SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if runs != 0 {
		t.Fatalf("sub-agent executed %d times with a non-string query", runs)
	}
	if !strings.Contains(model.feedback, `"invalid_tool_arguments"`) {
		t.Fatalf("expected structured invalid-argument feedback, got %q", model.feedback)
	}
}

func TestSupervisorRejectsInvalidToolArgumentsBeforeExecution(t *testing.T) {
	model := &schemaValidationModel{}
	executions := 0
	graph := NewSupervisorGraph(SupervisorConfig{
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "charge"}}),
		ChatModel:    model,
		Tools:        []Tool{sideEffectingChargeTool(&executions)},
	})
	ctx, trace := WithRunTrace(context.Background())
	_, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if executions != 0 {
		t.Fatalf("side-effecting tool executed %d times for invalid args", executions)
	}
	var feedback map[string]interface{}
	if err := json.Unmarshal([]byte(model.feedback), &feedback); err != nil {
		t.Fatalf("feedback is not structured JSON: %q (%v)", model.feedback, err)
	}
	if feedback["ok"] != false {
		t.Fatalf("feedback=%v, want ok=false", feedback)
	}
	errInfo, ok := feedback["error"].(map[string]interface{})
	if !ok || errInfo["code"] != "invalid_tool_arguments" {
		t.Fatalf("feedback error=%v, want invalid_tool_arguments", feedback["error"])
	}
	if strings.Contains(model.feedback, "private text") {
		t.Fatalf("feedback leaked raw argument: %q", model.feedback)
	}
	hits := trace.ToolExecutionsCopy()
	if len(hits) != 1 || hits[0].Args != "" || hits[0].ArgsHash == "" {
		t.Fatalf("invalid-call audit should store hash, not raw args: %+v", hits)
	}
	if strings.Contains(hits[0].Result, "private text") {
		t.Fatalf("audit result leaked raw argument: %q", hits[0].Result)
	}
}

func TestSupervisorExecutesValidToolArgumentsAgainstSchema(t *testing.T) {
	model := &schemaValidationModel{arguments: `{"amount":17}`}
	executions := 0
	graph := NewSupervisorGraph(SupervisorConfig{
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "charge"}}),
		ChatModel:    model,
		Tools:        []Tool{sideEffectingChargeTool(&executions)},
	})
	_, err := graph.Invoke(context.Background(), SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if executions != 1 {
		t.Fatalf("valid tool execution count=%d, want 1", executions)
	}
}

func TestInvalidToolArgumentsConsumeMaxToolRound(t *testing.T) {
	model := &schemaValidationModel{repeatArguments: `{"amount":17}`, repeatToolCall: true}
	executions := 0
	graph := NewSupervisorGraph(SupervisorConfig{
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "charge"}}),
		ChatModel:    model,
		RunBudget:    &guardrails.RunBudget{MaxToolRounds: 1, ToolRoundsSet: true},
		Tools:        []Tool{sideEffectingChargeTool(&executions)},
	})
	out, err := graph.Invoke(context.Background(), SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if executions != 0 {
		t.Fatalf("tool executed after invalid call consumed the only round: %d", executions)
	}
	if model.calls != 2 {
		t.Fatalf("model calls=%d, want initial invalid call plus capped retry", model.calls)
	}
	if out.GuardrailKind != guardrails.KindMaxRetries {
		t.Fatalf("guardrail kind=%q, want %q", out.GuardrailKind, guardrails.KindMaxRetries)
	}
}

func TestRepeatedInvalidToolArgumentsConsumeDoomLoopBudget(t *testing.T) {
	model := &schemaValidationModel{repeatToolCall: true}
	executions := 0
	graph := NewSupervisorGraph(SupervisorConfig{
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "charge"}}),
		ChatModel:    model,
		RunBudget:    &guardrails.RunBudget{DoomLoopThreshold: 2, DoomLoopThresholdSet: true},
		Tools:        []Tool{sideEffectingChargeTool(&executions)},
	})
	ctx, trace := WithRunTrace(context.Background())
	_, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if executions != 0 {
		t.Fatalf("invalid calls executed tool %d times", executions)
	}
	var feedback map[string]interface{}
	if err := json.Unmarshal([]byte(model.feedback), &feedback); err != nil {
		t.Fatalf("feedback is not structured JSON: %q (%v)", model.feedback, err)
	}
	errInfo, ok := feedback["error"].(map[string]interface{})
	if !ok || errInfo["code"] != "invalid_tool_arguments" || errInfo["loop_detected"] != true {
		t.Fatalf("feedback error=%v, want invalid args with loop_detected", feedback["error"])
	}
	if hits := trace.ToolExecutionsCopy(); len(hits) != 2 {
		t.Fatalf("invalid-call audit entries=%d, want 2", len(hits))
	}
}

func TestOversizedInvalidToolArgumentsSkipDoomLoopCanonicalization(t *testing.T) {
	largeArgs := `{"amount":"` + strings.Repeat("x", maxToolArgumentsLen+1) + `"}`
	model := &schemaValidationModel{arguments: largeArgs, repeatArguments: largeArgs, repeatToolCall: true}
	executions := 0
	graph := NewSupervisorGraph(SupervisorConfig{
		MessageStore: memory.NewSliceMessageStore([]*schema.Message{{Role: schema.User, Content: "charge"}}),
		ChatModel:    model,
		RunBudget:    &guardrails.RunBudget{DoomLoopThreshold: 2, DoomLoopThresholdSet: true},
		Tools:        []Tool{sideEffectingChargeTool(&executions)},
	})
	ctx, trace := WithRunTrace(context.Background())
	_, err := graph.Invoke(ctx, SupervisorInput{SessionID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if executions != 0 {
		t.Fatalf("oversized invalid arguments executed tool %d times", executions)
	}
	var feedback map[string]interface{}
	if err := json.Unmarshal([]byte(model.feedback), &feedback); err != nil {
		t.Fatalf("feedback is not structured JSON: %q (%v)", model.feedback, err)
	}
	errInfo := feedback["error"].(map[string]interface{})
	if errInfo["loop_detected"] != false {
		t.Fatalf("oversized args should skip doom-loop canonicalization, got %v", errInfo["loop_detected"])
	}
	if len(trace.ToolExecutionsCopy()) != 2 {
		t.Fatal("both rejected calls should remain observable")
	}
}

func TestToolArgumentAndSchemaSizesAreBounded(t *testing.T) {
	largeArgs := `{"value":"` + strings.Repeat("a", (1<<20)+1) + `"}`
	if err := ValidateToolArguments(nil, largeArgs); err == nil {
		t.Fatal("arguments larger than the bounded validator input should be rejected")
	}
	largeSchema := map[string]interface{}{
		"type":        "object",
		"description": strings.Repeat("a", (256<<10)+1),
	}
	if err := ValidateToolArguments(largeSchema, `{}`); err == nil {
		t.Fatal("schemas larger than the bounded compiler input should be rejected")
	}
}

func TestLegacyToolSchemaPolicyRequiresJSONObjectButSkipsFieldValidation(t *testing.T) {
	if err := ValidateToolArguments(nil, `{"legacy_field":[true,1]}`); err != nil {
		t.Fatalf("legacy object args should remain accepted without schema: %v", err)
	}
	if err := ValidateToolArguments(nil, ""); err != nil {
		t.Fatalf("empty legacy args should normalize to an empty object: %v", err)
	}
	if err := ValidateToolArguments(nil, `[]`); err == nil {
		t.Fatal("legacy tool arguments must still be a JSON object")
	}
}

func TestToolSchemaRejectsExternalReferences(t *testing.T) {
	err := ValidateToolArguments(map[string]interface{}{
		"$ref": "https://example.invalid/schema.json",
	}, `{}`)
	if err == nil {
		t.Fatal("external schema reference should fail closed")
	}
}

func TestToolSchemaRejectsExtremeNumberExponentWithoutPanic(t *testing.T) {
	if err := ValidateToolArguments(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"value": map[string]interface{}{"type": "number", "maximum": 10},
		},
	}, `{"value":1e1000001}`); err == nil {
		t.Fatal("extreme numeric exponent should be rejected before schema validation")
	}
}

func TestToolSchemaRejectsExtremeSchemaNumberExponent(t *testing.T) {
	if err := ValidateToolArguments(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"value": map[string]interface{}{"type": "number", "maximum": json.Number("1e1000001")},
		},
	}, `{"value":1}`); err == nil {
		t.Fatal("extreme schema exponent should be rejected before compilation")
	}
}

func TestToolSchemaPreservesIntegerPrecision(t *testing.T) {
	err := ValidateToolArguments(map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"value": map[string]interface{}{
				"type": "integer", "maximum": int64(9007199254740992),
			},
		},
	}, `{"value":9007199254740993}`)
	if err == nil {
		t.Fatal("integer above maximum must be rejected without float64 rounding")
	}
}

func TestToolSchemaEnforcesUnevaluatedPropertiesAcrossAllOf(t *testing.T) {
	err := ValidateToolArguments(map[string]interface{}{
		"type": "object",
		"allOf": []interface{}{
			map[string]interface{}{"properties": map[string]interface{}{
				"allowed": map[string]interface{}{"type": "string"},
			}},
		},
		"unevaluatedProperties": false,
	}, `{"allowed":"yes","extra":true}`)
	if err == nil {
		t.Fatal("unevaluated property must be rejected by the original Draft 2020-12 schema")
	}
}

func TestHashToolArgumentsBoundsBytesProcessed(t *testing.T) {
	large := strings.Repeat("x", maxToolArgumentsLen+1)
	got := hashToolArguments(large)
	prefixHash := sha256.Sum256([]byte(large[:maxToolArgumentsLen]))
	if got != hex.EncodeToString(prefixHash[:]) {
		t.Fatalf("oversized argument hash should cover only the bounded prefix")
	}
}

func sideEffectingChargeTool(executions *int) Tool {
	return Tool{
		Name: "charge_account",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"amount": map[string]interface{}{"type": "number", "minimum": 0},
			},
			"required": []string{"amount"},
		},
		Run: func(context.Context, json.RawMessage) (string, error) {
			*executions++
			return `{"ok":true}`, nil
		},
	}
}
