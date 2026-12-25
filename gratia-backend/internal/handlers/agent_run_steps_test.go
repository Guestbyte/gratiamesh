package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/runstep"
)

func TestStreamStepFuncWritesSSE(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "text/event-stream")
	fn := streamStepFunc(rec, true)
	if fn == nil {
		t.Fatal("expected writer")
	}
	fn(runstep.Step{Seq: 1, ID: "tool:1", Kind: "tool_end", Status: "done", Label: "Finished search knowledge"})
	body := rec.Body.String()
	if !strings.HasPrefix(body, "event: step\n") || !strings.Contains(body, "Finished search knowledge") {
		t.Fatalf("body=%s", body)
	}
	if streamStepFunc(rec, false) != nil {
		t.Fatal("disabled emitter")
	}
}

func TestParseExecutionStepsFromMetadata(t *testing.T) {
	raw := []byte(`{"execution_steps":[{"seq":2,"id":"tool:1","kind":"tool_end","status":"done","label":"search knowledge completada"}]}`)
	steps := parseExecutionSteps(raw)
	if len(steps) != 1 || steps[0].Seq != 2 || steps[0].Status != "done" {
		t.Fatalf("%+v", steps)
	}
	if parseExecutionSteps([]byte(`{}`)) != nil {
		t.Fatal("empty")
	}
}

func TestParseExecutionStepsKeepsStyle(t *testing.T) {
	raw := []byte(`{"execution_steps":[{"seq":1,"id":"progress:1","kind":"progress","status":"done","label":"Voy a buscar esa información.","style":"timeline"}]}`)
	steps := parseExecutionSteps(raw)
	if len(steps) != 1 || steps[0].Style != "timeline" {
		t.Fatalf("style lost on read: %+v", steps)
	}
}
