package reportpdf

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

// BuildEvalRunDoc assembles a printable report from run + sample results + suite name.
func BuildEvalRunDoc(run db.GratiaEvalRun, suiteName string, results []db.GratiaEvalRunResult) Doc {
	title := "GratiaMesh eval run report"
	if suiteName != "" {
		title = "Eval run — " + suiteName
	}
	lines := []string{
		fmt.Sprintf("Run ID: %s", run.ID.String()),
		fmt.Sprintf("Suite: %s (%s)", suiteName, run.SuiteID.String()),
		fmt.Sprintf("Status: %s", run.Status),
		fmt.Sprintf("Dataset version: %s", run.DatasetVersionID.String()),
		fmt.Sprintf("Triggered by: %s", run.TriggeredBy),
		fmt.Sprintf("Tokens: %d", run.TotalTokens),
		fmt.Sprintf("Cost USD: %s", numericString(run.TotalCostUsd)),
	}
	if run.BaselineRunID.Valid {
		lines = append(lines, fmt.Sprintf("Baseline run: %s", run.BaselineRunID.UUID.String()))
	}
	if run.StartedAt.Valid {
		lines = append(lines, "Started: "+run.StartedAt.Time.UTC().Format("2006-01-02 15:04:05 UTC"))
	}
	if run.FinishedAt.Valid {
		lines = append(lines, "Finished: "+run.FinishedAt.Time.UTC().Format("2006-01-02 15:04:05 UTC"))
	}
	if run.ErrorMessage.Valid && run.ErrorMessage.String != "" {
		lines = append(lines, "Error: "+run.ErrorMessage.String)
	}

	lines = append(lines, "", "Summary")
	lines = append(lines, prettyJSONLines(run.Summary)...)
	if len(run.Comparison) > 0 {
		lines = append(lines, "", "Comparison vs baseline")
		lines = append(lines, prettyJSONLines(run.Comparison)...)
	}

	if len(results) > 0 {
		lines = append(lines, "", fmt.Sprintf("Sample results (%d)", len(results)))
		for i, r := range results {
			pass := "FAIL"
			if r.Passed {
				pass = "PASS"
			}
			content := extractContent(r.Response)
			lines = append(lines, fmt.Sprintf("%d. [%s] tokens=%d latency_ms=%s",
				i+1, pass, r.Tokens, latencyStr(r)))
			if content != "" {
				lines = append(lines, "   response: "+truncate(content, 180))
			}
			if r.Error.Valid && r.Error.String != "" {
				lines = append(lines, "   error: "+truncate(r.Error.String, 120))
			}
		}
	}

	return Doc{Title: title, Lines: lines}
}

func prettyJSONLines(raw []byte) []string {
	if len(raw) == 0 {
		return []string{"(none)"}
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return []string{truncate(string(raw), 200)}
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return []string{truncate(string(raw), 200)}
	}
	return strings.Split(string(b), "\n")
}

func extractContent(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		if c, ok := m["content"].(string); ok {
			return strings.TrimSpace(c)
		}
	}
	return strings.TrimSpace(string(raw))
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func latencyStr(r db.GratiaEvalRunResult) string {
	if !r.LatencyMs.Valid {
		return "-"
	}
	return fmt.Sprintf("%d", r.LatencyMs.Int32)
}

func numericString(n pgtype.Numeric) string {
	if !n.Valid {
		return "0"
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return "0"
	}
	return strconv.FormatFloat(f.Float64, 'f', -1, 64)
}
