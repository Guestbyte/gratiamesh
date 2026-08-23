package cmd

import (
	"encoding/json"
	"testing"
)

func TestLookupResource(t *testing.T) {
	r, err := lookupResource("agents")
	if err != nil || r.ListPath != "/api/v1/agents" {
		t.Fatalf("%+v %v", r, err)
	}
	_, err = lookupResource("nope")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseApplyDocs(t *testing.T) {
	single := []byte(`{"apiVersion":"gratia/v1","kind":"Knowledge","metadata":{"name":"k1"},"spec":{"description":"d"}}`)
	docs, err := parseApplyDocs(single)
	if err != nil || len(docs) != 1 || docs[0].Kind != "Knowledge" {
		t.Fatalf("%v %v", docs, err)
	}
	arr := []byte(`[{"kind":"Agent","metadata":{"name":"a"},"spec":{}},{"kind":"Tool","metadata":{"name":"t"},"spec":{}}]`)
	docs, err = parseApplyDocs(arr)
	if err != nil || len(docs) != 2 {
		t.Fatalf("%v %v", docs, err)
	}
}

func TestKindToResource(t *testing.T) {
	for _, k := range []string{"Agent", "LLM", "Knowledge", "Tool", "MCPServer", "Sandbox", "User"} {
		if _, err := kindToResource(k); err != nil {
			t.Fatal(k, err)
		}
	}
}

func TestExtractChatContent(t *testing.T) {
	raw := []byte(`{"choices":[{"message":{"content":"hello"}}]}`)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if extractChatContent(m) != "hello" {
		t.Fatal(extractChatContent(m))
	}
}
