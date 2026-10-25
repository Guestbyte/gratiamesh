# Manual test script — LLM catalog, shared providers & CLI

> **Scope:** P0–P2 del plan catálogo upstream + credenciales compartidas + CLI.  
> **Entorno:** k3s-dev (`https://gratiamesh.local`) · usuario admin seed `root`/`root`  
> **Duración orientativa:** 20–30 min

## 0. Prerrequisitos

```bash
cd deploy/k3s-dev && make dev          # cluster OK
curl -fsSk https://gratiamesh.local/health

make build-cli install-cli             # ~/.local/bin/gratiamesh
export SRV='--server https://gratiamesh.local --insecure'

gratiamesh auth login --email root --password root $SRV
gratiamesh auth whoami $SRV
```

**Criterio:** `/health` → `status: ok` · `whoami` → role admin.

---

## 1. CLI — credenciales compartidas (providers)

| # | Acción | Comando | Esperado |
|---|--------|---------|----------|
| 1.1 | Listar (vacío o existentes) | `gratiamesh get llm-providers $SRV` | Tabla JSON/array; sin error 401 |
| 1.2 | Crear provider | `gratiamesh llm providers create -d '{"name":"openrouter","kind":"openrouter","api_key":"sk-or-TEST-..."}' $SRV` | HTTP 201 · `has_api_key: true` (sin mostrar secret) |
| 1.3 | Get por nombre | `gratiamesh llm providers get openrouter $SRV -o json` | Mismo id · `enabled: true` |
| 1.4 | Atajo get | `gratiamesh get llm-providers openrouter $SRV` | Igual que 1.3 |
| 1.5 | Rotar key | `gratiamesh llm providers update openrouter -d '{"api_key":"sk-or-NEW-..."}' $SRV` | 200 · sigue `has_api_key: true` |
| 1.6 | Listar de nuevo | `gratiamesh get llm-providers $SRV` | Fila `openrouter` presente |

**Notas:** sustituir `sk-or-TEST-...` por una key real de OpenRouter en dev.

---

## 2. CLI — LLM sin api_key propia

| # | Acción | Comando | Esperado |
|---|--------|---------|----------|
| 2.1 | Crear LLM sin key | `gratiamesh create llms -d '{"name":"cli-shared-test","provider":"openrouter","model_name":"deepseek/deepseek-v4-flash","enabled":true}' $SRV` | 201 · sync Bifrost OK (puede tardar) |
| 2.2 | Verificar fila | `gratiamesh get llms cli-shared-test $SRV -o json` | `has_api_key: false` · provider `openrouter` |
| 2.3 | Sync status | `gratiamesh llm sync-status $SRV -o json` | Fila `cli-shared-test` con `sync_status: synced` (o `pending` → reintentar tras job) |
| 2.4 | Reconcile | `gratiamesh llm reconcile --yes $SRV` | `queued: true` |
| 2.5 | Test conexión (UI o API) | Playground o `gratiamesh api POST /api/v1/llm/test-connection -d '{"provider":"openrouter","model_name":"deepseek/deepseek-v4-flash","type":"llm"}' $SRV` | `success: true` |

**Fallo esperado (negativo):** borrar provider con LLMs activos:

```bash
gratiamesh llm providers delete openrouter --yes $SRV
# → 409 conflict si cli-shared-test sigue usando openrouter
```

---

## 3. CLI — catálogo upstream

| # | Acción | Comando | Esperado |
|---|--------|---------|----------|
| 3.1 | Listar catálogo | `gratiamesh llm catalog --provider openrouter $SRV -o json` | `data[]` con modelos · campo `provider` |
| 3.2 | Filtro registered | `gratiamesh llm catalog --provider openrouter --registered false --page-size 5 $SRV` | Solo modelos no registrados |
| 3.3 | Búsqueda | `gratiamesh llm catalog --provider openrouter --q deepseek $SRV` | Subconjunto con “deepseek” en nombre/id |
| 3.4 | Segunda llamada (cache) | Repetir 3.1 inmediatamente | Misma respuesta · latencia menor (cache TTL 30 min) |
| 3.5 | Invalidar cache | `gratiamesh llm reconcile --yes $SRV` | Tras job, catálogo sigue coherente |

---

## 4. UI v2 — paridad con CLI

Abrir `https://gratiamesh.local/admin/build/models`

| # | Pestaña | Verificación |
|---|---------|--------------|
| 4.1 | **Providers** | Tabla muestra `openrouter` · badge “Configured” |
| 4.2 | **Providers** | Crear/editar credential · toast éxito |
| 4.3 | **Models** | New model → provider `openrouter` → hint “Optional — shared credential” · crear sin API key |
| 4.4 | **Discover** | Lista upstream · botón “Register model” pre-rellena formulario |
| 4.5 | **Sync status** | Fila del LLM creado · Reconcile encola job |

---

## 5. Assistant (opcional)

En chat con `agent:gratia-assistant`:

1. “Lista providers LLM compartidos” → tool `gm_list_llm_providers`
2. “Catálogo openrouter no registrados” → `gm_list_llm_catalog`
3. “Estado sync de LLMs” → `gm_llm_sync_status`

---

## 6. Limpieza

```bash
gratiamesh delete llms cli-shared-test --yes $SRV
gratiamesh llm providers delete openrouter --yes $SRV
```

**Criterio final:** `get llm-providers` vacío · LLM de prueba eliminado.

---

## Checklist resumen

- [ ] CLI providers CRUD
- [ ] LLM create sin `api_key` con provider compartido
- [ ] `llm catalog` / `sync-status` / `reconcile`
- [ ] UI Providers + Discover + modal shared key
- [ ] Limpieza completada

Ver también: [`MODEL_CATALOG.md`](MODEL_CATALOG.md) · [`CLI.md`](CLI.md)
