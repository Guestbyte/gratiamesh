package agents

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	toolSchemaResource  = "https://gratiamesh.invalid/tool-schema.json"
	maxToolArgumentsLen = 1 << 20
	maxToolSchemaLen    = 256 << 10
	maxNumberExponent   = 10_000
)

func invalidToolArgumentsFeedback(loopDetected bool, detail string) string {
	msg := "Arguments must match the registered JSON schema."
	detail = strings.TrimSpace(detail)
	if detail != "" {
		msg = detail
	}
	feedback := map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":          "invalid_tool_arguments",
			"message":       msg,
			"loop_detected": loopDetected,
		},
	}
	encoded, _ := json.Marshal(feedback)
	return string(encoded)
}

// NormalizeToolArguments coerces common LLM mistakes (numeric strings, query
// aliases) before schema validation. Returns the original args when not a JSON object.
func NormalizeToolArguments(parameters map[string]interface{}, args string) string {
	args = strings.TrimSpace(args)
	if args == "" {
		args = "{}"
	}
	if len(args) > maxToolArgumentsLen {
		return args
	}
	decoder := json.NewDecoder(strings.NewReader(args))
	decoder.UseNumber()
	var obj map[string]interface{}
	if err := decoder.Decode(&obj); err != nil || obj == nil {
		return args
	}
	if err := decoder.Decode(new(interface{})); err != io.EOF {
		return args
	}

	props, _ := parameters["properties"].(map[string]interface{})
	if props != nil {
		for key, spec := range props {
			rawSpec, _ := spec.(map[string]interface{})
			if rawSpec == nil {
				continue
			}
			typeName, _ := rawSpec["type"].(string)
			val, ok := obj[key]
			if !ok {
				continue
			}
			switch typeName {
			case "integer":
				if coerced, ok := coerceJSONInteger(val); ok {
					obj[key] = coerced
				}
			case "number":
				if coerced, ok := coerceJSONNumber(val); ok {
					obj[key] = coerced
				}
			}
		}
		if _, hasQuery := props["query"]; hasQuery {
			q, _ := obj["query"].(string)
			if strings.TrimSpace(q) == "" {
				for _, alt := range []string{"q", "search", "tool_query", "text", "input"} {
					if s, ok := obj[alt].(string); ok && strings.TrimSpace(s) != "" {
						obj["query"] = strings.TrimSpace(s)
						break
					}
				}
			}
		}
	}

	out, err := json.Marshal(obj)
	if err != nil {
		return args
	}
	return string(out)
}

func coerceJSONInteger(v interface{}) (int64, bool) {
	switch x := v.(type) {
	case json.Number:
		i, err := x.Int64()
		return i, err == nil
	case float64:
		return int64(x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		i, err := strconv.ParseInt(s, 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
}

func coerceJSONNumber(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case float64:
		return x, true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func hashToolArguments(args string) string {
	if len(args) > maxToolArgumentsLen {
		args = args[:maxToolArgumentsLen]
	}
	sum := sha256.Sum256([]byte(args))
	return hex.EncodeToString(sum[:])
}

func validateJSONNumberExponents(value interface{}) error {
	switch value := value.(type) {
	case json.Number:
		raw := value.String()
		exponentIndex := strings.IndexAny(raw, "eE")
		if exponentIndex < 0 {
			return nil
		}
		exponent, err := strconv.ParseInt(raw[exponentIndex+1:], 10, 64)
		if err != nil || exponent > maxNumberExponent || exponent < -maxNumberExponent {
			return fmt.Errorf("numeric exponent exceeds the supported safety limit")
		}
	case map[string]interface{}:
		for _, child := range value {
			if err := validateJSONNumberExponents(child); err != nil {
				return err
			}
		}
	case []interface{}:
		for _, child := range value {
			if err := validateJSONNumberExponents(child); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateToolArguments requires an object even for legacy tools without a
// declared schema. Empty schemas retain legacy object-argument behavior; a
// declared but malformed schema fails closed rather than silently bypassing it.
func ValidateToolArguments(parameters map[string]interface{}, args string) error {
	args = NormalizeToolArguments(parameters, args)
	if args == "" {
		args = "{}"
	}
	if len(args) > maxToolArgumentsLen {
		return fmt.Errorf("tool arguments exceed the %d-byte limit", maxToolArgumentsLen)
	}
	argumentDecoder := json.NewDecoder(strings.NewReader(args))
	argumentDecoder.UseNumber()
	var instance map[string]interface{}
	if err := argumentDecoder.Decode(&instance); err != nil || instance == nil {
		return fmt.Errorf("arguments must be a JSON object")
	}
	if err := argumentDecoder.Decode(new(interface{})); err != io.EOF {
		return fmt.Errorf("arguments must contain exactly one JSON object")
	}
	if len(parameters) == 0 {
		return nil
	}
	if err := validateJSONNumberExponents(instance); err != nil {
		return err
	}

	schemaBytes, err := json.Marshal(parameters)
	if err != nil {
		return fmt.Errorf("encode registered schema: %w", err)
	}
	if len(schemaBytes) > maxToolSchemaLen {
		return fmt.Errorf("registered tool schema exceeds the %d-byte limit", maxToolSchemaLen)
	}

	var document interface{}
	decoder := json.NewDecoder(bytes.NewReader(schemaBytes))
	decoder.UseNumber()
	if err := decoder.Decode(&document); err != nil {
		return fmt.Errorf("decode registered schema: %w", err)
	}
	if err := validateJSONNumberExponents(document); err != nil {
		return fmt.Errorf("invalid registered tool schema: %w", err)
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
