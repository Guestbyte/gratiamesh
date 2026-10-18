package eval

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
)

// ExportBytes serializes cases to csv or jsonl for download.
func ExportBytes(format string, cases []Case) (body []byte, contentType, filename string, err error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "csv"
	}
	switch format {
	case "csv":
		b, e := CasesToCSV(cases)
		return b, "text/csv; charset=utf-8", "eval-dataset-export.csv", e
	case "jsonl", "ndjson":
		b, e := CasesToJSONL(cases)
		return b, "application/x-ndjson; charset=utf-8", "eval-dataset-export.jsonl", e
	default:
		return nil, "", "", fmt.Errorf("format must be csv or jsonl")
	}
}

// CasesToCSV writes the canonical import/export CSV.
func CasesToCSV(cases []Case) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"query", "expected_answer", "expected_behavior"}); err != nil {
		return nil, err
	}
	for _, c := range cases {
		if err := w.Write([]string{c.Query, c.ExpectedAnswer, c.ExpectedBehavior}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CasesToJSONL writes one JSON object per line.
func CasesToJSONL(cases []Case) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, c := range cases {
		row := map[string]string{"query": c.Query}
		if strings.TrimSpace(c.ExpectedAnswer) != "" {
			row["expected_answer"] = c.ExpectedAnswer
		}
		if strings.TrimSpace(c.ExpectedBehavior) != "" {
			row["expected_behavior"] = c.ExpectedBehavior
		}
		if err := enc.Encode(row); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// CaseFromStoredRow maps DB input/expected JSONB into a Case.
func CaseFromStoredRow(input, expected []byte) Case {
	var c Case
	var in map[string]any
	if json.Unmarshal(input, &in) == nil {
		c.Query = stringField(in, "query", "question", "prompt", "input")
	}
	var exp map[string]any
	if json.Unmarshal(expected, &exp) == nil {
		c.ExpectedAnswer = stringField(exp, "expected_answer", "answer")
		c.ExpectedBehavior = stringField(exp, "expected_behavior", "behavior")
	}
	return c
}

func stringField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
