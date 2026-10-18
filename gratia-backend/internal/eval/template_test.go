package eval_test

import (
	"strings"
	"testing"

	"gratia/internal/eval"
)

func TestTemplateBytes_CSV(t *testing.T) {
	body, ct, name, err := eval.TemplateBytes("csv")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "query,expected_answer,expected_behavior") {
		t.Fatalf("missing header: %q", body)
	}
	if ct != "text/csv; charset=utf-8" || name != "eval-dataset-template.csv" {
		t.Fatalf("ct=%s name=%s", ct, name)
	}
}

func TestTemplateBytes_JSONL(t *testing.T) {
	body, ct, name, err := eval.TemplateBytes("jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "\"query\"") {
		t.Fatalf("missing query key: %q", body)
	}
	if ct != "application/x-ndjson; charset=utf-8" || name != "eval-dataset-template.jsonl" {
		t.Fatalf("ct=%s name=%s", ct, name)
	}
}

func TestTemplateBytes_DefaultCSV(t *testing.T) {
	_, _, name, err := eval.TemplateBytes("")
	if err != nil || name != "eval-dataset-template.csv" {
		t.Fatalf("default: name=%s err=%v", name, err)
	}
}

func TestTemplateBytes_Invalid(t *testing.T) {
	_, _, _, err := eval.TemplateBytes("xml")
	if err == nil {
		t.Fatal("expected error")
	}
}
