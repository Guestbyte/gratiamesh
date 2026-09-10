package metrics

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteEvalPrometheus(t *testing.T) {
	RecordEvalRunFinished("failed", 0, 2)
	RecordEvalRunFinished("cancelled", 1, 0)
	var buf bytes.Buffer
	WriteEvalPrometheus(&buf)
	out := buf.String()
	for _, want := range []string{
		"gratiamesh_eval_runs_total{status=\"completed\"}",
		"gratiamesh_eval_runs_total{status=\"failed\"}",
		"gratiamesh_eval_runs_total{status=\"cancelled\"}",
		"gratiamesh_eval_cases_total{result=\"passed\"}",
		"gratiamesh_eval_cases_total{result=\"failed\"}",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
