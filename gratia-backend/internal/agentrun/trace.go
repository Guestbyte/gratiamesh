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
	"gratia/internal/runstep"
)

const (
	maxRunTraceBytes     = 60 * 1024
	maxRunTraceTools     = 50
	maxTraceText         = 2048
	maxTraceName         = 128
	maxTraceHits         = 50
	maxTraceCitations    = 20
	maxTraceSchemaErrLen = 180
	maxTraceSnippetRunes = 240
	maxTraceSteps        = 80
)

var traceSecretPattern = regexp.MustCompile(`(?i)((?:authorization|api[_-]?key|access[_-]?token|refresh[_-]?token|password|secret|credential)["']?\s*[:=]\s*["']?)([^"'\s,}]+)`)
var bearerSecretPattern = regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9._~+/-]+`)

type persistedToolHit struct {
	Name       string `json:"name"`
	Args       string `json:"args,omitempty"`
	Result     string `json:"result,omitempty"`
	LatencyMS  int64  `json:"latency_ms"`
	Backend    string `json:"backend,omitempty"`
	ToolType   string `json:"tool_type,omitempty"`
	MCPServer  string `json:"mcp_server,omitempty"`
	MCPCommand string               `json:"mcp_command,omitempty"`
	SQL        *agents.SQLTraceMeta `json:"sql,omitempty"`
}

// persistedCitation keeps a short redacted snippet for Try/Runs Details.
type persistedCitation struct {
	ChunkID     string  `json:"chunk_id,omitempty"`
	KnowledgeID string  `json:"knowledge_id,omitempty"`
	Score       float64 `json:"score,omitempty"`
	DocumentID  string  `json:"document_id,omitempty"`
	FileName    string  `json:"file_name,omitempty"`
	SourceURI   string  `json:"source_uri,omitempty"`
	Via         string  `json:"via,omitempty"`
	Snippet     string  `json:"snippet,omitempty"`
}

type persistedStep struct {
	Seq    int    `json:"seq"`
	ID     string `json:"id,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Status string `json:"status,omitempty"`
	Tool   string `json:"tool,omitempty"`
	Agent  string `json:"agent,omitempty"`
	Label  string `json:"label,omitempty"`
	Detail string `json:"detail,omitempty"`
	Style  string `json:"style,omitempty"`
}

// TraceMeta is optional audit metadata folded into agent_run_traces JSONB.
type TraceMeta struct {
	Citations      []agents.CitationHit
	QuoteClaims    []guardrails.QuoteClaim
	ExecutionSteps []runstep.Step
	GuardrailKind  string
	SchemaOK       *bool
	SchemaError    string
	AgentVersion   int32
	PromptHash     string
}

