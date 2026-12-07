package tools

import (
	"encoding/json"
	"testing"
)

func TestValidateInvokeArgs_ObjectRequired(t *testing.T) {
	if err := ValidateInvokeArgs([]byte(`[]`), nil); err == nil {
		t.Fatal("expected error for array body")
	}
	if err := ValidateInvokeArgs([]byte(`"x"`), nil); err == nil {
		t.Fatal("expected error for string body")
	}
	if err := ValidateInvokeArgs([]byte(`{}`), nil); err != nil {
		t.Fatalf("empty object: %v", err)
	}
	if err := ValidateInvokeArgs(nil, nil); err != nil {
		t.Fatalf("nil args as {}: %v", err)
	}
	if err := ValidateInvokeArgs([]byte(`null`), nil); err == nil {
		t.Fatal("expected error for json null")
	}
}

func TestValidateInvokeArgs_RequiredFields(t *testing.T) {
	schema := map[string]interface{}{
		"type":     "object",
		"required": []interface{}{"expediente"},
	}
	if err := ValidateInvokeArgs([]byte(`{}`), schema); err == nil {
		t.Fatal("expected missing required")
	}
	if err := ValidateInvokeArgs([]byte(`{"expediente":"1"}`), schema); err != nil {
		t.Fatalf("ok: %v", err)
	}
	if err := ValidateInvokeArgs([]byte(`{"expediente":1,"extra":true}`), schema); err != nil {
		t.Fatalf("extra keys allowed: %v", err)
	}
}

func TestInputSchemaFromToolConfig(t *testing.T) {
	raw := json.RawMessage(`{"mcp_server_name":"s","input_schema":{"type":"object","required":["a"]}}`)
	s := InputSchemaFromToolConfig(raw)
	if s == nil || s["type"] != "object" {
		t.Fatalf("schema=%v", s)
	}
}

func TestValidateInvokeArgs_FullJSONSchema(t *testing.T) {
	schema := map[string]interface{}{
		"type":       "object",
		"required":   []interface{}{"n"},
		"properties": map[string]interface{}{"n": map[string]interface{}{"type": "integer"}},
	}
	if err := ValidateInvokeArgs([]byte(`{"n":"x"}`), schema); err == nil {
		t.Fatal("wrong type must fail, not only missing required")
	}
	if err := ValidateInvokeArgs([]byte(`{"n":2}`), schema); err != nil {
		t.Fatalf("valid: %v", err)
	}
}
