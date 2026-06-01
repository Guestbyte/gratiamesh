# Presets educación — GratiaMesh

Packs precreados para **educación, ONG y PYME**. Principio: *motor fino, presets generosos* ([`docs/OPEN_SOURCE_STRATEGY.md`](../../docs/OPEN_SOURCE_STRATEGY.md)).

| Preset | Descripción |
|--------|-------------|
| [`edu-minimal-compose/`](edu-minimal-compose/) | Variables `.env` sugeridas para aula |
| [`tutor-with-citations/`](tutor-with-citations/) | Agente tutor + citas + cuota student |
| [`exam-mode/`](exam-mode/) | Evaluación: sin tools externas, RAG del curso |
| [`research-mode/`](research-mode/) | Investigación: citas estrictas |
| [`literacy-pack-es/`](literacy-pack-es/) | Skills de alfabetización digital (ES) |
| [`ngo-transparency-pack/`](ngo-transparency-pack/) | ONG: transparencia de fuentes |

## Importación (G0)

1. Levantar stack: `make dev` ([`docs/EDUCATION_QUICKSTART.md`](../../docs/EDUCATION_QUICKSTART.md)).
2. Crear knowledge según `knowledge.*.yaml` del preset (upload, git o web).
3. Crear agente desde `agent.*.yaml` (API `POST /api/v1/agents` o UI `/agents`).
4. Aplicar guardrails manualmente según YAML (hasta motor G1) o documentar en runbook del centro.
5. Adjuntar Skills al system prompt o futura UI de skills.

Futuro **G2:** `POST /api/v1/import` con `manifest.yaml`.

## Manifest

Cada preset con `manifest.yaml` lista:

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

Reglas: [`docs/GUARDRAILS_RULES.md`](../../docs/GUARDRAILS_RULES.md).
