package agentmemory

import "strings"

const memoryRunHint = `Shared team memory (memory_* tools):
- For client/project/team facts, use memory_query (or memory_recent) first — one or two calls is usually enough.
- If memory_query returns hits with snippets, answer from those snippets only. Do not invent details (hosting, VPS, pricing) that are not in the hits.
- Do not call search_knowledge when memory already answered the question.
- If search_knowledge fails (embeddings/provider error), do not retry it; use memory snippets or state you only know what memory returned.
- Read-only memory access: never call memory_write_page, memory_message_send, or memory_message_pop.`

// EnrichSystemPrompt adds run-time guidance when memory tools are attached.
func EnrichSystemPrompt(base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return memoryRunHint
	}
	if strings.Contains(base, "memory_* tools") {
		return base
	}
	return base + "\n\n" + memoryRunHint
}
