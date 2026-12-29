// Package contextpolicy implements runtime context engineering for agent runs
// (PLAN_CONTEXT_POLICY.md): tool-result trim/prune, history summarization hooks,
// RAG char budget, and tool-definition filtering.
package contextpolicy

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

// ToolRetrieval modes for BuildToolset filtering.
const (
	ToolRetrievalOff      = "off"
	ToolRetrievalCoreOnly = "core_only"
	ToolRetrievalSemantic = "semantic" // keyword/score V1; embeddings later
)

// ProgressNarration modes and styles for conversational progress updates.
const (
	ProgressModeOff            = "off"
	ProgressModeDeterministic  = "deterministic"
	ProgressModeConversational = "conversational"

	ProgressStyleChatBubbles = "chat_bubbles"
	ProgressStyleTimeline    = "timeline"

	DefaultProgressMinDelayMS = 800
	DefaultProgressMaxUpdates = 4
	MaxProgressMinDelayMS     = 10000
	MaxProgressMaxUpdates     = 12
)

// ProgressNarration configures user-facing progress updates while tools run.
type ProgressNarration struct {
	Mode       string `json:"mode,omitempty"`
	Style      string `json:"style,omitempty"`
	MinDelayMS int    `json:"min_delay_ms,omitempty"`
	MaxUpdates int    `json:"max_updates,omitempty"`
}

// SQLConnectionBinding links an agent directly to a SQL Connection (Mode B,
// stored in agents.context_policy.sql_connections). Schemas is mandatory.
type SQLConnectionBinding struct {
	DatasourceID       string   `json:"datasource_id"`
	Schemas            []string `json:"schemas"`
	Tables             []string `json:"tables,omitempty"`
	StatementTimeoutMs int      `json:"statement_timeout_ms,omitempty"`
	MaxRows            int      `json:"max_rows,omitempty"`
	MaxResponseBytes   int      `json:"max_response_bytes,omitempty"`
	RatePerMin         int      `json:"rate_per_min,omitempty"`
}

// AutonomousCatalog lets an agent create and extend its own tabular data products
// and archive chat attachments durably in S3. Disabled by default.
const (
	DefaultMaxAgentDataProducts = 25
	MaxAgentDataProductsLimit   = 100
	DefaultMaxAgentDPColumns    = 30
	MaxAgentDPColumnsLimit      = 50
)

type AutonomousCatalog struct {
	Enabled            bool   `json:"enabled,omitempty"`
	ArchiveKnowledgeID string `json:"archive_knowledge_id,omitempty"`
	MaxDataProducts    int    `json:"max_data_products,omitempty"`
	MaxColumns         int    `json:"max_columns,omitempty"`
}

// Policy is stored in agents.context_policy JSONB.
type Policy struct {
	MaxToolResultChars          int      `json:"max_tool_result_chars,omitempty"`
	PruneToolResultsAfterRounds int      `json:"prune_tool_results_after_rounds,omitempty"`
	SummarizeWhenMessagesGt     int      `json:"summarize_when_messages_gt,omitempty"`
	KeepRecentMessages          int      `json:"keep_recent_messages,omitempty"`
	MaxRAGChars                 int      `json:"max_rag_chars,omitempty"`
	ToolRetrieval               string   `json:"tool_retrieval,omitempty"` // off|core_only|semantic
	ToolCore                    []string `json:"tool_core,omitempty"`
	ToolTopK                    int      `json:"tool_top_k,omitempty"`
	SummarizeMode               string             `json:"summarize_mode,omitempty"` // extractive|llm
	ProgressNarration           *ProgressNarration     `json:"progress_narration,omitempty"`
	SQLConnections              []SQLConnectionBinding `json:"sql_connections,omitempty"`
	SQLRatePerMin               int                    `json:"sql_rate_per_min,omitempty"`
	SQLMaxCallsPerTurn          int                    `json:"sql_max_calls_per_turn,omitempty"`
	AutonomousCatalog           *AutonomousCatalog     `json:"autonomous_catalog,omitempty"`
}

