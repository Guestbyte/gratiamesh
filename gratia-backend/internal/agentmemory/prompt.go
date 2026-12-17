package agentmemory

import "strings"

const memoryRunHintBase = `Shared team memory (memory_* tools):
- For client/project/team facts, use memory_query (or memory_recent) first — one or two calls is usually enough.
- If memory_query returns hits with snippets, answer from those snippets only. Do not invent details (hosting, VPS, pricing) that are not in the hits.
- Do not call search_knowledge when memory already answered the question.
- If search_knowledge fails (embeddings/provider error), do not retry it; use memory snippets or state you only know what memory returned.`

const memoryRunHintReadOnly = `- Read-only memory access: never call memory_write_page, memory_message_send, or memory_message_pop.`

const memoryRunHintWrite = `- You have write access: when the user asks to remember/save preferences or team facts, call memory_write_page (and related write tools). Do not claim memory is read-only.`

// EnrichSystemPrompt adds run-time guidance when memory tools are attached.
// canWrite selects write vs read-only instructions (must match bound tools).
func EnrichSystemPrompt(base string, canWrite bool) string {
	hint := memoryRunHintBase + "\n"
	if canWrite {
		hint += memoryRunHintWrite
	} else {
		hint += memoryRunHintReadOnly
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return hint
	}
	if strings.Contains(base, "memory_* tools") {
		return base
	}
	return base + "\n\n" + hint
}
