package contextpolicy

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

func TestPruneRetainsSandboxResults(t *testing.T) {
	exec := `{"exit_code":0,"stdout":"TOTAL:450.5","truncated":false}`
	published := `{"file_name":"ventas_resumen.xlsx","version":1}`
	history := []*schema.Message{{Role: schema.User, Content: "analyze"}}
	for _, tc := range [][2]string{
		{"sandbox_exec", exec},
		{"sandbox_publish_artifact", published},
		{"sandbox_read_file", "file content"},
		{"sandbox_list_files", "files"},
		{"sandbox_list_files", "files"},
	} {
		history = append(history,
			&schema.Message{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: tc[0]}}},
			&schema.Message{Role: schema.Tool, Name: tc[0], Content: tc[1]})
	}
	out := PruneOldToolResults(PruneOldToolResults(history, 2), 2)
	if out[2].Content != exec || out[4].Content != published {
		t.Fatalf("sandbox results lost: %q, %q", out[2].Content, out[4].Content)
	}
	if !strings.HasPrefix(out[6].Content, "[pruned:") {
		t.Fatalf("expected old file read to be pruned, got %q", out[6].Content)
	}
}

func TestTruncateSandboxExecResult(t *testing.T) {
	small := `{"exit_code":0,"stdout":"TOTAL:450.5"}`
	if got := TruncateSandboxExecResult(small, 4000); got != small {
		t.Fatalf("small result changed: %s", got)
	}
	b, _ := json.Marshal(map[string]any{
		"exit_code": 2,
		"stdout":    "<untrusted_sandbox_output>\nSTART" + strings.Repeat("á", 5000) + "TOTAL:450.5\n</untrusted_sandbox_output>",
		"stderr":    "<untrusted_sandbox_output>\n" + strings.Repeat("e", 5000) + "\n</untrusted_sandbox_output>",
	})
	got := TruncateSandboxExecResult(string(b), 4000)
	var out struct {
		ExitCode  int    `json:"exit_code"`
		Stdout    string `json:"stdout"`
		Stderr    string `json:"stderr"`
		Truncated bool   `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(got), &out); err != nil {
		t.Fatalf("invalid JSON: %v: %s", err, got)
	}
	if utf8.RuneCountInString(got) > 4000 || out.ExitCode != 2 || !out.Truncated ||
		!strings.Contains(out.Stdout, "START") || !strings.Contains(out.Stdout, "TOTAL:450.5") ||
		!strings.HasSuffix(out.Stdout, "</untrusted_sandbox_output>") || out.Stderr == "" {
		t.Fatalf("unexpected truncated result (%d chars): %+v", utf8.RuneCountInString(got), out)
	}
}