// Parse decodes JSONB. Empty/null → defaults with retrieval off.
func Parse(raw []byte) (*Policy, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return Defaults(), nil
	}
	// Start from defaults so omitted fields keep their baseline (e.g. prune=2).
	// An explicit 0 in JSON still overwrites the default.
	p := *Defaults()
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("parse context_policy: %w", err)
	}
	return Normalize(&p)
}

// Defaults returns a safe policy (trim on, summarization/tool RAG off).
func Defaults() *Policy {
	return &Policy{
		MaxToolResultChars:          4000,
		PruneToolResultsAfterRounds: 2,
		KeepRecentMessages:          12,
		ToolRetrieval:               ToolRetrievalOff,
		ToolTopK:                    5,
	}
}

// Normalize clamps and fills defaults for zero fields that should have baselines.
func Normalize(p *Policy) (*Policy, error) {
	if p == nil {
		return Defaults(), nil
	}
	out := *p
	if out.MaxToolResultChars < 0 {
		return nil, fmt.Errorf("max_tool_result_chars must be >= 0")
	}
	if out.PruneToolResultsAfterRounds < 0 {
		return nil, fmt.Errorf("prune_tool_results_after_rounds must be >= 0")
	}
	if out.SummarizeWhenMessagesGt < 0 {
		return nil, fmt.Errorf("summarize_when_messages_gt must be >= 0")
	}
	if out.KeepRecentMessages < 0 {
		return nil, fmt.Errorf("keep_recent_messages must be >= 0")
	}
	if out.MaxRAGChars < 0 {
		return nil, fmt.Errorf("max_rag_chars must be >= 0")
	}
	if out.ToolTopK < 0 {
		return nil, fmt.Errorf("tool_top_k must be >= 0")
	}
	if out.MaxToolResultChars == 0 {
		out.MaxToolResultChars = 4000
	}
	if out.KeepRecentMessages == 0 {
		out.KeepRecentMessages = 12
	}
	if out.ToolTopK == 0 {
		out.ToolTopK = 5
	}
	mode := strings.ToLower(strings.TrimSpace(out.SummarizeMode))
	switch mode {
	case "", "extractive":
		out.SummarizeMode = "extractive"
	case "llm":
		out.SummarizeMode = "llm"
	default:
		return nil, fmt.Errorf("summarize_mode must be extractive|llm")
	}
	mode = strings.ToLower(strings.TrimSpace(out.ToolRetrieval))
	switch mode {
	case "", ToolRetrievalOff:
		out.ToolRetrieval = ToolRetrievalOff
	case ToolRetrievalCoreOnly, ToolRetrievalSemantic:
		out.ToolRetrieval = mode
	default:
		return nil, fmt.Errorf("tool_retrieval must be off|core_only|semantic")
	}
	if out.ProgressNarration != nil {
		pn := *out.ProgressNarration
		pMode := strings.ToLower(strings.TrimSpace(pn.Mode))
		switch pMode {
		case "", ProgressModeOff:
			out.ProgressNarration = nil
		case ProgressModeDeterministic, ProgressModeConversational:
			pn.Mode = pMode
			pStyle := strings.ToLower(strings.TrimSpace(pn.Style))
			switch pStyle {
			case "", ProgressStyleChatBubbles:
				pn.Style = ProgressStyleChatBubbles
			case ProgressStyleTimeline:
				pn.Style = ProgressStyleTimeline
			default:
				return nil, fmt.Errorf("progress_narration.style must be chat_bubbles|timeline")
			}
			if pn.MinDelayMS < 0 || pn.MinDelayMS > MaxProgressMinDelayMS {
				return nil, fmt.Errorf("progress_narration.min_delay_ms must be between 0 and %d", MaxProgressMinDelayMS)
			}
			if pn.MinDelayMS == 0 {
				pn.MinDelayMS = DefaultProgressMinDelayMS
			}
			if pn.MaxUpdates < 0 || pn.MaxUpdates > MaxProgressMaxUpdates {
				return nil, fmt.Errorf("progress_narration.max_updates must be between 1 and %d", MaxProgressMaxUpdates)
			}
			if pn.MaxUpdates == 0 {
				pn.MaxUpdates = DefaultProgressMaxUpdates
			}
			out.ProgressNarration = &pn
		default:
			return nil, fmt.Errorf("progress_narration.mode must be off|deterministic|conversational")
		}
	}
	if out.SQLRatePerMin < 0 {
		return nil, fmt.Errorf("sql_rate_per_min must be >= 0")
	}
	if out.SQLMaxCallsPerTurn < 0 {
		return nil, fmt.Errorf("sql_max_calls_per_turn must be >= 0")
	}
	if len(out.SQLConnections) > 0 {
		cleaned := make([]SQLConnectionBinding, 0, len(out.SQLConnections))
		seenDS := map[string]bool{}
		for i, b := range out.SQLConnections {
			b.DatasourceID = strings.TrimSpace(b.DatasourceID)
			if b.DatasourceID == "" {
				return nil, fmt.Errorf("sql_connections[%d].datasource_id is required", i)
			}
			if seenDS[b.DatasourceID] {
				return nil, fmt.Errorf("duplicate sql_connections datasource_id %q", b.DatasourceID)
			}
			seenDS[b.DatasourceID] = true
			var schemas []string
			seenS := map[string]bool{}
			for _, s := range b.Schemas {
				ns := strings.ToLower(strings.TrimSpace(s))
				if ns == "" || seenS[ns] {
					continue
				}
				if ns == "pg_catalog" || ns == "information_schema" || ns == "pg_toast" || ns == "gratia" || ns == "gratia_records" {
					return nil, fmt.Errorf("sql_connections[%d].schemas: forbidden system schema %q", i, ns)
				}
				seenS[ns] = true
				schemas = append(schemas, ns)
			}
			if len(schemas) == 0 {
				return nil, fmt.Errorf("sql_connections[%d].schemas must contain at least one schema", i)
			}
			b.Schemas = schemas
			if len(b.Tables) > 0 {
				var tables []string
				seenT := map[string]bool{}
				for _, tbl := range b.Tables {
					nt := strings.ToLower(strings.TrimSpace(tbl))
					if nt != "" && !seenT[nt] {
						seenT[nt] = true
						tables = append(tables, nt)
					}
				}
				b.Tables = tables
			}
			if b.StatementTimeoutMs < 0 || b.MaxRows < 0 || b.MaxResponseBytes < 0 || b.RatePerMin < 0 {
				return nil, fmt.Errorf("sql_connections[%d] limits must be >= 0", i)
			}
			cleaned = append(cleaned, b)
		}
		out.SQLConnections = cleaned
	}
	if out.AutonomousCatalog != nil {
		ac := *out.AutonomousCatalog
		ac.ArchiveKnowledgeID = strings.TrimSpace(ac.ArchiveKnowledgeID)
		if !ac.Enabled {
			out.AutonomousCatalog = nil
		} else {
			if ac.MaxDataProducts < 0 || ac.MaxDataProducts > MaxAgentDataProductsLimit {
				return nil, fmt.Errorf("autonomous_catalog.max_data_products must be between 1 and %d", MaxAgentDataProductsLimit)
			}
			if ac.MaxDataProducts == 0 {
				ac.MaxDataProducts = DefaultMaxAgentDataProducts
			}
			if ac.MaxColumns < 0 || ac.MaxColumns > MaxAgentDPColumnsLimit {
				return nil, fmt.Errorf("autonomous_catalog.max_columns must be between 1 and %d", MaxAgentDPColumnsLimit)
			}
			if ac.MaxColumns == 0 {
				ac.MaxColumns = DefaultMaxAgentDPColumns
			}
			out.AutonomousCatalog = &ac
		}
	}
	return &out, nil
}

