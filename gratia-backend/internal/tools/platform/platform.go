// Package platform implements in-process GratiaMesh ops tools (tool_type=platform).
// Tools are catalog rows assigned via agent_tools; handlers live in a registry keyed by config.action.
package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/db"
)

const (
	defaultListLimit = 30
	maxListLimit     = 50
)

// Config is stored in gratia.tools.config for tool_type=platform.
type Config struct {
	Action      string                 `json:"action"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

type actionFunc func(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error)

var registry = map[string]actionFunc{}

func register(action string, fn actionFunc) {
	registry[action] = fn
}

// HasAction reports whether a platform action is registered.
func HasAction(action string) bool {
	_, ok := registry[strings.TrimSpace(action)]
	return ok
}

// KnownActions returns registered platform action names (sorted).
func KnownActions() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// PlatformTool builds an agents.Tool from a catalog row (tool_type must be platform).
func PlatformTool(_ context.Context, queries *db.Queries, row db.GratiaTool) (agents.Tool, error) {
	cfg, err := parseConfig(row.Config)
	if err != nil {
		return agents.Tool{}, err
	}
	fn, ok := registry[cfg.Action]
	if !ok {
		return agents.Tool{}, fmt.Errorf("tool %s: unknown platform action %q", row.Name, cfg.Action)
	}

	schema := cfg.InputSchema
	if schema == nil {
		schema = map[string]interface{}{"type": "object", "properties": map[string]interface{}{}}
	}
	description := strings.TrimSpace(row.Description.String)
	if description == "" {
		description = "GratiaMesh platform tool: " + cfg.Action
	}

	toolID := row.ID
	toolName := row.Name
	toolType := row.ToolType
	action := cfg.Action

	return agents.Tool{
		Name:        row.Name,
		Description: description,
		Parameters:  schema,
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			ctx = agents.WithToolExecMeta(ctx, agents.ToolExecMeta{
				Backend:  "platform",
				ToolType: toolType,
			})
			ctx = agents.WithToolInvocationTool(ctx, toolID, toolName)
			out, err := fn(ctx, queries, args)
			if err != nil {
				return "", fmt.Errorf("%s: %w", action, err)
			}
			return out, nil
		},
	}, nil
}

func parseConfig(raw []byte) (Config, error) {
	cfg := Config{}
	if len(raw) == 0 {
		return cfg, fmt.Errorf("empty config")
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("decode platform config: %w", err)
	}
	cfg.Action = strings.TrimSpace(cfg.Action)
	if cfg.Action == "" {
		return cfg, fmt.Errorf("missing action")
	}
	return cfg, nil
}

func encodeJSON(v interface{}) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func clampLimit(n int) int32 {
	if n <= 0 {
		return defaultListLimit
	}
	if n > maxListLimit {
		return maxListLimit
	}
	return int32(n)
}

func emptyArgs(args json.RawMessage) json.RawMessage {
	if len(args) == 0 || string(args) == "null" {
		return []byte("{}")
	}
	return args
}
