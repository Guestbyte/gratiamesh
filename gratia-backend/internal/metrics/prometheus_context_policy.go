package metrics

import (
	"fmt"
	"io"
	"sync/atomic"
)

var (
	contextPolicyTruncatedToolResults atomic.Uint64
	contextPolicyPrunedToolRounds     atomic.Uint64
	contextPolicySummariesExtractive  atomic.Uint64
	contextPolicySummariesLLM         atomic.Uint64
	contextPolicyRAGTruncated         atomic.Uint64
	contextPolicyToolsInPromptSum     atomic.Uint64
	contextPolicyToolsInPromptCount   atomic.Uint64
	contextPolicyToolsExpandedTotal   atomic.Uint64
)

// AddContextPolicyTruncatedToolResult increments single tool-result truncations.
func AddContextPolicyTruncatedToolResult() {
	contextPolicyTruncatedToolResults.Add(1)
}

// AddContextPolicyPrunedToolRound increments prune passes over old tool rounds.
func AddContextPolicyPrunedToolRound() {
	contextPolicyPrunedToolRounds.Add(1)
}

// AddContextPolicySummary records a history summarization (extractive|llm).
func AddContextPolicySummary(mode string) {
	switch mode {
	case "llm":
		contextPolicySummariesLLM.Add(1)
	default:
		contextPolicySummariesExtractive.Add(1)
	}
}

// AddContextPolicyRAGTruncated increments RAG pre-inject char cap hits.
func AddContextPolicyRAGTruncated() {
	contextPolicyRAGTruncated.Add(1)
}

// ObserveContextPolicyToolsInPrompt records tools exposed in a run toolset.
func ObserveContextPolicyToolsInPrompt(n int) {
	if n < 0 {
		return
	}
	contextPolicyToolsInPromptCount.Add(1)
	contextPolicyToolsInPromptSum.Add(uint64(n))
}

// AddContextPolicyToolsExpanded increments mid-run Tool RAG expansions.
func AddContextPolicyToolsExpanded(n int) {
	if n <= 0 {
		return
	}
	contextPolicyToolsExpandedTotal.Add(uint64(n))
}

// ContextPolicyToolsExpanded returns expand counter (tests).
func ContextPolicyToolsExpanded() uint64 {
	return contextPolicyToolsExpandedTotal.Load()
}

// ContextPolicyTruncatedToolResults returns counter (tests).
func ContextPolicyTruncatedToolResults() uint64 {
	return contextPolicyTruncatedToolResults.Load()
}

// WriteContextPolicyPrometheus emits context-policy counters in Prometheus text format.
func WriteContextPolicyPrometheus(w io.Writer) {
	fmt.Fprintf(w, "# HELP context_policy_truncated_tool_results_total Tool results truncated by max_tool_result_chars\n")
	fmt.Fprintf(w, "# TYPE context_policy_truncated_tool_results_total counter\n")
	fmt.Fprintf(w, "context_policy_truncated_tool_results_total %d\n", contextPolicyTruncatedToolResults.Load())

	fmt.Fprintf(w, "# HELP context_policy_pruned_tool_rounds_total Old tool-result prune passes\n")
	fmt.Fprintf(w, "# TYPE context_policy_pruned_tool_rounds_total counter\n")
	fmt.Fprintf(w, "context_policy_pruned_tool_rounds_total %d\n", contextPolicyPrunedToolRounds.Load())

	fmt.Fprintf(w, "# HELP context_policy_summaries_total History summarizations by mode\n")
	fmt.Fprintf(w, "# TYPE context_policy_summaries_total counter\n")
	fmt.Fprintf(w, "context_policy_summaries_total{mode=\"extractive\"} %d\n", contextPolicySummariesExtractive.Load())
	fmt.Fprintf(w, "context_policy_summaries_total{mode=\"llm\"} %d\n", contextPolicySummariesLLM.Load())

	fmt.Fprintf(w, "# HELP context_policy_rag_truncated_total RAG pre-inject contexts truncated\n")
	fmt.Fprintf(w, "# TYPE context_policy_rag_truncated_total counter\n")
	fmt.Fprintf(w, "context_policy_rag_truncated_total %d\n", contextPolicyRAGTruncated.Load())

	count := contextPolicyToolsInPromptCount.Load()
	sum := float64(contextPolicyToolsInPromptSum.Load())
	fmt.Fprintf(w, "# HELP context_policy_tools_in_prompt Tools exposed to the model per BuildToolset\n")
	fmt.Fprintf(w, "# TYPE context_policy_tools_in_prompt summary\n")
	fmt.Fprintf(w, "context_policy_tools_in_prompt_sum %.0f\n", sum)
	fmt.Fprintf(w, "context_policy_tools_in_prompt_count %d\n", count)

	fmt.Fprintf(w, "# HELP context_policy_tools_expanded_total Tools injected mid-run after discover_tools\n")
	fmt.Fprintf(w, "# TYPE context_policy_tools_expanded_total counter\n")
	fmt.Fprintf(w, "context_policy_tools_expanded_total %d\n", contextPolicyToolsExpandedTotal.Load())
}
