package eval

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"gratia/internal/agents"
)

const maxTraceErrorRunes = 120

// ToolTraceItem is a compact summary of one tool invocation for eval persistence and judge context.
type ToolTraceItem struct {
	Name     string   `json:"name"`
	OK       bool     `json:"ok"`
	ArgsKeys []string `json:"args_keys,omitempty"`
	Error    string   `json:"error,omitempty"`
}

// ExecutionTrace captures compact runtime execution metadata for one eval case.
type ExecutionTrace struct {
	ToolsExecuted []ToolTraceItem `json:"tools_executed"`
	ToolRounds    int             `json:"tool_rounds"`
	Guardrail     string          `json:"guardrail,omitempty"`
}

// BuildExecutionTrace extracts a compact, bounded trace from agent tool hits.
func BuildExecutionTrace(hits []agents.ToolExecutionHit, toolRounds int, guardrail string) *ExecutionTrace {
	items := make([]ToolTraceItem, 0, len(hits))
	for _, h := range hits {
		ok, errSnippet := parseToolResultStatus(h.Result)
		items = append(items, ToolTraceItem{
			Name:     strings.TrimSpace(h.Name),
			OK:       ok,
			ArgsKeys: extractArgKeys(h.Args),
			Error:    errSnippet,
		})
	}
	if toolRounds == 0 && len(items) > 0 {
		toolRounds = 1
	}
	return &ExecutionTrace{
		ToolsExecuted: items,
		ToolRounds:    toolRounds,
		Guardrail:     strings.TrimSpace(guardrail),
	}
}

// FormatForJudge renders a concise execution trace block for the LLM judge prompt.
func (t *ExecutionTrace) FormatForJudge() string {
	if t == nil {
		return ""
	}
	var b strings.Builder
	if len(t.ToolsExecuted) == 0 {
		fmt.Fprintf(&b, "Tools executed: none (0 calls, %d rounds)", t.ToolRounds)
	} else {
		parts := make([]string, 0, len(t.ToolsExecuted))
		for _, item := range t.ToolsExecuted {
			status := "ok"
			if !item.OK {
				if item.Error != "" {
					status = "error: " + item.Error
				} else {
					status = "error"
				}
			}
			if len(item.ArgsKeys) > 0 {
				parts = append(parts, fmt.Sprintf("%s(%s, args=[%s])", item.Name, status, strings.Join(item.ArgsKeys, ",")))
			} else {
				parts = append(parts, fmt.Sprintf("%s(%s)", item.Name, status))
			}
		}
		fmt.Fprintf(&b, "Tools executed (%d calls, %d rounds): %s", len(t.ToolsExecuted), t.ToolRounds, strings.Join(parts, ", "))
	}
	if t.Guardrail != "" {
		fmt.Fprintf(&b, "\nGuardrail triggered: %s", t.Guardrail)
	}
	return b.String()
}

func extractArgKeys(rawArgs string) []string {
	rawArgs = strings.TrimSpace(rawArgs)
	if rawArgs == "" || rawArgs == "{}" {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(rawArgs), &obj); err != nil || len(obj) == 0 {
		return nil
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func parseToolResultStatus(rawResult string) (bool, string) {
	s := strings.TrimSpace(rawResult)
	if s == "" {
		return true, ""
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(s), &obj); err == nil {
		if okVal, exists := obj["ok"].(bool); exists && !okVal {
			if msg, _ := obj["error"].(string); strings.TrimSpace(msg) != "" {
				return false, truncateRunes(msg, maxTraceErrorRunes)
			}
			return false, ""
		}
		if msg, _ := obj["error"].(string); strings.TrimSpace(msg) != "" {
			return false, truncateRunes(msg, maxTraceErrorRunes)
		}
	}
	return true, ""
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "…"
}
