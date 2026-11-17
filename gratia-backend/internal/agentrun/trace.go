package agentrun

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"gratia/internal/agents"
)

const (
	maxRunTraceBytes = 60 * 1024
	maxRunTraceTools = 50
	maxTraceText     = 2048
	maxTraceName     = 128
	maxTraceHits     = 50
)

var traceSecretPattern = regexp.MustCompile(`(?i)((?:authorization|api[_-]?key|access[_-]?token|refresh[_-]?token|password|secret|credential)["']?\s*[:=]\s*["']?)([^"'\s,}]+)`)
var bearerSecretPattern = regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9._~+/-]+`)

type persistedToolHit struct {
	Name      string `json:"name"`
	Args      string `json:"args,omitempty"`
	Result    string `json:"result,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
}

type persistedRunTrace struct {
	Tools         []persistedToolHit    `json:"tools,omitempty"`
	KnowledgeHits []agents.KnowledgeHit `json:"knowledge_hits,omitempty"`
	ErrorClass    string                `json:"error_class,omitempty"`
	DoomLoop      bool                  `json:"doom_loop,omitempty"`
}

func buildRunTraceJSON(tools []agents.ToolExecutionHit, hits []agents.KnowledgeHit, runErr error) ([]byte, error) {
	trace := persistedRunTrace{}
	toolCount := len(tools)
	if toolCount > maxRunTraceTools {
		toolCount = maxRunTraceTools
	}
	trace.Tools = make([]persistedToolHit, 0, toolCount)
	for _, hit := range tools[:toolCount] {
		if agents.IsDoomLoopSynthetic(hit.Result) {
			trace.DoomLoop = true
		}
		trace.Tools = append(trace.Tools, persistedToolHit{
			Name:      truncateTraceText(redactTraceText(hit.Name), maxTraceName),
			Args:      truncateTraceText(redactTraceText(hit.Args), maxTraceText),
			Result:    truncateTraceText(redactTraceText(hit.Result), maxTraceText),
			LatencyMS: hit.LatencyMS,
		})
	}
	if len(hits) > maxTraceHits {
		hits = hits[:maxTraceHits]
	}
	trace.KnowledgeHits = append(trace.KnowledgeHits, hits...)
	if runErr != nil {
		trace.ErrorClass = classifyRunError(runErr)
	}
	for {
		payload, err := json.Marshal(trace)
		if err != nil {
			return nil, err
		}
		if len(payload) <= maxRunTraceBytes || len(trace.Tools) == 0 {
			if len(payload) > maxRunTraceBytes {
				return nil, errors.New("run trace exceeds storage limit")
			}
			return payload, nil
		}
		trace.Tools = trace.Tools[:len(trace.Tools)-1]
	}
}

func redactTraceText(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return value
	}
	var parsed any
	if json.Unmarshal([]byte(trimmed), &parsed) == nil {
		redactJSONValue(parsed)
		if safe, err := json.Marshal(parsed); err == nil {
			trimmed = string(safe)
		}
	}
	trimmed = bearerSecretPattern.ReplaceAllString(trimmed, `${1}[REDACTED]`)
	return traceSecretPattern.ReplaceAllString(trimmed, `${1}[REDACTED]`)
}

func redactJSONValue(value any) {
	switch item := value.(type) {
	case map[string]any:
		for key, nested := range item {
			if isSensitiveTraceKey(key) {
				item[key] = "[REDACTED]"
				continue
			}
			redactJSONValue(nested)
		}
	case []any:
		for _, nested := range item {
			redactJSONValue(nested)
		}
	}
}

func isSensitiveTraceKey(key string) bool {
	key = strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(key))
	for _, marker := range []string{"authorization", "apikey", "accesstoken", "refreshtoken", "password", "secret", "credential"} {
		if strings.Contains(key, marker) {
			return true
		}
	}
	return false
}

func truncateTraceText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}

func classifyRunError(err error) string {
	if err == nil {
		return ""
	}
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "unsupported"), strings.Contains(message, "corrupted"):
		return "permanent_unsupported"
	case strings.Contains(message, "timeout"):
		return "transient_timeout"
	case strings.Contains(message, "connection refused"), strings.Contains(message, "econnrefused"):
		return "transient_connection"
	case strings.Contains(message, "429"), strings.Contains(message, "rate limit"):
		return "transient_rate_limit"
	case strings.Contains(message, "5xx"), strings.Contains(message, "500"), strings.Contains(message, "502"), strings.Contains(message, "503"), strings.Contains(message, "504"):
		return "transient_5xx"
	default:
		return "unknown"
	}
}
