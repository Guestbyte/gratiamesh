package guardrails

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	KindOutputSchema = "output_schema"

	DefaultOutputSchemaMessage = "Final answer does not match the configured output schema."

	maxOutputSchemaLen   = 256 << 10
	maxOutputInstanceLen = 1 << 20
	outputSchemaResource = "https://gratiamesh.invalid/output-schema.json"
	maxNumberExponentOut = 10_000
)

// OutputSchemaCheckInput is the post-response payload for agents.output_schema.
type OutputSchemaCheckInput struct {
	Schema  []byte
	Content string
}

// OutputSchemaDecision is the result of CheckOutputSchema.
type OutputSchemaDecision struct {
	Allow         bool
	Message       string // safe public message (no instance values)
	SchemaOK      bool
	SchemaError   string // safe short error for ops (paths only when possible)
}

// CheckOutputSchema validates the assistant content against an optional JSON Schema.
// Empty/null schema → allow. Fail closed on uncompilable schema.
func CheckOutputSchema(in OutputSchemaCheckInput) OutputSchemaDecision {
	raw := bytes.TrimSpace(in.Schema)
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return OutputSchemaDecision{Allow: true, SchemaOK: true}
	}
	if len(raw) > maxOutputSchemaLen {
		return OutputSchemaDecision{
			Allow:       false,
			Message:     DefaultOutputSchemaMessage,
			SchemaError: "output_schema exceeds size limit",
		}
	}
	content, ok := extractJSONPayload(in.Content)
	if !ok {
		return OutputSchemaDecision{
			Allow:       false,
			Message:     DefaultOutputSchemaMessage,
			SchemaError: "answer is not valid JSON",
		}
	}
	if len(content) > maxOutputInstanceLen {
		return OutputSchemaDecision{
			Allow:       false,
			Message:     DefaultOutputSchemaMessage,
			SchemaError: "answer exceeds size limit",
		}
	}
	if err := validateAgainstSchema(raw, content); err != nil {
		return OutputSchemaDecision{
			Allow:       false,
			Message:     DefaultOutputSchemaMessage,
			SchemaError: sanitizeSchemaError(err),
		}
	}
	return OutputSchemaDecision{Allow: true, SchemaOK: true}
}

// CompileOutputSchemaForStore dry-runs schema compile at agent save time.
func CompileOutputSchemaForStore(raw []byte) ([]byte, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if string(raw) == "{}" {
		return nil, nil
	}
	if len(raw) > maxOutputSchemaLen {
		return nil, fmt.Errorf("output_schema exceeds the %d-byte limit", maxOutputSchemaLen)
	}
	var probe any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&probe); err != nil {
		return nil, fmt.Errorf("output_schema must be valid JSON: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("output_schema must contain exactly one JSON value")
	}
	if err := validateJSONNumberExponentsLocal(probe); err != nil {
		return nil, fmt.Errorf("invalid output_schema: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(rejectExternalLoader{})
	if err := compiler.AddResource(outputSchemaResource, probe); err != nil {
		return nil, fmt.Errorf("register output_schema: %w", err)
	}
	if _, err := compiler.Compile(outputSchemaResource); err != nil {
		return nil, fmt.Errorf("compile output_schema: %w", err)
	}
	return raw, nil
}

func extractJSONPayload(content string) (string, bool) {
	s := strings.TrimSpace(content)
	if s == "" {
		return "", false
	}
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSpace(s)
		if strings.HasPrefix(strings.ToLower(s), "json") {
			s = strings.TrimSpace(s[4:])
		}
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return "", false
	}
	out, err := json.Marshal(v)
	if err != nil {
		return "", false
	}
	return string(out), true
}

func validateAgainstSchema(schemaBytes []byte, instanceJSON string) error {
	var schemaDoc any
	sdec := json.NewDecoder(bytes.NewReader(schemaBytes))
	sdec.UseNumber()
	if err := sdec.Decode(&schemaDoc); err != nil {
		return fmt.Errorf("decode schema: %w", err)
	}
	if err := validateJSONNumberExponentsLocal(schemaDoc); err != nil {
		return err
	}

	idec := json.NewDecoder(strings.NewReader(instanceJSON))
	idec.UseNumber()
	var instance any
	if err := idec.Decode(&instance); err != nil {
		return fmt.Errorf("decode instance: %w", err)
	}
	if err := validateJSONNumberExponentsLocal(instance); err != nil {
		return err
	}

	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(rejectExternalLoader{})
	if err := compiler.AddResource(outputSchemaResource, schemaDoc); err != nil {
		return fmt.Errorf("register schema: %w", err)
	}
	compiled, err := compiler.Compile(outputSchemaResource)
	if err != nil {
		return fmt.Errorf("compile schema: %w", err)
	}
	if err := compiled.Validate(instance); err != nil {
		return err
	}
	return nil
}

func sanitizeSchemaError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	// Drop likely instance values: keep short, stable summary.
	if len(msg) > 180 {
		msg = msg[:180] + "…"
	}
	// Avoid echoing large JSON blobs from the validator.
	if strings.Contains(msg, "{") || strings.Contains(msg, "[") {
		return "schema validation failed"
	}
	return msg
}

type rejectExternalLoader struct{}

func (rejectExternalLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("external schema reference %q is not permitted", url)
}

func validateJSONNumberExponentsLocal(value any) error {
	switch value := value.(type) {
	case json.Number:
		raw := value.String()
		exponentIndex := strings.IndexAny(raw, "eE")
		if exponentIndex < 0 {
			return nil
		}
		exp, err := strconv.ParseInt(raw[exponentIndex+1:], 10, 64)
		if err != nil || exp > maxNumberExponentOut || exp < -maxNumberExponentOut {
			return fmt.Errorf("numeric exponent exceeds the supported safety limit")
		}
	case map[string]any:
		for _, child := range value {
			if err := validateJSONNumberExponentsLocal(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			if err := validateJSONNumberExponentsLocal(child); err != nil {
				return err
			}
		}
	}
	return nil
}
