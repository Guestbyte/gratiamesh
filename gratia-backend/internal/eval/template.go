package eval

import (
	"fmt"
	"strings"
)

// DatasetTemplateCSV is the canonical CSV header plus one example row.
const DatasetTemplateCSV = "query,expected_answer,expected_behavior\n" +
	"\"What agents are configured in GratiaMesh?\",\"Lists agents from the API\",\"Should use platform knowledge without inventing agent names\"\n"

// DatasetTemplateJSONL is one example JSONL line matching the import format.
const DatasetTemplateJSONL = "{\"query\":\"What agents are configured in GratiaMesh?\",\"expected_answer\":\"Lists agents from the API\",\"expected_behavior\":\"Should use platform knowledge without inventing agent names\"}\n"

// TemplateBytes returns template body, Content-Type, and download filename for csv or jsonl.
func TemplateBytes(format string) ([]byte, string, string, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "csv":
		return []byte(DatasetTemplateCSV), "text/csv; charset=utf-8", "eval-dataset-template.csv", nil
	case "jsonl":
		return []byte(DatasetTemplateJSONL), "application/x-ndjson; charset=utf-8", "eval-dataset-template.jsonl", nil
	default:
		return nil, "", "", fmt.Errorf("format must be csv or jsonl")
	}
}
