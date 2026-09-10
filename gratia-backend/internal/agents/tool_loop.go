package agents

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const doomLoopSyntheticPrefix = "[gratia:doom_loop]"

// ToolCallFingerprint returns a stable hash for (tool name, JSON args).
func ToolCallFingerprint(toolName, argsJSON string) string {
	toolName = strings.TrimSpace(toolName)
	normalized := normalizeToolArgsJSON(argsJSON)
	payload, _ := json.Marshal(map[string]string{
		"tool": toolName,
		"args": normalized,
	})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func normalizeToolArgsJSON(argsJSON string) string {
	argsJSON = strings.TrimSpace(argsJSON)
	if argsJSON == "" {
		return "{}"
	}
	var v any
	if err := json.Unmarshal([]byte(argsJSON), &v); err != nil {
		return argsJSON
	}
	canonical, err := json.Marshal(canonicalizeJSON(v))
	if err != nil {
		return argsJSON
	}
	return string(canonical)
}

func canonicalizeJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make(map[string]any, len(keys))
		for _, k := range keys {
			out[k] = canonicalizeJSON(x[k])
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = canonicalizeJSON(x[i])
		}
		return out
	default:
		return v
	}
}

// CheckDoomLoop returns a synthetic tool result when the same tool+args repeats
// consecutively at least threshold times (threshold <= 0 disables detection).
func (t *RunTrace) CheckDoomLoop(toolName, argsJSON string, threshold int) (blocked bool, synthetic string) {
	if t == nil || threshold <= 0 {
		return false, ""
	}
	fp := ToolCallFingerprint(toolName, argsJSON)
	t.mu.Lock()
	defer t.mu.Unlock()
	if fp == t.doomLastFP {
		t.doomConsecutive++
	} else {
		t.doomLastFP = fp
		t.doomConsecutive = 1
	}
	if t.doomConsecutive < threshold {
		return false, ""
	}
	t.doomLastFP = ""
	t.doomConsecutive = 0
	msg := fmt.Sprintf(
		"%s Loop detected: tool %q was called %d times in a row with identical arguments. Do not repeat the same call; change strategy or answer from prior results.",
		doomLoopSyntheticPrefix,
		toolName,
		threshold,
	)
	return true, msg
}

// IsDoomLoopSynthetic reports tool results injected by CheckDoomLoop.
func IsDoomLoopSynthetic(content string) bool {
	return strings.HasPrefix(strings.TrimSpace(content), doomLoopSyntheticPrefix)
}
