// Package eval implements evaluation dataset import, limits, and publish helpers.
// See docs/PLAN_AGENT_EVALUATION.md.
package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Dataset row / import limits (PLAN_AGENT_EVALUATION §9.1).
const (
	MaxRowsPerVersion   = 5000
	RecommendedRows     = 500
	MaxRowJSONBytes     = 64 * 1024
	MaxImportFileBytes  = 10 * 1024 * 1024
	MaxDatasetNameLen   = 128
	MaxDescriptionLen   = 4000
)

// ValidStages for published dataset versions.
var ValidStages = map[string]struct{}{
	"seed": {}, "traces": {}, "curated": {}, "prod": {},
}

var (
	ErrTooManyRows      = errors.New("eval: too many rows for one version")
	ErrEmptyImport      = errors.New("eval: no rows to publish")
	ErrRowTooLarge      = errors.New("eval: row exceeds max JSON size")
	ErrInvalidStage     = errors.New("eval: invalid stage")
	ErrInvalidName      = errors.New("eval: invalid dataset name")
	ErrImportFileTooBig = errors.New("eval: import file exceeds size limit")
)

// Case is one evaluation example before persistence.
type Case struct {
	Query             string         `json:"query"`
	ExpectedAnswer    string         `json:"expected_answer,omitempty"`
	ExpectedBehavior  string         `json:"expected_behavior,omitempty"`
	Input             map[string]any `json:"input,omitempty"`
	Expected          map[string]any `json:"expected,omitempty"`
	Metadata          map[string]any `json:"metadata,omitempty"`
}

// NormalizedRow is the JSONB shape stored in eval_dataset_rows.
type NormalizedRow struct {
	Input    map[string]any `json:"input"`
	Expected map[string]any `json:"expected"`
	Metadata map[string]any `json:"metadata"`
}

// ValidateDatasetName checks create/update name rules.
func ValidateDatasetName(name string) error {
	n := strings.TrimSpace(name)
	if n == "" || len(n) > MaxDatasetNameLen {
		return ErrInvalidName
	}
	return nil
}

// ValidateStage returns ErrInvalidStage when stage is not allowed.
func ValidateStage(stage string) error {
	if stage == "" {
		return nil
	}
	if _, ok := ValidStages[stage]; !ok {
		return fmt.Errorf("%w: %s", ErrInvalidStage, stage)
	}
	return nil
}

// NormalizeCases converts imported cases into DB-ready rows and enforces limits.
func NormalizeCases(cases []Case) ([]NormalizedRow, error) {
	if len(cases) == 0 {
		return nil, ErrEmptyImport
	}
	if len(cases) > MaxRowsPerVersion {
		return nil, fmt.Errorf("%w: %d > %d", ErrTooManyRows, len(cases), MaxRowsPerVersion)
	}
	out := make([]NormalizedRow, 0, len(cases))
	for i, c := range cases {
		row, err := normalizeCase(c)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i, err)
		}
		raw, err := json.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("row %d: marshal: %w", i, err)
		}
		if len(raw) > MaxRowJSONBytes {
			return nil, fmt.Errorf("%w: row %d (%d bytes)", ErrRowTooLarge, i, len(raw))
		}
		out = append(out, row)
	}
	return out, nil
}

func normalizeCase(c Case) (NormalizedRow, error) {
	input := c.Input
	if input == nil {
		input = map[string]any{}
	}
	expected := c.Expected
	if expected == nil {
		expected = map[string]any{}
	}
	meta := c.Metadata
	if meta == nil {
		meta = map[string]any{}
	}

	query := strings.TrimSpace(c.Query)
	if query == "" {
		if q, ok := input["query"].(string); ok {
			query = strings.TrimSpace(q)
		}
	}
	if query == "" {
		return NormalizedRow{}, fmt.Errorf("query required")
	}
	input["query"] = query

	if ans := strings.TrimSpace(c.ExpectedAnswer); ans != "" {
		expected["answer"] = ans
	}
	if beh := strings.TrimSpace(c.ExpectedBehavior); beh != "" {
		expected["expected_behavior"] = beh
	}
	if len(expected) == 0 {
		return NormalizedRow{}, fmt.Errorf("expected_answer or expected_behavior required")
	}

	return NormalizedRow{Input: input, Expected: expected, Metadata: meta}, nil
}

// ChecksumRows returns a stable sha256 hex digest of normalized rows in order.
func ChecksumRows(rows []NormalizedRow) (string, error) {
	h := sha256.New()
	for _, row := range rows {
		b, err := json.Marshal(row)
		if err != nil {
			return "", fmt.Errorf("checksum marshal: %w", err)
		}
		h.Write(b)
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ExceedsRecommended reports whether UI should show the soft warning banner.
func ExceedsRecommended(n int) bool {
	return n > RecommendedRows
}
