# Exam-mode preset

Assessment: course knowledge only, no external tools.

## Suggested guardrails

```yaml
# agents.tool_policy (UI: Build → Agents → allow/deny tool names)
allow:
  - search_knowledge
deny: []
```

See also [`guardrails.tool-allowlist.yaml`](guardrails.tool-allowlist.yaml). Combine with `require_rag_citation` and a system prompt that forbids giving the final solution.

See [`../tutor-with-citations/`](../tutor-with-citations/) as a base.