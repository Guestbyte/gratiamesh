package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"

	"gratia/internal/dataproducts"
	"gratia/internal/textgraphsvc"
)

func TestParseMaterializeLLMRecords(t *testing.T) {
	schema := dataproducts.AttributeSchema{
		Fields: []dataproducts.AttributeField{
			{Name: "party_name", Type: "text"},
			{Name: "amount_eur", Type: "numeric"},
		},
	}
	raw := "```json\n{\"records\":[{\"party_name\":\"Acme\",\"amount_eur\":\"10\",\"extra\":\"drop\"},{\"party_name\":\"\"}]}\n```"
	rows, err := parseMaterializeLLMRecords(raw, schema)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows=%d %#v", len(rows), rows)
	}
	if rows[0]["party_name"] != "Acme" {
		t.Fatalf("%#v", rows[0])
	}
	if _, ok := rows[0]["extra"]; ok {
		t.Fatal("extra key leaked")
	}
}

func TestParseMaterializeLLMRecordsBareArray(t *testing.T) {
	schema := dataproducts.AttributeSchema{
		Fields: []dataproducts.AttributeField{{Name: "title", Type: "text"}},
	}
	rows, err := parseMaterializeLLMRecords(`[{"title":"Hello"}]`, schema)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["title"] != "Hello" {
		t.Fatalf("%#v", rows)
	}
}

func TestExtractRecordsViaLLMStub(t *testing.T) {
	schema := dataproducts.AttributeSchema{
		Fields: []dataproducts.AttributeField{
			{Name: "party_name", Type: "text", Description: "Counterparty"},
			{Name: "amount_eur", Type: "numeric"},
		},
	}
	stub := &stubLLM{content: `{"records":[{"party_name":"Beta SA","amount_eur":42}]}`}
	rows := extractRecordsViaLLM(context.Background(), stub, "test-model", schema, "contract.pdf", "Party: Beta SA. Total: 42 EUR.", "")
	if len(rows) != 1 || rows[0]["party_name"] != "Beta SA" {
		t.Fatalf("%#v", rows)
	}
	if stub.calls != 1 {
		t.Fatalf("calls=%d", stub.calls)
	}
	if stub.last.JSONMode != true || stub.last.Temperature != 0 {
		t.Fatalf("%#v", stub.last)
	}
}

func TestNeedsLLMExtract(t *testing.T) {
	if needsLLMExtract("a.csv") || needsLLMExtract("b.JSON") {
		t.Fatal("csv/json should not use LLM")
	}
	if !needsLLMExtract("c.pdf") || !needsLLMExtract("note.txt") {
		t.Fatal("prose should use LLM")
	}
}

func TestTruncateRunes(t *testing.T) {
	s := truncateRunes("abcdefghij", 5)
	if !strings.HasPrefix(s, "abcde") || !strings.Contains(s, "truncated") {
		t.Fatalf("%q", s)
	}
}

type stubLLM struct {
	content string
	calls   int
	last    textgraphsvc.CompletionRequest
}

func (s *stubLLM) Complete(ctx context.Context, req textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
	s.calls++
	s.last = req
	return textgraphsvc.CompletionResponse{Content: s.content}, nil
}

func TestMaterializeCoerceFalsePreservesIdentifiers(t *testing.T) {
	off := false
	schema := dataproducts.AttributeSchema{
		Fields: []dataproducts.AttributeField{
			{Name: "sku", Type: "text", Coerce: &off},
			{Name: "qty", Type: "int"},
		},
	}
	csv := extractCSVRecords("sku,qty\n00042,3\n", schema)
	if len(csv) != 1 || csv[0]["sku"] != "00042" {
		t.Fatalf("csv=%#v", csv)
	}
	js := extractJSONRecords(`[{"sku":"00042","qty":3},{"sku":12345678901234567890,"qty":1}]`, schema)
	if len(js) != 2 || js[0]["sku"] != "00042" || js[1]["sku"] != "12345678901234567890" {
		t.Fatalf("json=%#v", js)
	}
	if js[0]["qty"] != float64(3) {
		t.Fatalf("qty must keep legacy float64: %#v", js[0]["qty"])
	}
	llm, err := parseMaterializeLLMRecords(`{"records":[{"sku":7,"qty":2}]}`, schema)
	if err != nil || len(llm) != 1 || llm[0]["sku"] != "7" {
		t.Fatalf("llm=%#v err=%v", llm, err)
	}
	sys, user := buildMaterializeExtractPrompts(schema, "f.txt", "x", "")
	if !strings.Contains(sys, "verbatim") || !strings.Contains(user, `"verbatim":true`) {
		t.Fatal("prompt must flag verbatim fields")
	}
}

func TestMaterializeSummaryVerdict(t *testing.T) {
	cases := []struct {
		s    materializeSummary
		fail bool
		res  string
	}{
		{materializeSummary{OK: 3}, false, "ok"},
		{materializeSummary{OK: 3, Fail: 1}, false, "partial"},
		{materializeSummary{OK: 3, Fail: 1, FailClosed: true}, true, "partial"},
		{materializeSummary{OK: 3, FailClosed: true}, false, "ok"},
	}
	for i, c := range cases {
		err := c.s.verdict()
		if (err != nil) != c.fail || c.s.result() != c.res {
			t.Fatalf("case %d: err=%v result=%s", i, err, c.s.result())
		}
		if err != nil && !errors.Is(err, ErrPermanent) {
			t.Fatalf("case %d: not permanent", i)
		}
	}
}