type persistedRunTrace struct {
	Tools          []persistedToolHit      `json:"tools,omitempty"`
	KnowledgeHits  []agents.KnowledgeHit   `json:"knowledge_hits,omitempty"`
	Citations      []persistedCitation     `json:"citations,omitempty"`
	QuoteClaims    []guardrails.QuoteClaim `json:"quote_claims,omitempty"`
	ExecutionSteps []persistedStep         `json:"execution_steps,omitempty"`
	ErrorClass     string                  `json:"error_class,omitempty"`
	DoomLoop       bool                    `json:"doom_loop,omitempty"`
	GuardrailKind  string                  `json:"guardrail_kind,omitempty"`
	SchemaOK       *bool                   `json:"schema_ok,omitempty"`
	SchemaError    string                  `json:"schema_error,omitempty"`
	AgentVersion   int32                   `json:"agent_version,omitempty"`
	PromptHash     string                  `json:"prompt_hash,omitempty"`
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
			Name:       truncateTraceText(redactTraceText(hit.Name), maxTraceName),
			Args:       truncateTraceText(redactTraceText(hit.Args), maxTraceText),
			Result:     truncateTraceText(redactTraceText(hit.Result), maxTraceText),
			LatencyMS:  hit.LatencyMS,
			Backend:    truncateTraceText(hit.Backend, maxTraceName),
			ToolType:   truncateTraceText(hit.ToolType, maxTraceName),
			MCPServer:  truncateTraceText(hit.MCPServer, maxTraceName),
			MCPCommand: truncateTraceText(hit.MCPCommand, maxTraceName),
			SQL:        sanitizeSQLTrace(hit.SQL),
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
			Snippet:     truncateRunes(redactTraceText(c.Snippet), maxTraceSnippetRunes),
		})
	}
	if len(meta.QuoteClaims) > 0 {
		claims := make([]guardrails.QuoteClaim, len(meta.QuoteClaims))
		for i, qc := range meta.QuoteClaims {
			qc.Quote = redactTraceText(qc.Quote)
			claims[i] = qc
		}
		trace.QuoteClaims = claims
	}
	steps := meta.ExecutionSteps
	if len(steps) > maxTraceSteps {
		last := steps[len(steps)-1]
		if last.Kind == "guardrail_stop" {
			steps = append(append([]runstep.Step(nil), steps[:maxTraceSteps-1]...), last)
		} else {
			steps = steps[:maxTraceSteps]
		}
	}
	for _, s := range steps {
		trace.ExecutionSteps = append(trace.ExecutionSteps, persistedStep{
			Seq:    s.Seq,
			ID:     truncateTraceText(s.ID, maxTraceName),
			Kind:   truncateTraceText(s.Kind, maxTraceName),
			Status: truncateTraceText(s.Status, maxTraceName),
			Tool:   truncateTraceText(s.Tool, maxTraceName),
			Agent:  truncateTraceText(s.Agent, maxTraceName),
			Label:  truncateTraceText(s.Label, maxTraceName),
			Detail: truncateTraceText(redactTraceText(s.Detail), maxTraceText),
			Style:  truncateTraceText(s.Style, maxTraceName),
		})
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
		case len(trace.ExecutionSteps) > 0:
			trace.ExecutionSteps = trace.ExecutionSteps[:len(trace.ExecutionSteps)-1]
		case citationHasSnippet(trace.Citations):
			clearLastCitationSnippet(trace.Citations)
		case len(trace.Citations) > 0:
			trace.Citations = trace.Citations[:len(trace.Citations)-1]
		case len(trace.KnowledgeHits) > 0:
			trace.KnowledgeHits = trace.KnowledgeHits[:len(trace.KnowledgeHits)-1]
		default:
			return nil, errors.New("run trace exceeds storage limit")
		}
	}
}

func citationHasSnippet(cites []persistedCitation) bool {
	for _, c := range cites {
		if c.Snippet != "" {
			return true
		}
	}
	return false
}

func clearLastCitationSnippet(cites []persistedCitation) {
	for i := len(cites) - 1; i >= 0; i-- {
		if cites[i].Snippet != "" {
			cites[i].Snippet = ""
			return
		}
	}
}

func truncateRunes(s string, max int) string {
	if max <= 0 || s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "…"
}

func promptHashForAgent(agent db.GratiaAgent) string {
	raw := ""
	if agent.SystemPrompt.Valid {
		raw = agent.SystemPrompt.String
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// EvidenceJSON builds bounded, secret-redacted evidence JSON for eval persistence,
// reusing production run-trace truncation and redaction rules.
func EvidenceJSON(result Result) ([]byte, error) {
	return buildRunTraceJSON(result.ToolExecutions, result.KnowledgeHits, nil, TraceMeta{
		Citations:      result.Citations,
		QuoteClaims:    result.QuoteClaims,
		ExecutionSteps: result.ExecutionSteps,
		GuardrailKind:  result.GuardrailKind,
		SchemaOK:       result.SchemaOK,
		SchemaError:    result.SchemaError,
	})
}

func traceMetaFromResult(agent db.GratiaAgent, result Result) TraceMeta {
	return TraceMeta{
		Citations:      result.Citations,
		QuoteClaims:    result.QuoteClaims,
		ExecutionSteps: result.ExecutionSteps,
		GuardrailKind:  result.GuardrailKind,
		SchemaOK:       result.SchemaOK,
		SchemaError:    result.SchemaError,
		AgentVersion:   agent.LiveVersionNumber,
		PromptHash:     promptHashForAgent(agent),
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

func sanitizeSQLTrace(m *agents.SQLTraceMeta) *agents.SQLTraceMeta {
	if m == nil {
		return nil
	}
	cp := *m
	cp.SQL = truncateTraceText(redactTraceText(cp.SQL), maxTraceText)
	cp.DatasourceName = truncateTraceText(cp.DatasourceName, maxTraceName)
	return &cp
}