// ProgressMode returns the effective progress narration mode (default "off").
func (p *Policy) ProgressMode() string {
	if p == nil || p.ProgressNarration == nil {
		return ProgressModeOff
	}
	switch strings.ToLower(strings.TrimSpace(p.ProgressNarration.Mode)) {
	case ProgressModeDeterministic:
		return ProgressModeDeterministic
	case ProgressModeConversational:
		return ProgressModeConversational
	default:
		return ProgressModeOff
	}
}

// ProgressEnabled reports whether deterministic or conversational narration is active.
func (p *Policy) ProgressEnabled() bool {
	return p.ProgressMode() != ProgressModeOff
}

// ProgressStyle returns the configured visual style (default "chat_bubbles").
func (p *Policy) ProgressStyle() string {
	if p == nil || p.ProgressNarration == nil {
		return ProgressStyleChatBubbles
	}
	if strings.ToLower(strings.TrimSpace(p.ProgressNarration.Style)) == ProgressStyleTimeline {
		return ProgressStyleTimeline
	}
	return ProgressStyleChatBubbles
}

// ProgressMinDelay returns the minimum interval between subsequent progress updates.
func (p *Policy) ProgressMinDelay() time.Duration {
	if p == nil || p.ProgressNarration == nil || p.ProgressNarration.MinDelayMS <= 0 {
		return time.Duration(DefaultProgressMinDelayMS) * time.Millisecond
	}
	return time.Duration(p.ProgressNarration.MinDelayMS) * time.Millisecond
}

