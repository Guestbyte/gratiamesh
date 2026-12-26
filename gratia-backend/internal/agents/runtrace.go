package agents

import (
	"context"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

type runTraceKey struct{}

// KnowledgeVia identifies how a knowledge collection entered the run context.
const (
	KnowledgeViaPreinject = "preinject"
	KnowledgeViaTool      = "tool"
)

// Minimum vector cosine to attribute a knowledge hit. Pre-inject is stricter
// because rag_mode=always retrieves on every turn and weak RRF/trigram noise
// would otherwise mark all linked collections as "used".
const (
	MinVectorScorePreinject = 0.50
	MinVectorScoreTool      = 0.35
	MaxCitationsPerRun      = 5
	MaxCitationSnippetRunes = 500
)

// KnowledgeHit is one collection that actually contributed retrieved chunks.
type KnowledgeHit struct {
	ID        string
	Chunks    int
	BestScore float64
	Via       string
}

// CitationHit is one retrieved passage kept for verifiable UI citations.
type CitationHit struct {
	ChunkID     string
	KnowledgeID string
	Score       float64
	Snippet     string
	DocumentID  string
	FileName    string
	SourceURI   string
	Via         string
}

// SQLTraceMeta records structured metadata for one SQL tool execution (stored
// inside agent_run_traces JSONB; never contains credentials or raw PII).
type SQLTraceMeta struct {
	Mode           string   `json:"mode"`
	DatasourceID   string   `json:"datasource_id,omitempty"`
	DatasourceName string   `json:"datasource_name,omitempty"`
	Relations      []string `json:"relations,omitempty"`
	DataProducts   []string `json:"data_products,omitempty"`
	SQL            string   `json:"sql,omitempty"`
	SQLSHA256      string   `json:"sql_sha256,omitempty"`
	RowCount       int      `json:"row_count"`
	Truncated      bool     `json:"truncated"`
	PayloadBytes   int      `json:"payload_bytes"`
	DurationMS     int64    `json:"duration_ms"`
	PIIMaskedCols  []string `json:"pii_masked_cols,omitempty"`
	PIIBlocked     bool     `json:"pii_blocked,omitempty"`
	RLSApplied     []string `json:"rls_applied,omitempty"`
	ErrorCode      string   `json:"error_code,omitempty"`
}

type sqlTraceSlotKey struct{}

type sqlTraceSlot struct {
	meta *SQLTraceMeta
}

// WithSQLTraceSlot attaches a mutable slot to ctx so a SQL tool execution can
// report structured SQLTraceMeta back to RecordToolExecution.
func WithSQLTraceSlot(ctx context.Context) context.Context {
	return context.WithValue(ctx, sqlTraceSlotKey{}, &sqlTraceSlot{})
}

// SetSQLTrace stores meta on the active SQL trace slot in ctx, if present.
func SetSQLTrace(ctx context.Context, meta *SQLTraceMeta) {
	if slot, ok := ctx.Value(sqlTraceSlotKey{}).(*sqlTraceSlot); ok && slot != nil {
		slot.meta = meta
	}
}

// SQLTraceFromContext returns the SQLTraceMeta recorded during this tool call.
func SQLTraceFromContext(ctx context.Context) *SQLTraceMeta {
	if slot, ok := ctx.Value(sqlTraceSlotKey{}).(*sqlTraceSlot); ok && slot != nil {
		return slot.meta
	}
	return nil
}

// ToolExecutionHit records one tool invocation during an agent run.
type ToolExecutionHit struct {
	Name       string `json:"name"`
	Args       string `json:"args,omitempty"`
	ArgsHash   string `json:"args_hash,omitempty"`
	Result     string `json:"result,omitempty"`
	LatencyMS  int64  `json:"latency_ms,omitempty"`
	Backend    string `json:"backend,omitempty"`
	ToolType   string `json:"tool_type,omitempty"`
	MCPServer  string `json:"mcp_server,omitempty"`
	MCPCommand string        `json:"mcp_command,omitempty"`
	SQL        *SQLTraceMeta `json:"sql,omitempty"`
}

type toolExecMetaKey struct{}

// ToolExecMeta carries optional backend details for a tool round (set by adapters).
type ToolExecMeta struct {
	Backend    string
	ToolType   string
	MCPServer  string
	MCPCommand string
}

// WithToolExecMeta attaches backend metadata read when recording tool execution.
func WithToolExecMeta(ctx context.Context, meta ToolExecMeta) context.Context {
	return context.WithValue(ctx, toolExecMetaKey{}, meta)
}

// ToolExecMetaFromContext returns adapter metadata for the current tool call.
func ToolExecMetaFromContext(ctx context.Context) (ToolExecMeta, bool) {
	meta, ok := ctx.Value(toolExecMetaKey{}).(ToolExecMeta)
	return meta, ok
}

// RunTrace accumulates knowledge collections that meaningfully contributed
// chunks during one agent invocation (pre-inject RAG and/or search_knowledge).
type RunTrace struct {
	mu              sync.Mutex
	hits            map[string]*KnowledgeHit
	order           []string
	citations       []CitationHit
	toolExecutions  []ToolExecutionHit
	doomLastFP      string
	doomConsecutive int
}

// WithRunTrace attaches a fresh accumulator to ctx.
func WithRunTrace(ctx context.Context) (context.Context, *RunTrace) {
	t := &RunTrace{hits: make(map[string]*KnowledgeHit)}
	return context.WithValue(ctx, runTraceKey{}, t), t
}

// RunTraceFromContext returns the accumulator, or nil.
func RunTraceFromContext(ctx context.Context) *RunTrace {
	t, _ := ctx.Value(runTraceKey{}).(*RunTrace)
	return t
}

// RecordKnowledgeDocs attributes collections from retrieved documents.
// Only docs with vector_score >= minScore count — weak hybrid matches are ignored.
func RecordKnowledgeDocs(ctx context.Context, docs []*schema.Document, via string, minScore float64) {
	t := RunTraceFromContext(ctx)
	if t == nil || len(docs) == 0 {
		return
	}
	for _, d := range docs {
		id, ok := knowledgeIDFromDocMeta(d)
		if !ok {
			continue
		}
		score := vectorScoreFromDocMeta(d)
		if score < minScore {
			continue
		}
		t.record(id, score, via)
		t.recordCitation(d, id, score, via)
	}
}

func (t *RunTrace) record(id string, score float64, via string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	h, ok := t.hits[id]
	if !ok {
		h = &KnowledgeHit{ID: id, Via: via, BestScore: score}
		t.hits[id] = h
		t.order = append(t.order, id)
	}
	h.Chunks++
	if score > h.BestScore {
		h.BestScore = score
	}
	// Prefer explicit tool attribution if both paths hit the same collection.
	if via == KnowledgeViaTool {
		h.Via = KnowledgeViaTool
	}
}

func (t *RunTrace) recordCitation(d *schema.Document, knowledgeID string, score float64, via string) {
	if d == nil {
		return
	}
	chunkID := strings.TrimSpace(d.ID)
	if chunkID == "" {
		return
	}
	c := CitationHit{
		ChunkID:     chunkID,
		KnowledgeID: knowledgeID,
		Score:       score,
		Snippet:     truncateSnippet(d.Content, MaxCitationSnippetRunes),
		Via:         via,
	}
	if d.MetaData != nil {
		c.DocumentID = metaString(d.MetaData, "document_id")
		c.FileName = metaString(d.MetaData, "file_name")
		c.SourceURI = metaString(d.MetaData, "source_uri")
	}
	t.RecordCitationHit(c)
}

// RecordCitationHit appends or upgrades a citation (RAG or web). Dedupes by ChunkID or SourceURI.
func (t *RunTrace) RecordCitationHit(c CitationHit) {
	if t == nil {
		return
	}
	c.Snippet = truncateSnippet(c.Snippet, MaxCitationSnippetRunes)
	key := strings.TrimSpace(c.ChunkID)
	if key == "" {
		key = strings.TrimSpace(c.SourceURI)
	}
	if key == "" {
		return
	}
	if c.ChunkID == "" {
		c.ChunkID = key
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.citations {
		existing := t.citations[i].ChunkID
		if existing == "" {
			existing = t.citations[i].SourceURI
		}
		if existing == key {
			if c.Score > t.citations[i].Score {
				t.citations[i] = c
			}
			return
		}
	}
	t.citations = append(t.citations, c)
}

func truncateSnippet(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || s == "" {
		return s
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "…"
}

func metaString(meta map[string]any, key string) string {
	v, ok := meta[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	default:
		return ""
	}
}

// KnowledgeHitsCopy returns attributed hits in first-seen order.
func (t *RunTrace) KnowledgeHitsCopy() []KnowledgeHit {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]KnowledgeHit, 0, len(t.order))
	for _, id := range t.order {
		if h := t.hits[id]; h != nil {
			out = append(out, *h)
		}
	}
	return out
}

// CitationsCopy returns top passages by score (cap MaxCitationsPerRun).
func (t *RunTrace) CitationsCopy() []CitationHit {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.citations) == 0 {
		return nil
	}
	out := make([]CitationHit, len(t.citations))
	copy(out, t.citations)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Score > out[j].Score
	})
	if len(out) > MaxCitationsPerRun {
		out = out[:MaxCitationsPerRun]
	}
	return out
}

