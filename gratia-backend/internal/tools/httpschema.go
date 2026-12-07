package tools

import (
	"encoding/json"
	"fmt"

	"gratia/internal/agents"
)

// ValidateInvokeArgs checks the HTTP body against optional MCP input_schema.
// D15: no schema → body must be a JSON object; with schema → full JSON Schema
// validation, the same as the agent path (agents.ValidateToolArguments).
func ValidateInvokeArgs(args json.RawMessage, inputSchema map[string]interface{}) error {
	if len(args) == 0 {
		args = []byte("{}")
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(args, &obj); err != nil {
		return fmt.Errorf("body must be a JSON object")
	}
	if obj == nil {
		return fmt.Errorf("body must be a JSON object")
	}
	if len(inputSchema) == 0 {
		return nil
	}
	return agents.ValidateToolArguments(inputSchema, string(args))
}

// InputSchemaFromToolConfig extracts input_schema from MCP tool config JSON.
func InputSchemaFromToolConfig(config json.RawMessage) map[string]interface{} {
	if len(config) == 0 {
		return nil
	}
	var cfg struct {
		InputSchema map[string]interface{} `json:"input_schema"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil
	}
	return cfg.InputSchema
}
