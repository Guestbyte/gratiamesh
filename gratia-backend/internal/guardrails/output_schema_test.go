package guardrails

import "testing"

func TestCheckOutputSchema_EmptyAllows(t *testing.T) {
	d := CheckOutputSchema(OutputSchemaCheckInput{Content: "not json"})
	if !d.Allow || !d.SchemaOK {
		t.Fatalf("empty schema should allow: %+v", d)
	}
}

func TestCheckOutputSchema_ValidObject(t *testing.T) {
	schema := []byte(`{"type":"object","required":["order_id"],"properties":{"order_id":{"type":"string"}},"additionalProperties":false}`)
	d := CheckOutputSchema(OutputSchemaCheckInput{
		Schema:  schema,
		Content: `{"order_id":"A-1"}`,
	})
	if !d.Allow || !d.SchemaOK {
		t.Fatalf("valid: %+v", d)
	}
}

func TestCheckOutputSchema_FencedJSON(t *testing.T) {
	schema := []byte(`{"type":"object","required":["ok"],"properties":{"ok":{"type":"boolean"}}}`)
	d := CheckOutputSchema(OutputSchemaCheckInput{
		Schema:  schema,
		Content: "```json\n{\"ok\":true}\n```",
	})
	if !d.Allow {
		t.Fatalf("fenced: %+v", d)
	}
}

func TestCheckOutputSchema_MissingRequired(t *testing.T) {
	schema := []byte(`{"type":"object","required":["order_id"],"properties":{"order_id":{"type":"string"}}}`)
	d := CheckOutputSchema(OutputSchemaCheckInput{
		Schema:  schema,
		Content: `{"other":1}`,
	})
	if d.Allow || d.SchemaOK {
		t.Fatalf("should fail: %+v", d)
	}
	if d.Message != DefaultOutputSchemaMessage {
		t.Fatalf("public message = %q", d.Message)
	}
	if stringsContainsJSONBlob(d.SchemaError) {
		t.Fatalf("schema_error leaked blob: %q", d.SchemaError)
	}
}

func TestCheckOutputSchema_ProseFails(t *testing.T) {
	schema := []byte(`{"type":"object"}`)
	d := CheckOutputSchema(OutputSchemaCheckInput{Schema: schema, Content: "Sure, here is your order."})
	if d.Allow {
		t.Fatal("prose should fail")
	}
}

func TestCompileOutputSchemaForStore_RejectsExternalRef(t *testing.T) {
	_, err := CompileOutputSchemaForStore([]byte(`{"$ref":"https://example.com/schema.json"}`))
	if err == nil {
		t.Fatal("expected external $ref reject")
	}
}

func TestCompileOutputSchemaForStore_OK(t *testing.T) {
	raw, err := CompileOutputSchemaForStore([]byte(`{"type":"object","properties":{"x":{"type":"string"}}}`))
	if err != nil || len(raw) == 0 {
		t.Fatalf("compile: %v %q", err, raw)
	}
}

func stringsContainsJSONBlob(s string) bool {
	return len(s) > 0 && (containsByte(s, '{') || containsByte(s, '[')) && s != "schema validation failed"
}

func containsByte(s string, b byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return true
		}
	}
	return false
}