// KnowledgeIDsCopy returns attributed knowledge ids (compat helper).
func (t *RunTrace) KnowledgeIDsCopy() []string {
	hits := t.KnowledgeHitsCopy()
	if len(hits) == 0 {
		return nil
	}
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.ID
	}
	return out
}

// RecordToolExecution stores one executed tool for playground telemetry.
func RecordToolExecution(ctx context.Context, hit ToolExecutionHit) {
	t := RunTraceFromContext(ctx)
	if t == nil {
		return
	}
	if meta, ok := ToolExecMetaFromContext(ctx); ok {
		if hit.Backend == "" {
			hit.Backend = meta.Backend
		}
		if hit.ToolType == "" {
			hit.ToolType = meta.ToolType
		}
		if hit.MCPServer == "" {
			hit.MCPServer = meta.MCPServer
		}
		if hit.MCPCommand == "" {
			hit.MCPCommand = meta.MCPCommand
		}
	}
	if hit.SQL == nil {
		hit.SQL = SQLTraceFromContext(ctx)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.toolExecutions = append(t.toolExecutions, hit)
}

// ToolExecutionsCopy returns tool invocations recorded during the run.
func (t *RunTrace) ToolExecutionsCopy() []ToolExecutionHit {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.toolExecutions) == 0 {
		return nil
	}
	out := make([]ToolExecutionHit, len(t.toolExecutions))
	copy(out, t.toolExecutions)
	return out
}

func vectorScoreFromDocMeta(d *schema.Document) float64 {
	if d == nil || d.MetaData == nil {
		return 0
	}
	v, ok := d.MetaData["vector_score"]
	if !ok {
		// Fall back to fused score only when vector cosine is absent.
		v, ok = d.MetaData["score"]
		if !ok {
			return 0
		}
	}
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return 0
	}
}