// ProgressMaxUpdates returns the maximum number of progress updates per turn.
func (p *Policy) ProgressMaxUpdates() int {
	if p == nil || p.ProgressNarration == nil || p.ProgressNarration.MaxUpdates <= 0 {
		return DefaultProgressMaxUpdates
	}
	return p.ProgressNarration.MaxUpdates
}

// TruncateToolResult caps a single tool body.
func TruncateToolResult(content string, maxChars int) string {
	if maxChars <= 0 {
		return content
	}
	content = strings.TrimSpace(content)
	if utf8.RuneCountInString(content) <= maxChars {
		return content
	}
	runes := []rune(content)
	return string(runes[:maxChars]) + fmt.Sprintf("…[truncated %d chars]", len(runes)-maxChars)
}

// TruncateSandboxExecResult preserves valid JSON, exit_code and both ends of
// stdout and stderr when the context policy limits command output.
func TruncateSandboxExecResult(content string, maxChars int) string {
	if maxChars <= 0 || utf8.RuneCountInString(strings.TrimSpace(content)) <= maxChars {
		return TruncateToolResult(content, maxChars)
	}
	var out struct {
		ExitCode   int    `json:"exit_code"`
		Stdout     string `json:"stdout"`
		Stderr     string `json:"stderr"`
		Truncated  bool   `json:"truncated"`
		TimedOut   bool   `json:"timed_out"`
		Cancelled  bool   `json:"cancelled"`
		DurationMs int64  `json:"duration_ms"`
		CommandID  string `json:"command_id"`
	}
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return TruncateToolResult(content, maxChars)
	}
	const prefix, suffix = "<untrusted_sandbox_output>\n", "\n</untrusted_sandbox_output>"
	unwrap := func(s string) []rune {
		if strings.HasPrefix(s, prefix) && strings.HasSuffix(s, suffix) {
			s = s[len(prefix) : len(s)-len(suffix)]
		}
		return []rune(s)
	}
	stdout, stderr := unwrap(out.Stdout), unwrap(out.Stderr)
	clip := func(r []rune, n int) string {
		if len(r) == 0 {
			return ""
		}
		if len(r) <= n {
			return prefix + string(r) + suffix
		}
		head := n / 2
		return prefix + string(r[:head]) + "\n…[truncated]…\n" + string(r[len(r)-(n-head):]) + suffix
	}
	out.Truncated = true
	build := func(n int) string {
		so := min(len(stdout), max(n-len(stderr), n/2))
		se := min(len(stderr), n-so)
		out.Stdout, out.Stderr = clip(stdout, so), clip(stderr, se)
		b, _ := json.Marshal(out)
		return string(b)
	}
	lo, hi := 0, maxChars
	best := ""
	for lo <= hi {
		mid := (lo + hi) / 2
		candidate := build(mid)
		if utf8.RuneCountInString(candidate) <= maxChars {
			best = candidate
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if best == "" {
		return TruncateToolResult(content, maxChars)
	}
	return best
}

// ApplyHistory applies summarization window: if len(msgs) > threshold,
// keep an extractive summary of the old part + the last keepRecent messages.
// System messages at the front (agent prompt) are preserved when possible.
func ApplyHistory(msgs []*schema.Message, p *Policy) []*schema.Message {
	if p == nil || p.SummarizeWhenMessagesGt <= 0 || len(msgs) <= p.SummarizeWhenMessagesGt {
		return msgs
	}
	keep := p.KeepRecentMessages
	if keep <= 0 {
		keep = 12
	}
	if keep >= len(msgs) {
		return msgs
	}
	old := msgs[:len(msgs)-keep]
	recent := msgs[len(msgs)-keep:]
	summary := ExtractiveSummary(old)
	out := make([]*schema.Message, 0, 1+len(recent))
	out = append(out, &schema.Message{
		Role:    schema.System,
		Content: "Session summary (older turns compacted):\n" + summary,
	})
	out = append(out, recent...)
	return out
}

// ExtractiveSummary builds a deterministic short summary (no LLM).
func ExtractiveSummary(msgs []*schema.Message) string {
	var b strings.Builder
	n := 0
	for _, m := range msgs {
		if m == nil {
			continue
		}
		role := string(m.Role)
		text := strings.TrimSpace(m.Content)
		if text == "" && len(m.ToolCalls) > 0 {
			names := make([]string, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				names = append(names, tc.Function.Name)
			}
			text = "tool_calls: " + strings.Join(names, ", ")
		}
		if text == "" {
			continue
		}
		if utf8.RuneCountInString(text) > 240 {
			runes := []rune(text)
			text = string(runes[:240]) + "…"
		}
		b.WriteString("- [")
		b.WriteString(role)
		if m.Name != "" {
			b.WriteString("/")
			b.WriteString(m.Name)
		}
		b.WriteString("] ")
		b.WriteString(text)
		b.WriteByte('\n')
		n++
		if n >= 40 {
			b.WriteString("- …(more turns omitted)\n")
			break
		}
	}
	if n == 0 {
		return "(no textual content in compacted turns)"
	}
	return strings.TrimRight(b.String(), "\n")
}

// PruneOldToolResults replaces tool-message bodies older than the last
// `keepRounds` tool rounds with a short stub. A "round" is a contiguous
// group of tool messages following an assistant tool_calls message.
func PruneOldToolResults(history []*schema.Message, keepRounds int) []*schema.Message {
	if keepRounds < 0 || len(history) == 0 {
		return history
	}
	// Collect indices of tool messages grouped by round (each assistant
	// with tool_calls starts a round; following tool msgs belong to it).
	type round struct{ toolIdxs []int }
	var rounds []round
	i := 0
	for i < len(history) {
		m := history[i]
		if m != nil && m.Role == schema.Assistant && len(m.ToolCalls) > 0 {
			r := round{}
			j := i + 1
			for j < len(history) && history[j] != nil && history[j].Role == schema.Tool {
				r.toolIdxs = append(r.toolIdxs, j)
				j++
			}
			if len(r.toolIdxs) > 0 {
				rounds = append(rounds, r)
			}
			i = j
			continue
		}
		i++
	}
	if keepRounds == 0 {
		// prune all tool bodies
		out := cloneMsgs(history)
		for _, r := range rounds {
			for _, idx := range r.toolIdxs {
				stubTool(out[idx])
			}
		}
		return out
	}
	if len(rounds) <= keepRounds {
		return history
	}
	out := cloneMsgs(history)
	dropUntil := len(rounds) - keepRounds
	// Final answers depend on sandbox command output and publication confirmations.
	// Retain the most recent ones within a bounded budget.
	retained := 0
	for ri := dropUntil - 1; ri >= 0; ri-- {
		idxs := rounds[ri].toolIdxs
		for j := len(idxs) - 1; j >= 0; j-- {
			m := out[idxs[j]]
			if m != nil && (m.Name == "sandbox_exec" || m.Name == "sandbox_publish_artifact") && !strings.HasPrefix(m.Content, "[pruned:") {
				n := utf8.RuneCountInString(m.Content)
				if retained+n <= 16000 {
					retained += n
					continue
				}
			}
			stubTool(m)
		}
	}
	return out
}

func cloneMsgs(in []*schema.Message) []*schema.Message {
	out := make([]*schema.Message, len(in))
	for i, m := range in {
		if m == nil {
			continue
		}
		cp := *m
		out[i] = &cp
	}
	return out
}

func stubTool(m *schema.Message) {
	if m == nil {
		return
	}
	name := strings.TrimSpace(m.Name)
	if name == "" {
		name = "tool"
	}
	orig := utf8.RuneCountInString(m.Content)
	m.Content = fmt.Sprintf("[pruned: %s, was %d chars]", name, orig)
}

// CapRAGContext truncates the assembled retrieved-context string.
func CapRAGContext(ctxText string, maxChars int) string {
	if maxChars <= 0 {
		return ctxText
	}
	if utf8.RuneCountInString(ctxText) <= maxChars {
		return ctxText
	}
	runes := []rune(ctxText)
	return string(runes[:maxChars]) + "\n…[rag truncated]"
}

// ToolMeta is the minimum info needed to score tools for retrieval.
type ToolMeta struct {
	Name        string
	Description string
}

// FilterTools returns a subset of indices into metas according to policy.
// alwaysKeep names (e.g. search_knowledge, discover_tools) are always included when present.
func FilterTools(metas []ToolMeta, query string, p *Policy, alwaysKeep map[string]struct{}) []int {
	if p == nil || p.ToolRetrieval == ToolRetrievalOff || len(metas) == 0 {
		out := make([]int, len(metas))
		for i := range metas {
			out[i] = i
		}
		return out
	}
	coreSet := map[string]struct{}{}
	for _, n := range p.ToolCore {
		n = strings.TrimSpace(n)
		if n != "" {
			coreSet[n] = struct{}{}
		}
	}
	selected := map[int]struct{}{}
	for i, m := range metas {
		if _, ok := alwaysKeep[m.Name]; ok {
			selected[i] = struct{}{}
		}
		if _, ok := coreSet[m.Name]; ok {
			selected[i] = struct{}{}
		}
	}
	if p.ToolRetrieval == ToolRetrievalCoreOnly {
		return mapKeysSorted(selected, len(metas))
	}
	// semantic V1: keyword overlap score
	qTokens := tokenize(query)
	type scored struct {
		idx   int
		score int
	}
	var ranked []scored
	for i, m := range metas {
		if _, ok := selected[i]; ok {
			continue
		}
		s := scoreTool(m, qTokens)
		if s > 0 {
			ranked = append(ranked, scored{i, s})
		}
	}
	// sort by score desc
	for i := 0; i < len(ranked); i++ {
		for j := i + 1; j < len(ranked); j++ {
			if ranked[j].score > ranked[i].score {
				ranked[i], ranked[j] = ranked[j], ranked[i]
			}
		}
	}
	k := p.ToolTopK
	if k <= 0 {
		k = 5
	}
	for i := 0; i < len(ranked) && i < k; i++ {
		selected[ranked[i].idx] = struct{}{}
	}
	// If nothing matched besides core, keep core only (already in selected).
	return mapKeysSorted(selected, len(metas))
}

func mapKeysSorted(selected map[int]struct{}, n int) []int {
	out := make([]int, 0, len(selected))
	for i := 0; i < n; i++ {
		if _, ok := selected[i]; ok {
			out = append(out, i)
		}
	}
	return out
}

func tokenize(s string) []string {
	s = strings.ToLower(s)
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_')
	})
	out := make([]string, 0, len(fields))
	seen := map[string]struct{}{}
	add := func(f string) {
		if len(f) < 2 {
			return
		}
		if _, isStop := stopWords[f]; isStop {
			return
		}
		if _, ok := seen[f]; ok {
			return
		}
		seen[f] = struct{}{}
		out = append(out, f)
	}
	for _, f := range fields {
		add(f)
		for _, alias := range queryAliases[f] {
			add(alias)
		}
	}
	return out
}

