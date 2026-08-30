package metrics

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteContextPolicyPrometheus(t *testing.T) {
	AddContextPolicyTruncatedToolResult()
	AddContextPolicyPrunedToolRound()
	AddContextPolicySummary("extractive")
	AddContextPolicySummary("llm")
	AddContextPolicyRAGTruncated()
	ObserveContextPolicyToolsInPrompt(12)
	AddContextPolicyToolsExpanded(3)

	var buf bytes.Buffer
	WriteContextPolicyPrometheus(&buf)
	out := buf.String()
	for _, needle := range []string{
		"context_policy_truncated_tool_results_total",
		"context_policy_pruned_tool_rounds_total",
		"context_policy_summaries_total{mode=\"extractive\"}",
		"context_policy_summaries_total{mode=\"llm\"}",
		"context_policy_rag_truncated_total",
		"context_policy_tools_in_prompt_sum",
		"context_policy_tools_expanded_total",
	} {
		if !strings.Contains(out, needle) {
			t.Fatalf("missing %q in:\n%s", needle, out)
		}
	}
}
