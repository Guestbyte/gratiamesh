# Preset exam-mode

Evaluación: solo knowledge del curso, sin tools externas.

## Guardrails sugeridos

```yaml
id: edu-exam-tool-allowlist
kind: tool_allowlist
attach_to: role
attach_id: student
spec:
  allowed_tools:
    - search_knowledge
```

Combinar con `require_rag_citation` y system prompt que prohíba dar la solución final.

Ver [`../tutor-with-citations/`](../tutor-with-citations/) como base.
