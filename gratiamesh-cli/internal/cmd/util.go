package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gratiamesh/cli/internal/output"
)

func die(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)
	os.Exit(1)
}

func dief(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func asString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%g", t)
	case bool:
		return fmt.Sprintf("%v", t)
	case map[string]any:
		// pgtype-like {String, Valid}
		if s, ok := t["String"].(string); ok {
			if valid, _ := t["Valid"].(bool); valid || s != "" {
				return s
			}
			return ""
		}
		if s, ok := t["string"].(string); ok {
			return s
		}
		b, _ := json.Marshal(t)
		return string(b)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func shortID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

func formatTime(raw string) string {
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t, err = time.Parse(time.RFC3339Nano, raw)
	}
	if err != nil {
		return raw
	}
	return t.Local().Format("2006-01-02 15:04")
}

func printValue(v any) {
	switch strings.ToLower(outputFmt) {
	case "json":
		_ = output.PrintJSON(v)
	case "yaml":
		// minimal: JSON is accepted; yaml requires extra dep — print JSON with note
		_ = output.PrintJSON(v)
	default:
		_ = output.PrintJSON(v)
	}
}

func printTableOrJSON(headers []string, rows [][]string, raw any) {
	if strings.ToLower(outputFmt) == "json" || strings.ToLower(outputFmt) == "yaml" {
		_ = output.PrintJSON(raw)
		return
	}
	output.PrintTable(headers, rows)
}

// normalizeList accepts either a top-level JSON array or common wrappers.
func normalizeList(raw any, keys ...string) []any {
	switch v := raw.(type) {
	case []any:
		return v
	case map[string]any:
		for _, k := range keys {
			if arr, ok := v[k].([]any); ok {
				return arr
			}
		}
		// single object
		return []any{v}
	default:
		return nil
	}
}

func field(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			s := asString(v)
			if s != "" {
				return s
			}
		}
	}
	return ""
}

func findByNameOrID(items []any, nameKeys []string, want string) (map[string]any, error) {
	want = strings.TrimSpace(want)
	if want == "" {
		return nil, fmt.Errorf("empty name/id")
	}
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		id := field(m, "id", "ID")
		if id == want || shortID(id) == want {
			return m, nil
		}
		for _, k := range nameKeys {
			if field(m, k) == want {
				return m, nil
			}
		}
	}
	return nil, fmt.Errorf("not found: %s", want)
}
