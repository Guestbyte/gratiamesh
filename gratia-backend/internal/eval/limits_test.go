package eval_test

import (
	"strings"
	"testing"

	"gratia/internal/eval"
)

func TestNormalizeCases_OK(t *testing.T) {
	rows, err := eval.NormalizeCases([]eval.Case{
		{Query: "q1", ExpectedAnswer: "a1"},
		{Query: "q2", ExpectedBehavior: "must cite policy"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("len=%d", len(rows))
	}
	if rows[0].Input["query"] != "q1" || rows[0].Expected["answer"] != "a1" {
		t.Fatalf("row0=%+v", rows[0])
	}
	if rows[1].Expected["expected_behavior"] != "must cite policy" {
		t.Fatalf("row1=%+v", rows[1])
	}
}

func TestNormalizeCases_Empty(t *testing.T) {
	_, err := eval.NormalizeCases(nil)
	if err != eval.ErrEmptyImport {
		t.Fatalf("got %v", err)
	}
}

func TestNormalizeCases_TooMany(t *testing.T) {
	cases := make([]eval.Case, eval.MaxRowsPerVersion+1)
	for i := range cases {
		cases[i] = eval.Case{Query: "q", ExpectedAnswer: "a"}
	}
	_, err := eval.NormalizeCases(cases)
	if err == nil || !strings.Contains(err.Error(), "too many") {
		t.Fatalf("got %v", err)
	}
}

func TestNormalizeCases_MissingExpected(t *testing.T) {
	_, err := eval.NormalizeCases([]eval.Case{{Query: "only query"}})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestChecksumStable(t *testing.T) {
	rows, err := eval.NormalizeCases([]eval.Case{
		{Query: "q", ExpectedAnswer: "a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := eval.ChecksumRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	b, err := eval.ChecksumRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	if a != b || len(a) != 64 {
		t.Fatalf("checksum a=%s b=%s", a, b)
	}
}

func TestParseImport_JSONL(t *testing.T) {
	raw := `{"query":"hola","expected_answer":"mundo"}
{"query":"foo","expected_behavior":"bar"}
`
	cases, err := eval.ParseImport(strings.NewReader(raw), "application/x-ndjson", "x.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 {
		t.Fatalf("len=%d", len(cases))
	}
}

func TestParseImport_JSONArray(t *testing.T) {
	raw := `[{"query":"hola","expected_answer":"mundo"}]`
	cases, err := eval.ParseImport(strings.NewReader(raw), "application/json", "x.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 1 || cases[0].Query != "hola" {
		t.Fatalf("%+v", cases)
	}
}

func TestParseImport_CSV(t *testing.T) {
	raw := "query,expected_answer,expected_behavior\n" +
		"¿Vacaciones?,25 días,citar política\n"
	cases, err := eval.ParseImport(strings.NewReader(raw), "text/csv", "x.csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 1 || cases[0].ExpectedAnswer != "25 días" {
		t.Fatalf("%+v", cases)
	}
}

func TestParseImport_TooBig(t *testing.T) {
	big := strings.Repeat("a", eval.MaxImportFileBytes+2)
	_, err := eval.ParseImport(strings.NewReader(big), "text/plain", "x.jsonl")
	if err != eval.ErrImportFileTooBig {
		t.Fatalf("got %v", err)
	}
}

func TestValidateStage(t *testing.T) {
	if err := eval.ValidateStage("curated"); err != nil {
		t.Fatal(err)
	}
	if err := eval.ValidateStage("nope"); err == nil {
		t.Fatal("expected error")
	}
}

func TestExceedsRecommended(t *testing.T) {
	if eval.ExceedsRecommended(eval.RecommendedRows) {
		t.Fatal("boundary")
	}
	if !eval.ExceedsRecommended(eval.RecommendedRows + 1) {
		t.Fatal("expected exceed")
	}
}
