# GratiaMesh — documentación interna

Repositorio **privado** de estrategia, backlog detallado, GTM, investigaciones y runbooks operativos (VPS/UAT).

El código y la documentación OSS viven en [Guestbyte/gratiamesh](https://github.com/Guestbyte/gratiamesh) (`main`). Este repo **no** sustituye a `docs/PLAN_*` públicos ni a `PUBLIC_ROADMAP.md`; complementa lo que no debe ir en un clon público.

## Contenido

| Ruta | Descripción |
|------|-------------|
| `TODO.md` | Backlog priorizado #1–#14 |
| `docs/TODO_DEFERRED.md` | Ítems diferidos |
| `docs/PRODUCT_STRATEGY.md` | North star, ICP, pilares |
| `docs/PLAN_USE_CASES.md` | Wedge y casos de uso |
| `docs/PLAN_MURCIA_AGENT_TOOLS.md` | PoC cliente |
| `docs/informe-go-to-market-*.md` | GTM / ABM |
| `docs/TODO_INVESTIGATIONS/*` | Investigaciones |
| `docs/TOOLS_SKILLS_KNOWLEDGE.md` | Notas tools/skills |
| `ops/TEST_VPS_OVH.md` | Runbook VPS OVH / Compose prod |
| `ops/UI_MANUAL_TEST.md` | UAT UI con URLs reales |

## Clonar (equipo Guestbyte)

```bash
git clone git@github.com:Guestbyte/gratiamesh-internal.git
cd gratiamesh-internal
```

## Sincronizar desde `gratiamesh`

```bash
cd /path/to/gratiamesh
./scripts/sync-to-gratiamesh-internal.sh /path/to/gratiamesh-internal
```

Ver también [`docs/INTERNAL_DOCUMENTATION.md`](https://github.com/Guestbyte/gratiamesh/blob/main/docs/INTERNAL_DOCUMENTATION.md) en el monorepo OSS.

## Seguridad

No commitear `.env`, contraseñas VPS ni claves API.
