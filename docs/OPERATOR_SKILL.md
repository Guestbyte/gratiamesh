# Operator skill (`gratia-operate`)

Agent Skill for **external** agents (Cursor, Claude Code, …) that connect to a running GratiaMesh instance. This is not the contributor skill `.cursor/skills/gratiamesh-cli` and not the in-product `gratia-assistant`.

## Where it lives

| Copy | Role |
|------|------|
| [`skills/gratia-operate/`](../skills/gratia-operate/) | Source of truth |
| `GET /skills/gratia-operate/SKILL.md` | Embedded in the API binary; matches `/api/v1/version` |
| [gratiamesh.com/#skill](https://gratiamesh.com/#skill) | Public install notes |
| [`landing/skills/`](../landing/skills/) | GitHub Pages mirror |

After editing `skills/`:

```bash
make skills-embed
```

## Install (operator)

```bash
export GRATIA_URL=https://your-host
mkdir -p ~/.agents/skills/gratia-operate/references
curl -fsS "$GRATIA_URL/skills/gratia-operate/SKILL.md" \
  -o ~/.agents/skills/gratia-operate/SKILL.md
for f in connect cli rest operate; do
  curl -fsS "$GRATIA_URL/skills/gratia-operate/references/$f.md" \
    -o ~/.agents/skills/gratia-operate/references/$f.md
done
```

The agent probes `gratiamesh` on `PATH`. If the CLI is missing it uses REST + `/openapi.json`. Do not require a repo clone.

## Surfaces (feature coverage)

| Surface | Status |
|---------|--------|
| API | Public `GET /skills`, `GET /skills/*` (no auth; no secrets) |
| Audit / KPIs / Prom / Grafana / usage | N/A — static read of markdown |
| Assistant `gm_*` | N/A — skill is for external agents, not `gratia-assistant` |
| CLI | N/A — skill consumes existing CLI or REST; no new shortcut |
