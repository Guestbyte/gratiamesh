package agents

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	einojsonschema "github.com/eino-contrib/jsonschema"
	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	toolSchemaResource  = "https://gratiamesh.invalid/tool-schema.json"
	maxToolArgumentsLen = 1 << 20
	maxToolSchemaLen    = 256 << 10
)

func invalidToolArgumentsFeedback(loopDetected bool) string {
	feedback := map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":          "invalid_tool_arguments",
			"message":       "Arguments must match the registered JSON schema.",
			"loop_detected": loopDetected,
		},
	}
	encoded, _ := json.Marshal(feedback)
	return string(encoded)
}

func hashToolArguments(args string) string {
	sum := sha256.Sum256([]byte(args))
	return hex.EncodeToString(sum[:])
}

// ValidateToolArguments requires an object even for legacy tools without a
// declared schema. Empty schemas retain legacy object-argument behavior; a
// declared but malformed schema fails closed rather than silently bypassing it.
func ValidateToolArguments(parameters map[string]interface{}, args string) error {
	if args == "" {
		args = "{}"
	}
	if len(args) > maxToolArgumentsLen {
		return fmt.Errorf("tool arguments exceed the %d-byte limit", maxToolArgumentsLen)
	}
	var instance map[string]interface{}
	if err := json.Unmarshal([]byte(args), &instance); err != nil || instance == nil {
		return fmt.Errorf("arguments must be a JSON object")
	}
	if len(parameters) == 0 {
		return nil
	}

	schemaBytes, err := json.Marshal(parameters)
	if err != nil {
		return fmt.Errorf("encode registered schema: %w", err)
	}
	if len(schemaBytes) > maxToolSchemaLen {
		return fmt.Errorf("registered tool schema exceeds the %d-byte limit", maxToolSchemaLen)
	}
	// Use the schema type already used by Eino tool binding to ensure registered
	// schemas are compatible with the exact schema representation advertised.
	var einoSchema einojsonschema.Schema
	if err := json.Unmarshal(schemaBytes, &einoSchema); err != nil {
		return fmt.Errorf("decode registered schema: %w", err)
	}
	schemaBytes, err = einoSchema.MarshalJSON()
	if err != nil {
		return fmt.Errorf("encode registered schema: %w", err)
	}

	var document any
	decoder := json.NewDecoder(bytes.NewReader(schemaBytes))
	decoder.UseNumber()
	if err := decoder.Decode(&document); err != nil {
		return fmt.Errorf("decode registered schema: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(rejectExternalSchemaLoader{})
	if err := compiler.AddResource(toolSchemaResource, document); err != nil {
		return fmt.Errorf("register tool schema: %w", err)
	}
	compiled, err := compiler.Compile(toolSchemaResource)
	if err != nil {
		return fmt.Errorf("compile tool schema: %w", err)
	}
	if err := compiled.Validate(instance); err != nil {
		return fmt.Errorf("arguments do not match registered schema: %w", err)
	}
	return nil
}

type rejectExternalSchemaLoader struct{}

func (rejectExternalSchemaLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("external schema reference %q is not permitted", url)
}
