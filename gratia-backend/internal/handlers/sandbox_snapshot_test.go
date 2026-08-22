package handlers

import (
	"encoding/json"
	"testing"
)

// Snapshot shape consumed by sandbox/mcp-runner-py/main.py (Phase 0 contract).
func TestSandboxPublishedSnapshotJSONShape(t *testing.T) {
	raw := []byte(`{
		"name": "poc-python",
		"runtime_language": "python",
		"commands": [
			{
				"name": "add",
				"description": "sum",
				"input_schema": {"type":"object","properties":{"numbers":{"type":"array"}}},
				"source_code": "def execute(input: dict) -> dict:\n    return {\"ok\": True}\n"
			}
		]
	}`)
	var snap sandboxPublishedSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if snap.Name != "poc-python" {
		t.Fatalf("name=%q", snap.Name)
	}
	if len(snap.Commands) != 1 || snap.Commands[0].Name != "add" {
		t.Fatalf("commands=%+v", snap.Commands)
	}
	if len(snap.Commands[0].SourceCode) == 0 {
		t.Fatal("source_code required for runner exec()")
	}
}
