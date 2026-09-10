package eval_test

import (
	"strings"
	"testing"

	"gratia/internal/eval"
)

func TestExportBytes_CSV(t *testing.T) {
	body, ct, name, err := eval.ExportBytes("csv", []eval.Case{
		{Query: "q1", ExpectedAnswer: "a1", ExpectedBehavior: "b1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ct, "csv") || !strings.HasSuffix(name, ".csv") {
		t.Fatalf("%s %s", ct, name)
	}
	if !strings.Contains(string(body), "query,expected_answer,expected_behavior") {
		t.Fatalf("%s", body)
	}
	if !strings.Contains(string(body), "q1") {
		t.Fatalf("%s", body)
	}
}

func TestExportBytes_JSONL(t *testing.T) {
	body, _, name, err := eval.ExportBytes("jsonl", []eval.Case{{Query: "hello", ExpectedAnswer: "world"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(name, ".jsonl") {
		t.Fatal(name)
	}
	if !strings.Contains(string(body), `"query":"hello"`) {
		t.Fatalf("%s", body)
	}
}

func TestCaseFromStoredRow(t *testing.T) {
	c := eval.CaseFromStoredRow(
		[]byte(`{"query":"Q"}`),
		[]byte(`{"expected_answer":"A","expected_behavior":"B"}`),
	)
	if c.Query != "Q" || c.ExpectedAnswer != "A" || c.ExpectedBehavior != "B" {
		t.Fatalf("%+v", c)
	}
}
