# Education presets — GratiaMesh

Pre-built packs for **education, NGOs, and SMEs**. Principle: *thin engine, generous presets* ([`docs/OPEN_SOURCE_STRATEGY.md`](../../docs/OPEN_SOURCE_STRATEGY.md)).

| Preset | Description |
|--------|-------------|
| [`edu-minimal-compose/`](edu-minimal-compose/) | Suggested `.env` variables for classroom use |
| [`tutor-with-citations/`](tutor-with-citations/) | Tutor agent + citations + student quota |
| [`exam-mode/`](exam-mode/) | Assessment: no external tools, course RAG |
| [`research-mode/`](research-mode/) | Research: strict citations |
| [`literacy-pack-es/`](literacy-pack-es/) | Digital literacy skills (ES) |
| [`ngo-transparency-pack/`](ngo-transparency-pack/) | NGO: source transparency |

## Import (G0)

1. Bring up the stack: `make dev` ([`docs/EDUCATION_QUICKSTART.md`](../../docs/EDUCATION_QUICKSTART.md)).
2. Create knowledge per preset `knowledge.*.yaml` (upload, git, or web).
3. Create agent from `agent.*.yaml` (API `POST /api/v1/agents` or UI `/agents`).
4. Apply guardrails manually per YAML (until engine G1) or document in the institution runbook.
5. Attach Skills to the system prompt or future skills UI.

Future **G2:** `POST /api/v1/import` with `manifest.yaml`.

## Manifest

Each preset with `manifest.yaml` lists:

```yaml
version: "1"
name: tutor-with-citations
requires_gratia: ">=2.0.0"
components:
  agents: [agent.tutor.yaml]
  guardrails: [guardrails.require-citations.yaml, guardrails.student-15k-day.yaml]
  skills: [skills.disclaimer-es.md]
  knowledge: [knowledge.placeholder.yaml]
```

Rules: [`docs/GUARDRAILS_RULES.md`](../../docs/GUARDRAILS_RULES.md).