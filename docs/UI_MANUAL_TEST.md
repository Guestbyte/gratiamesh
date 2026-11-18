# Guión de prueba manual — UI GratiaMesh

> **Viajes de valor (GTM):** [`UAT_GTM_USE_CASES.md`](UAT_GTM_USE_CASES.md). Este archivo describe **pantallas y controles** con URLs **sustituibles**.

Sustituye en todo el guión:

| Placeholder | Ejemplo |
|-------------|---------|
| `BASE` | `https://your-host.example.com` (tu instancia) |
| Login consola | `BASE/admin/login` |
| Chat producto | `BASE/app/` |

Usuario tras **instalación nueva** (DB vacía): seed `root` / `root` — rotar antes de uso real. No uses esa pareja como credencial pública compartida.

Seed: `fixtures/seed/dev-baseline.json` vía `scripts/seed-import.sh` o `make seed` con `GRATIA_URL=BASE`.

## Cómo devolver el feedback

Una línea por paso. Marcas: `OK`, `FALLO`, `BLOQUEADO` (sin clave LLM), `AUSENTE` (control no en esta build).

No borres filas del seed ni guardes **Settings** sin intención.

## Inventario esperado tras seed

Sin credencial `openrouter`, modelos/knowledge/agentes de producto pueden quedar `BLOQUEADO`. MCP/sandboxes del fixture (`poc-*`, demos turismo) y tools `gm_*` suelen crearse igual.

| Qué | Dónde |
|-----|--------|
| `GratiaMesh Assistant` | Build → Agents |
| Agentes de producto (si hay modelos) | Build → Agents |
| Sandboxes `poc-python`, etc. | Build → Sandboxes |
| Datasource `seed-gratia-postgres` | Discover → Datasources (`SEED_POSTGRES_HOST` = host del VPS o `postgres` en compose local) |

## Pasos (resumen)

Sustituye `BASE` en cada URL.

| # | Acción | Esperado |
|---|--------|----------|
| 0.1 | Abre `BASE/admin/login` | Formulario login; página no en blanco |
| 1.2 | `root` / contraseña correcta | Entras a `/admin/` |
| 2.2 | Acceso **Agents** | `/admin/build/agents` |
| 6.1 | Build → **Sandboxes** | Lista sandboxes de seed |
| 10.6 | Cerrar sesión; abrir `BASE/admin/build/agents` | Redirect a login |
| 12.1 | `BASE/api/v1/version` | JSON `version` + `build_date` |

Lista completa de pasos 0–13 (responsive, jobs, chat): misma estructura que antes; usa siempre `BASE` en lugar de un host fijo.

## Volver a sembrar

```bash
# export OPENROUTER_API_KEY=...
export GRATIA_URL=https://your-host.example.com
# En VPS remoto, si aplica:
# export SEED_POSTGRES_HOST=your-host.example.com
make seed
```

Local con k3s-dev / compose: `GRATIA_URL=https://gratiamesh.local`, sin `SEED_POSTGRES_HOST`.

## Runbook con URLs reales (mantenedores)

UAT con hostnames concretos: `docs/private/ops/UI_MANUAL_TEST.md` (local gitignored) o `~/gratiamesh-private/ops/` en el VPS de mantenedores — no publicado en GitHub.
