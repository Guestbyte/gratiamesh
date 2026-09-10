// Package dataagent validates user-supplied SQL before it ever reaches
// the engine. The validator is the single line of defence between a
// natural-language question and a DuckDB instance. Any new execution
// path MUST call Validate() first.
//
// Threat model: an LLM (or a malicious end user) produces a query that
// destroys the data, reads files outside the source, or runs forever.
// The validator enforces:
//
//   * Read-only — only SELECT / WITH ... SELECT statements.
//   * Single statement — no stacked ';'.
//   * Blocked keywords — DROP, DELETE, INSERT, UPDATE, ATTACH, COPY,
//     INSTALL, LOAD, PRAGMA read-write, CALL, SET.
//   * Bounded result set — every query has a LIMIT; the cap is
//     configurable per data agent.
//   * Bounded runtime — enforced by the engine (max_query_time_ms).
//
// The validator is intentionally a parser, not a regex: a single '\n'
// in the query is enough to defeat naive regex. We use vitess/sqlparser
// (the same dependency the project already pulls) to walk the AST and
// reject anything that is not a plain SELECT.
package dataagent

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/xwb1989/sqlparser"
)

// ErrNotReadOnly is returned when the query is not a SELECT.
var ErrNotReadOnly = fmt.Errorf("dataagent: only SELECT queries are allowed")

// ErrMultipleStatements is returned when the input contains a ';'
// that is not at the very end of the trimmed text.
var ErrMultipleStatements = fmt.Errorf("dataagent: only a single statement is allowed")

// ErrEmpty is returned for empty input.
var ErrEmpty = fmt.Errorf("dataagent: empty query")

// ValidatorConfig mirrors the JSONB column data_agents.sql_validator_config
// (with sensible defaults if the column is empty).
type ValidatorConfig struct {
	MaxRows        int `json:"max_rows"`
	MaxQueryTimeMs int `json:"max_query_time_ms"`
}

// DefaultConfig returns the hard defaults used when the row column
// is missing or unparseable.
func DefaultConfig() ValidatorConfig {
	return ValidatorConfig{MaxRows: 1000, MaxQueryTimeMs: 5000}
}

// blockedKeyword is a substring (case-insensitive) we refuse to see
// anywhere in the query. Whitespace and comments are stripped first so
// '/* */ DROP' is also caught.
var blockedKeyword = []string{
	"DROP", "DELETE", "INSERT", "UPDATE",
	"ATTACH", "DETACH", "COPY", "EXPORT",
	"INSTALL", "LOAD", "PRAGMA", "CALL", "SET ",
}

// Validate returns nil if the query is safe to run. Otherwise it returns
// one of the sentinel errors above. The returned SQL has a LIMIT clause
// appended if missing, capped at cfg.MaxRows.
func Validate(query string, cfg ValidatorConfig) (string, error) {
	cleaned := stripComments(query)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return "", ErrEmpty
	}

	// Reject multiple statements: any ';' not at the end.
	if strings.Count(cleaned, ";") > 1 || (strings.Contains(cleaned, ";") && !strings.HasSuffix(cleaned, ";")) {
		return "", ErrMultipleStatements
	}
	// Drop the trailing ';' so the parser sees one statement.
	stmt := strings.TrimSuffix(cleaned, ";")

	upper := strings.ToUpper(stmt)
	for _, kw := range blockedKeyword {
		if strings.Contains(upper, kw) {
			return "", fmt.Errorf("dataagent: blocked keyword %q", kw)
		}
	}

	parsed, err := sqlparser.Parse(stmt)
	if err != nil {
		return "", fmt.Errorf("dataagent: parse: %w", err)
	}
	if _, ok := parsed.(*sqlparser.Select); !ok {
		return "", ErrNotReadOnly
	}

	// Ensure LIMIT is present and bounded.
	return ensureLimit(stmt, cfg.MaxRows), nil
}

var (
	reLineComment  = regexp.MustCompile(`--[^\n]*`)
	reBlockComment = regexp.MustCompile(`/\*[\s\S]*?\*/`)
)

func stripComments(s string) string {
	s = reBlockComment.ReplaceAllString(s, " ")
	s = reLineComment.ReplaceAllString(s, " ")
	return s
}

// ensureLimit appends "LIMIT N" if missing, replacing any existing LIMIT
// with the smallest of the two so a malicious caller can't bypass the cap
// by writing LIMIT 99999999.
func ensureLimit(sql string, max int) string {
	max = maxAtLeast(max)
	upper := strings.ToUpper(sql)
	idx := strings.LastIndex(upper, "LIMIT")
	if idx == -1 {
		return strings.TrimSpace(sql) + fmt.Sprintf(" LIMIT %d", max)
	}
	// Replace the number after LIMIT; we keep it simple and only handle
	// a single integer literal (the case the validator already permits).
	rest := strings.TrimSpace(sql[idx+len("LIMIT"):])
	end := 0
	for end < len(rest) && (rest[end] >= '0' && rest[end] <= '9') {
		end++
	}
	if end == 0 {
		return strings.TrimSpace(sql) + fmt.Sprintf(" LIMIT %d", max)
	}
	n, _ := atoi(rest[:end])
	if n > max {
		n = max
	}
	return strings.TrimSpace(sql[:idx]) + fmt.Sprintf(" LIMIT %d", n) + rest[end:]
}

func maxAtLeast(n int) int {
	if n <= 0 {
		return DefaultConfig().MaxRows
	}
	return n
}

func atoi(s string) (int, error) {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("not a number")
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}
