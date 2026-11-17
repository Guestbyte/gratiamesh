# Preset exam-mode

Evaluación: solo knowledge del curso, sin tools externas.

## Guardrails sugeridos

```yaml
# agents.tool_policy (UI: Build → Agents → allow/deny tool names)
allow:
  - search_knowledge
deny: []
```

Ver también [`guardrails.tool-allowlist.yaml`](guardrails.tool-allowlist.yaml). Combinar con `require_rag_citation` y system prompt que prohíba dar la solución final.

Ver [`../tutor-with-citations/`](../tutor-with-citations/) como base.
