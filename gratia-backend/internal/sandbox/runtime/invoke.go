package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/agents/memory"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/sandbox/sbconfig"
	"gratia/internal/tools"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// PlatformToolRunner runs tool_type=platform rows (wired from handlers to avoid import cycles).
type PlatformToolRunner func(ctx context.Context, q *db.Queries, row db.GratiaTool, args json.RawMessage) (string, error)

// SetPlatformToolRunner registers the platform tool executor (optional).
func SetPlatformToolRunner(fn PlatformToolRunner) { platformToolRunner = fn }

var platformToolRunner PlatformToolRunner

// Kind identifies helper type.
const (
	KindAgent    = "agent"
	KindTool     = "tool"
	KindModel    = "model"
	KindCallHTTP = "call_http"
)

// Request is the sandbox-runtime invoke payload.
type Request struct {
	Kind       string          `json:"kind"`
	Name       string          `json:"name"`
	Input      json.RawMessage `json:"input,omitempty"`
	Depth      int             `json:"depth,omitempty"`
	Background bool            `json:"background,omitempty"`
}

// Result is returned to the host/SDK.
type Result struct {
	OK        bool            `json:"ok"`
	Kind      string          `json:"kind"`
	Name      string          `json:"name"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     string          `json:"error,omitempty"`
	JobID     int64           `json:"job_id,omitempty"`
	LatencyMS int64           `json:"latency_ms,omitempty"`
}

// Invoke runs one helper synchronously (caller enforces allowlist + depth).
func Invoke(ctx context.Context, q *db.Queries, sandbox db.GratiaSandbox, req Request) (Result, error) {
	start := time.Now()
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	name := strings.TrimSpace(req.Name)
	allow := sbconfig.ParseAllowlist(sandbox.Config)
	if allow.Empty() {
		return Result{OK: false, Kind: kind, Name: name, Error: "helpers disabled (empty allowlist)"}, nil
	}
	if name == "" && kind != KindCallHTTP {
		return Result{OK: false, Kind: kind, Error: "name is required"}, nil
	}

	var (
		out json.RawMessage
		err error
	)
	switch kind {
	case KindAgent:
		if !allow.AllowsAgent(name) {
			return Result{OK: false, Kind: kind, Name: name, Error: "agent not allowlisted"}, nil
		}
		out, err = invokeAgent(ctx, q, name, req.Input)
	case KindTool:
		if !allow.AllowsTool(name) {
			return Result{OK: false, Kind: kind, Name: name, Error: "tool not allowlisted"}, nil
		}
		out, err = invokeTool(ctx, q, name, req.Input)
	case KindModel:
		if !allow.AllowsLLM(name) {
			return Result{OK: false, Kind: kind, Name: name, Error: "llm not allowlisted"}, nil
		}
		out, err = invokeModel(ctx, q, name, req.Input)
	case KindCallHTTP:
		// Binding + destination policy authorize this path (not helper name allowlist).
		out, err = invokeCallHTTP(ctx, q, sandbox, req.Input)
	default:
		return Result{OK: false, Kind: kind, Name: name, Error: "kind must be agent|tool|model|call_http"}, nil
	}
	res := Result{Kind: kind, Name: name, LatencyMS: time.Since(start).Milliseconds()}
	if err != nil {
		res.OK = false
		res.Error = err.Error()
		return res, nil
	}
	res.OK = true
	res.Result = out
	return res, nil
}

func invokeAgent(ctx context.Context, q *db.Queries, name string, input json.RawMessage) (json.RawMessage, error) {
	agent, err := resolveAgent(ctx, q, name)
	if err != nil {
		return nil, err
	}
	if !agent.Enabled {
		return nil, fmt.Errorf("agent %q is disabled", name)
	}
	text, msgs, err := coerceAgentInput(input)
	if err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		msgs = []*schema.Message{schema.UserMessage(text)}
	}
	result, runErr := agentrun.Run(ctx, q, agent, agentrun.Options{
		SessionID: uuid.New(),
		RunID:     uuid.New(),
		Store:     memory.NewSliceMessageStore(msgs),
	})
	if runErr != nil {
		return nil, runErr
	}
	content := ""
	if result.Message != nil {
		content = result.Message.Content
	}
	return json.Marshal(map[string]any{
		"content":   content,
		"agent_id":  agent.ID.String(),
		"indicator": agent.Indicator,
	})
}

func resolveAgent(ctx context.Context, q *db.Queries, name string) (db.GratiaAgent, error) {
	if agent, err := q.GetAgentByIndicator(ctx, name); err == nil {
		return agent, nil
	}
	if agent, err := q.GetAgentByName(ctx, name); err == nil {
		return agent, nil
	}
	if id, err := uuid.Parse(name); err == nil {
		return q.GetAgentByID(ctx, id)
	}
	return db.GratiaAgent{}, fmt.Errorf("agent %q not found", name)
}

func coerceAgentInput(input json.RawMessage) (string, []*schema.Message, error) {
	if len(input) == 0 || string(input) == "null" {
		return "", nil, fmt.Errorf("input is required")
	}
	var asString string
	if err := json.Unmarshal(input, &asString); err == nil {
		return asString, nil, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(input, &obj); err != nil {
		return "", nil, fmt.Errorf("invalid input: %w", err)
	}
	if t, ok := obj["text"].(string); ok && strings.TrimSpace(t) != "" {
		return t, nil, nil
	}
	if t, ok := obj["input"].(string); ok && strings.TrimSpace(t) != "" {
		return t, nil, nil
	}
	if t, ok := obj["message"].(string); ok && strings.TrimSpace(t) != "" {
		return t, nil, nil
	}
	b, _ := json.Marshal(obj)
	return string(b), nil, nil
}

func invokeTool(ctx context.Context, q *db.Queries, name string, input json.RawMessage) (json.RawMessage, error) {
	row, err := q.GetToolByName(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("tool %q not found", name)
	}
	if !row.Enabled {
		return nil, fmt.Errorf("tool %q is disabled", name)
	}
	args := input
	if len(args) == 0 {
		args = []byte("{}")
	}
	ctx = tools.WithHTTPInvokeScope(ctx, uuid.Nil, row.ID, row.Name)
	var (
		out    string
		invErr error
	)
	switch row.ToolType {
	case "mcp":
		res, err := tools.Invoke(ctx, q, row.ID, args)
		out, invErr = res.Result, err
	case "platform":
		if platformToolRunner == nil {
			return nil, fmt.Errorf("platform tools not wired for sandbox runtime")
		}
		out, invErr = platformToolRunner(ctx, q, row, args)
	case "web_search":
		tool, err := tools.WebSearchTool(q, row)
		if err != nil {
			return nil, err
		}
		out, invErr = tool.Run(ctx, args)
	default:
		return nil, fmt.Errorf("tool type %q not supported for sandbox runtime", row.ToolType)
	}
	if invErr != nil {
		return nil, invErr
	}
	// Prefer raw JSON result when possible.
	if json.Valid([]byte(out)) {
		return json.RawMessage(out), nil
	}
	return json.Marshal(map[string]any{"result": out})
}

func invokeModel(ctx context.Context, q *db.Queries, name string, input json.RawMessage) (json.RawMessage, error) {
	llm, err := q.GetLLMByName(ctx, name)
	if err != nil {
		if id, perr := uuid.Parse(name); perr == nil {
			llm, err = q.GetLLMByID(ctx, id)
		}
		if err != nil {
			return nil, fmt.Errorf("llm %q not found", name)
		}
	}
	if !llm.Enabled {
		return nil, fmt.Errorf("llm %q is disabled", name)
	}
	prompt, respFormat, err := coerceModelInput(input)
	if err != nil {
		return nil, err
	}
	cm, err := llmgateway.ChatModelForLLM(ctx, q, llm)
	if err != nil {
		return nil, err
	}
	msgs := []*schema.Message{schema.UserMessage(prompt)}
	if respFormat != "" {
		msgs = append([]*schema.Message{schema.SystemMessage("Respond with valid JSON only.")}, msgs...)
	}
	out, err := cm.Generate(ctx, msgs)
	if err != nil {
		return nil, err
	}
	content := ""
	if out != nil {
		content = out.Content
	}
	return json.Marshal(map[string]any{
		"content": content,
		"llm_id":  llm.ID.String(),
		"name":    llm.Name,
	})
}

func coerceModelInput(input json.RawMessage) (prompt, responseFormat string, err error) {
	if len(input) == 0 || string(input) == "null" {
		return "", "", fmt.Errorf("input is required")
	}
	var asString string
	if err := json.Unmarshal(input, &asString); err == nil {
		return asString, "", nil
	}
	var obj struct {
		Text           string `json:"text"`
		Input          string `json:"input"`
		Prompt         string `json:"prompt"`
		ResponseFormat string `json:"response_format"`
	}
	if err := json.Unmarshal(input, &obj); err != nil {
		return "", "", fmt.Errorf("invalid input: %w", err)
	}
	prompt = firstNonEmpty(obj.Text, obj.Input, obj.Prompt)
	if prompt == "" {
		return "", "", fmt.Errorf("input.text is required")
	}
	return prompt, obj.ResponseFormat, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
