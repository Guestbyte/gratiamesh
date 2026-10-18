package eval

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// ParseImport detects JSON array, JSONL, or CSV and returns cases.
func ParseImport(r io.Reader, contentType string, filename string) ([]Case, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxImportFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read import: %w", err)
	}
	if len(raw) > MaxImportFileBytes {
		return nil, ErrImportFileTooBig
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, ErrEmptyImport
	}

	ct := strings.ToLower(contentType)
	name := strings.ToLower(filename)
	switch {
	case strings.Contains(ct, "csv") || strings.HasSuffix(name, ".csv"):
		return parseCSV(raw)
	case strings.Contains(ct, "ndjson") || strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".ndjson"):
		return parseJSONL(raw)
	case raw[0] == '[':
		return parseJSONArray(raw)
	case raw[0] == '{':
		return parseJSONL(raw)
	default:
		// Try JSONL first, then CSV.
		if cases, err := parseJSONL(raw); err == nil {
			return cases, nil
		}
		return parseCSV(raw)
	}
}

func parseJSONArray(raw []byte) ([]Case, error) {
	var cases []Case
	if err := json.Unmarshal(raw, &cases); err != nil {
		return nil, fmt.Errorf("json array: %w", err)
	}
	return cases, nil
}

func parseJSONL(raw []byte) ([]Case, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var cases []Case
	line := 0
	for {
		var c Case
		err := dec.Decode(&c)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("jsonl line %d: %w", line+1, err)
		}
		cases = append(cases, c)
		line++
	}
	if len(cases) == 0 {
		return nil, ErrEmptyImport
	}
	return cases, nil
}

func parseCSV(raw []byte) ([]Case, error) {
	reader := csv.NewReader(bytes.NewReader(raw))
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("csv: %w", err)
	}
	if len(records) < 2 {
		return nil, ErrEmptyImport
	}
	header := make(map[string]int, len(records[0]))
	for i, h := range records[0] {
		header[strings.ToLower(strings.TrimSpace(h))] = i
	}
	qi, okQ := header["query"]
	if !okQ {
		return nil, fmt.Errorf("csv: missing query column")
	}
	ai, okA := header["expected_answer"]
	bi, okB := header["expected_behavior"]
	if !okA && !okB {
		return nil, fmt.Errorf("csv: need expected_answer or expected_behavior column")
	}
	cases := make([]Case, 0, len(records)-1)
	for i, rec := range records[1:] {
		if len(rec) == 0 {
			continue
		}
		c := Case{Query: cell(rec, qi)}
		if okA {
			c.ExpectedAnswer = cell(rec, ai)
		}
		if okB {
			c.ExpectedBehavior = cell(rec, bi)
		}
		if strings.TrimSpace(c.Query) == "" {
			return nil, fmt.Errorf("csv row %d: empty query", i+2)
		}
		cases = append(cases, c)
	}
	if len(cases) == 0 {
		return nil, ErrEmptyImport
	}
	return cases, nil
}

func cell(rec []string, i int) string {
	if i < 0 || i >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[i])
}
