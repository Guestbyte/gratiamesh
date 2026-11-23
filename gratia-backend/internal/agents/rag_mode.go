package agents

import "strings"

// RagMode controls retrieval strategy for a leaf agent (see
// docs/RAG_ARCHITECTURES_ANALYSIS.md §3 Arquitectura 3 — Fase 1).
//
// Always normalize at the read path so a malformed or missing value never
// reaches downstream code.
const (
	RagModeAlways   = "always"
	RagModeToolOnly = "tool_only"
	RagModeAuto     = "auto"
)

// NormalizeRagMode returns a known rag_mode or "always" as the safe default.
func NormalizeRagMode(raw string) string {
	switch strings.TrimSpace(raw) {
	case "", RagModeAlways:
		return RagModeAlways
	case RagModeToolOnly:
		return RagModeToolOnly
	case RagModeAuto:
		return RagModeAuto
	default:
		return RagModeAlways
	}
}

// ShouldPreInjectRAG decides whether SupervisorGraph should pre-inject
// retrieved context before the first model call. tool_only never
// pre-injects; auto falls back to true on ambiguous queries.
func ShouldPreInjectRAG(mode, query string) bool {
	switch NormalizeRagMode(mode) {
	case RagModeToolOnly:
		return false
	case RagModeAuto:
		return autoModePrefersPreInject(query)
	default:
		return true
	}
}

// autoModePrefersPreInject uses a tiny keyword heuristic (no extra LLM
// call). Factual lookups → pre-inject. Multi-hop / comparative /
// list-style → defer to tool.
func autoModePrefersPreInject(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	// Signals that suggest "the model should call search_knowledge itself".
	deferSignals := []string{
		"compare", "compar", "difference", "differences",
		"list all", "list every", "enumera", "enumere",
		"multi", "relac", "relation", "versus", "vs ", "vs.",
		"graph", "grafo",
		"diferenc",
	}
	for _, s := range deferSignals {
		if strings.Contains(q, s) {
			return false
		}
	}
	return true
}