// queryAliases expands common ES/operator terms to English tool vocabulary
// when embeddings are unavailable (keyword Tool RAG fallback).
var queryAliases = map[string][]string{
	"fallidos":       {"failed", "fail", "error"},
	"fallido":        {"failed", "fail", "error"},
	"canales":        {"channel", "channels"},
	"canal":          {"channel", "channels"},
	"alertas":        {"alert", "alerts"},
	"alerta":         {"alert", "alerts"},
	"registros":      {"logs", "log"},
	"trabajos":       {"jobs", "job"},
	"almacen":        {"storage", "bucket", "buckets"},
	"almacenamiento": {"storage", "bucket", "buckets"},
	"cubos":          {"buckets", "bucket", "storage"},
	"resumen":        {"summary", "kpi"},
}

// stopWords filters common ES/EN filler tokens from tool-retrieval queries so
// they don't inflate scores of unrelated tools (e.g. "mis/para/el/esa").
var stopWords = map[string]struct{}{
	"the": {}, "and": {}, "for": {}, "with": {}, "that": {}, "this": {}, "from": {}, "what": {}, "which": {}, "how": {}, "its": {}, "his": {}, "her": {}, "are": {}, "was": {}, "can": {}, "you": {}, "your": {}, "use": {}, "using": {}, "about": {}, "into": {}, "does": {}, "did": {},
	// Spanish function words: bare "de"/"el"/"si" otherwise substring-match delete_*/etc and fill tool_top_k with noise.
	"de": {}, "el": {}, "la": {}, "las": {}, "los": {}, "un": {}, "una": {}, "uno": {}, "en": {}, "al": {}, "se": {}, "lo": {}, "le": {}, "me": {}, "te": {}, "si": {}, "ya": {}, "es": {}, "mi": {}, "tu": {},
	"del": {}, "que": {}, "con": {}, "por": {}, "para": {}, "como": {}, "donde": {}, "cual": {}, "cuales": {}, "sus": {}, "mis": {}, "tus": {}, "este": {}, "esta": {}, "esto": {}, "eso": {}, "esa": {}, "esas": {}, "esos": {}, "hay": {}, "son": {}, "puedo": {}, "puede": {}, "puedes": {}, "quiero": {}, "dame": {}, "haz": {}, "desde": {}, "sobre": {}, "entre": {}, "tambien": {}, "pero": {}, "mas": {}, "muy": {}, "todo": {}, "toda": {}, "todos": {}, "todas": {},
}

func scoreTool(m ToolMeta, qTokens []string) int {
	if len(qTokens) == 0 {
		return 0
	}
	hay := strings.ToLower(m.Name + " " + m.Description)
	score := 0
	for _, t := range qTokens {
		if strings.Contains(hay, t) {
			score++
			if strings.Contains(strings.ToLower(m.Name), t) {
				score += 2
			}
		}
	}
	return score
}
