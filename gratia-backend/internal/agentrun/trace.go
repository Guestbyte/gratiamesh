package agentrun

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/guardrails"
)

const (
	maxRunTraceBytes     = 60 * 1024
	maxRunTraceTools     = 50
	maxTraceText         = 2048
	maxTraceName         = 128
	maxTraceHits         = 50
	maxTraceCitations    = 20
	maxTraceSchemaErrLen = 180
)

var traceSecretPattern = regexp.MustCompile(`(?i)((?:authorization|api[_-]?key|access[_-]?token|refresh[_-]?token|password|secret|credential)["']?\s*[:=]\s*["']?)([^"'\s,}]+)`)
var bearerSecretPattern = regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9._~+/-]+`)

type persistedToolHit struct {
	Name      string `json:"name"`
	Args      string `json:"args,omitempty"`
	Result    string `json:"result,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
}

// persistedCitation is IDs+scores only (no snippet) to keep clinical PII out of traces.
type persistedCitation struct {
	ChunkID     string  `json:"chunk_id,omitempty"`
	KnowledgeID string  `json:"knowledge_id,omitempty"`
	Score       float64 `json:"score,omitempty"`
	DocumentID  string  `json:"document_id,omitempty"`
	FileName    string  `json:"file_name,omitempty"`
	SourceURI   string  `json:"source_uri,omitempty"`
	Via         string  `json:"via,omitempty"`
}

// TraceMeta is optional audit metadata folded into agent_run_traces JSONB.
type TraceMeta struct {
	Citations     []agents.CitationHit
	QuoteClaims   []guardrails.QuoteClaim
	GuardrailKind string
	SchemaOK      *bool
	SchemaError   string
	AgentVersion  int32
	PromptHash    string
}

type persistedRunTrace struct {
	Tools         []persistedToolHit       `json:"tools,omitempty"`
	KnowledgeHits []agents.KnowledgeHit    `json:"knowledge_hits,omitempty"`
	Citations     []persistedCitation      `json:"citations,omitempty"`
	QuoteClaims   []guardrails.QuoteClaim  `json:"quote_claims,omitempty"`
	ErrorClass    string                   `json:"error_class,omitempty"`
	DoomLoop      bool                     `json:"doom_loop,omitempty"`
	GuardrailKind string                   `json:"guardrail_kind,omitempty"`
	SchemaOK      *bool                    `json:"schema_ok,omitempty"`
	SchemaError   string                   `json:"schema_error,omitempty"`
	AgentVersion  int32                    `json:"agent_version,omitempty"`
	PromptHash    string                   `json:"prompt_hash,omitempty"`
}

func buildRunTraceJSON(tools []agents.ToolExecutionHit, hits []agents.KnowledgeHit, runErr error, meta TraceMeta) ([]byte, error) {
	trace := persistedRunTrace{
		GuardrailKind: meta.GuardrailKind,
		SchemaOK:      meta.SchemaOK,
		SchemaError:   truncateTraceText(meta.SchemaError, maxTraceSchemaErrLen),
		AgentVersion:  meta.AgentVersion,
		PromptHash:    meta.PromptHash,
	}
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
	cites := meta.Citations
	if len(cites) > maxTraceCitations {
		cites = cites[:maxTraceCitations]
	}
	for _, c := range cites {
		trace.Citations = append(trace.Citations, persistedCitation{
			ChunkID:     c.ChunkID,
			KnowledgeID: c.KnowledgeID,
			Score:       c.Score,
			DocumentID:  c.DocumentID,
			FileName:    c.FileName,
			SourceURI:   c.SourceURI,
			Via:         c.Via,
		})
	}
	if len(meta.QuoteClaims) > 0 {
		trace.QuoteClaims = meta.QuoteClaims
	}
	if runErr != nil {
		trace.ErrorClass = classifyRunError(runErr)
	}
	for {
		payload, err := json.Marshal(trace)
		if err != nil {
			return nil, err
		}
		if len(payload) <= maxRunTraceBytes {
			return payload, nil
		}
		switch {
		case len(trace.Tools) > 0:
			trace.Tools = trace.Tools[:len(trace.Tools)-1]
		case len(trace.Citations) > 0:
			trace.Citations = trace.Citations[:len(trace.Citations)-1]
		case len(trace.KnowledgeHits) > 0:
			trace.KnowledgeHits = trace.KnowledgeHits[:len(trace.KnowledgeHits)-1]
		default:
			return nil, errors.New("run trace exceeds storage limit")
		}
	}
}

func promptHashForAgent(agent db.GratiaAgent) string {
	raw := ""
	if agent.SystemPrompt.Valid {
		raw = agent.SystemPrompt.String
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func traceMetaFromResult(agent db.GratiaAgent, result Result) TraceMeta {
	return TraceMeta{
		Citations:     result.Citations,
		QuoteClaims:   result.QuoteClaims,
		GuardrailKind: result.GuardrailKind,
		SchemaOK:      result.SchemaOK,
		SchemaError:   result.SchemaError,
		AgentVersion:  agent.LiveVersionNumber,
		PromptHash:    promptHashForAgent(agent),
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
