package agentrun

import (
	"context"
	"encoding/json"
	"fmt"

	"gratia/internal/agents"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

// gratiaToolAdapter wraps a GratiaMesh agents.Tool as an Eino
// tool.InvokableTool so it can be exposed to a ChatModelAgent's
// ToolsConfig.
type gratiaToolAdapter struct {
	t agents.Tool
}

// Info returns the tool metadata. The Parameters map is converted to a
// jsonschema.Schema so eino's parameter validation works out of the box.
func (a *gratiaToolAdapter) Info(_ context.Context) (*schema.ToolInfo, error) {
	params, err := buildParamsSchema(a.t.Parameters)
	if err != nil {
		return nil, fmt.Errorf("tool %q schema: %w", a.t.Name, err)
	}
	return &schema.ToolInfo{
		Name: a.t.Name,
		Desc: a.t.Description,
		ParamsOneOf: schema.NewParamsOneOfByJSONSchema(params),
	}, nil
}

// InvokableRun executes the tool. The raw JSON arguments are passed
// through unchanged to the GratiaMesh Tool.Run callback, which is
// responsible for its own argument parsing.
func (a *gratiaToolAdapter) InvokableRun(ctx context.Context, argsInJSON string, _ ...tool.Option) (string, error) {
	out, err := a.t.Run(ctx, json.RawMessage(argsInJSON))
	if err != nil {
		return "", fmt.Errorf("tool %q: %w", a.t.Name, err)
	}
	return out, nil
}

// gratiaToolToEino converts a single GratiaMesh agents.Tool to an Eino
// tool.InvokableTool.
func gratiaToolToEino(t agents.Tool) (tool.InvokableTool, error) {
	name := t.Name
	if name == "" {
		return nil, fmt.Errorf("agentrun: tool name is required")
	}
	return &gratiaToolAdapter{t: t}, nil
}

// gratiaToolsToEino converts a slice of GratiaMesh tools into the
// []tool.BaseTool slice that compose.ToolsNodeConfig.Tools expects.
// Tools with empty names are skipped (logged in dev via callers).
func gratiaToolsToEino(tools []agents.Tool) ([]tool.BaseTool, error) {
	out := make([]tool.BaseTool, 0, len(tools))
	for _, t := range tools {
		if t.Name == "" {
			continue
		}
		bt, err := gratiaToolToEino(t)
		if err != nil {
			return nil, err
		}
		out = append(out, bt)
	}
	return out, nil
}

// buildParamsSchema converts a GratiaMesh Parameters map (JSON Schema
// fragment) to a *jsonschema.Schema that schema.NewParamsOneOfByJSONSchema
// understands. The round-trip via JSON marshal ensures types are kept
// consistent.
func buildParamsSchema(params map[string]interface{}) (*jsonschema.Schema, error) {
	if len(params) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal params: %w", err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("unmarshal params: %w", err)
	}
	return &s, nil
}
