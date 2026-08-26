# CONFIG_IMPORT_EXPORT_PLAN.md — Snapshot de configuración entre entornos

> **Estado:** Plan de producto (sin implementación).
> **Fecha:** 2026-08-26.
> **Relación:** Complementa y **prioriza** frente a [`GITOPS_PLAN.md`](GITOPS_PLAN.md) Fase 1.
>   GitOps (git pull/sync continuo) queda **diferido**. Este documento es la fuente de verdad
>   para el MVP de import/export de definiciones.
> **Objetivo de producto:** Replicar un estado configurado entre despliegues con distintas
>   URLs, branding, secretos e instancias (dev → staging → prod, o marca A → marca B),
>   **sin** volcar vectores, chunks ni runtime.

---

## TL;DR

1. Bundle versionado de **solo definiciones** (agents, tools, LLMs, knowledge config, …).
2. Admin elige **scope** (tipos + filtros finos) en la UI.
3. Artefacto persistido (SeaweedFS) + descarga + opcional mirror a bucket.
4. Export programable (cron).
5. Secretos: el admin elige en cada export entre **modo A** (omitir) o **modo C** (zip cifrado con passphrase). Nunca plaintext sin cifrar.
6. Import con dry-run + merge; destino puede tener URLs/branding distintos — el scope decide qué se pisa.

---

## 1. Motivación y casos de uso

| Caso | Qué se exporta | Qué se deja fuera / se reconfigura en destino |
|------|----------------|-----------------------------------------------|
| Clonar piloto a otro cluster (misma marca) | agents, tools, MCP, sandboxes, knowledge defs, LLMs | users; branding solo si se incluye `app_settings` |
| Replicar a otra marca / URL | todo menos `app_settings` (o settings sin branding) | branding, base URLs públicas, secretos si modo A |
| Backup periódico offsite | scope amplio + modo C + bucket externo | users, runtime, vectores |
| Compartir un grupo de tools | `tools` + `tool_groups` filtrados | resto |

**No es** dump de PostgreSQL ni backup de embeddings. Tras import de knowledge **defs**, el destino reindexa / re-sync según su `source_type`.

---

## 2. Decisiones cerradas (2026-08-26)

| # | Decisión | Valor |
|---|----------|--------|
| D1 | Contenido | Definiciones only — sin DB vector, chunks, documents texto, chat, usage, runs |
| D2 | Selectividad | Obligatoria: por tipo de recurso y por filtro (nombres/grupos/indicators) |
| D3 | Secretos | **A o C a elección del usuario en cada export** (ver §4) |
| D4 | Persistencia | Export guardado en platform bucket (`exports/…`) + descarga UI |
| D5 | Bucket externo | Sí, opcional (mirror post-export / schedule) |
| D6 | Schedule | Sí — cron de export con scope + destino + modo secretos |
| D7 | GitOps continuo | Fuera de alcance de este plan (ver `GITOPS_PLAN.md` Fase 2+) |
| D8 | Users / API keys | Fuera del bundle por defecto |
| D9 | Remap multi-entorno | **Wizard search-replace** en import (dry-run → mapa `old→new` → apply). Ver §8.1 |

---

## 3. Catálogo de recursos (scope)

### 3.1 Incluibles (checkbox en UI)

| Tipo scope | Identidad lógica | Notas |
|------------|------------------|-------|
| `app_settings` | singleton | Branding, rate limits, chunking… **peligroso** al clonar marcas distintas — UI lo marca y default OFF en “clone to other brand” |
| `llms` | `name` | Secret: `api_key` según modo A/C |
| `agents` | `indicator` | Refs a llm/tools/knowledge por nombre lógico |
| `tools` | `name` | Excluir `gm_*` / platform bootstrapping |
| `tool_groups` | `name` / `slug` | Excluir system groups (`ungrouped`, `gratia-platform-*`) salvo toggle explícito |
| `mcp_servers` | `name` | |
| `sandboxes` | `name` | + `sandbox_commands` |
| `knowledge` | ver §7 (gap unique) | **Solo fila config** — sin chunks/embeddings/docs |
| `datasources` | ver §7 | `config` con secretos → A/C |
| `data_retrievers` | name (+ parent) | Cron expression sí; no historial de sync |
| `data_agents` | `indicator` | |
| `data_products` / `glossary` | name/slug | Opcional (gold catalog) |

### 3.2 Siempre excluidos

`knowledge_chunks`, `chunk_embeddings`, `knowledge_documents` (contenido), `knowledge_graph_*`, `discovery_*`, `chat_*`, `usage_log`, `agent_runs`, `background_jobs`, `audit_events` (histórico; sí se emite evento del propio import/export), `users`, `api_keys`, `llm_providers` / Bifrost ConfigStore, `bifrost_sync_state`.

### 3.3 Selectores UI / API

```json
{
  "include": ["agents", "tools", "tool_groups", "mcp_servers", "sandboxes", "knowledge"],
  "exclude": ["llms", "app_settings"],
  "filters": {
    "tool_groups": ["customer-support"],
    "agents": ["helpdesk", "supervisor"],
    "tools": []
  },
  "include_dependencies": true
}
```

- `include` / `exclude`: tipos. Si ambos vacíos → error; “export all defs” = todos los tipos de §3.1 excepto defaults sensible (`app_settings` preguntar).
- `filters`: si una key está presente y no vacía, solo esos logical IDs; si ausente → todos del tipo.
- `include_dependencies`: al exportar agents, arrastra LLMs/tools/knowledge/MCP referenciados aunque el tipo no esté en `include` (default **true**; UI toggle).

Presets de scope en UI (atajos):

1. **Full config (no branding)** — todo §3.1 excepto `app_settings`.
2. **Agents + stack** — agents + deps.
3. **Tools pack** — tools + tool_groups (+ MCP/sandboxes referenciados).
4. **Custom** — árbol de checkboxes.

---

## 4. Secretos — modos A y C

El export **siempre** elige un modo. No hay “plaintext en claro”.

### Modo A — Omitir (+ merge en import)

- Campos secretos **omitidos** o marcados `has_secret: true` sin valor.
- Import: **MergeSecrets** (mismo patrón que datasources/LLM PUT vacío): si el destino ya tiene secreto, se conserva; si no, el recurso queda sin key hasta que el admin la rellene.
- Ideal para: mismo operador, destino ya tiene keys en DB/env; o clone donde las keys se reconfiguran a mano / otro vault.

### Modo C — Bundle cifrado (passphrase)

- Interior: mismo layout YAML que A, **pero con secretos en claro dentro del payload cifrado**.
- Empaquetado: `.tar.gz` → cifrado autenticado (AES-256-GCM o age) → fichero `.gratia-bundle` / `.tar.gz.enc`.
- Passphrase pedida en UI al export y al import (nunca logueada; no persistir en `config_exports` ni en schedule args en claro — ver §4.1).
- Ideal para: replicar entorno completo a otra URL/marca llevando LLM keys, tokens de connectors, etc., vía fichero o bucket privado.

### 4.1 Schedule + modo C

- Schedule puede usar **modo A** sin fricción.
- Schedule con **modo C** requiere secreto de cifrado en **secret store del servidor** (env / K8s Secret / referencia `GRATIA_EXPORT_PASSPHRASE`), no passphrase tecleada en cada tick. Documentar claramente: “scheduled encrypted export uses server-side key”.
- Alternativa: schedule solo A + mirror; C solo on-demand. **Recomendación de implementación:** permitir C en schedule solo si hay `export_encryption_key` configurada en settings/secret.

### 4.2 Linter anti-fuga

En modo A: fallar el export si algún YAML serializado contiene patrones obvios de key (`sk-`, `Bearer `, PEM privados) tras redaction — bug de redactor.

En modo C: el artefacto en bucket debe ser solo el blob cifrado; listados/metadata no incluyen plaintext.

Alineado con [`PLAN_ENCRYPTION_AT_REST.md`](PLAN_ENCRYPTION_AT_REST.md) §9.4.

### 4.3 Modo B (env refs) — no MVP

`${OPENROUTER_API_KEY}` queda como idea GitOps / seed; **no** es opción de UI en este plan. Se puede reintroducir después si hace falta CI/GitOps sin passphrase.

---

## 5. Formato del bundle

```
gratia-bundle-v1/
├── manifest.yaml
├── meta.yaml                 # exported_at, gratia_version, scope, secrets_mode: omit|encrypted_payload
├── app_settings.yaml         # si incluido
├── llms/
├── agents/
├── tools/
├── tool_groups/
├── mcp_servers/
├── sandboxes/
├── knowledge/                # defs only
├── datasources/
├── data_retrievers/
├── data_agents/
└── catalog/                  # data_products, glossary (opcional)
```

- Componentes: YAML (diff-friendly). Empaque: `.tar.gz`.
- Modo C: cifrar el `.tar.gz` completo (no fichero a fichero).
- Identidad: logical ID, nunca UUID de DB.
- `schema_version` en manifest; validar compatibilidad semver al import.
- Precedente a promover: `fixtures/seed/dev-baseline.json` + `presets/*/manifest.yaml` → mismo contrato conceptual.

---

## 6. API, jobs, storage, UI

### 6.1 API (admin)

| Endpoint | Descripción |
|----------|-------------|
| `POST /api/v1/admin/config-exports` | Crea export (scope, secrets_mode, destinations). Async → job |
| `GET /api/v1/admin/config-exports` | Historial |
| `GET /api/v1/admin/config-exports/{id}` | Metadata + estado |
| `GET /api/v1/admin/config-exports/{id}/download` | Stream del artefacto (pide passphrase header si C y blob cifrado at-rest con key distinta — ver impl) |
| `POST /api/v1/admin/config-imports` | Upload o `s3_key`; `dry_run`, `strategy=merge` |
| `GET/POST/PATCH/DELETE …/config-export-schedules` | Cron + scope + destinos + secrets_mode |

Auth: `role=admin` only.

### 6.2 Destinos

1. **Platform storage** — siempre: `exports/{export_id}/bundle.tar.gz` (+ `.enc` si C).
2. **Download** — UI / CLI.
3. **External bucket** — opcional: credenciales vía datasource S3 existente o settings dedicados (`export_mirror_*`).

### 6.3 Job

- Kind: `ExportConfigJob` (+ opcional `ImportConfigJob` para imports grandes).
- Scheduler: ticker como knowledge sync; lee `config_export_schedules` due; enqueue sin apilar pending.
- Política: fila en `background_job_kind_policy`.

### 6.4 UI

Ruta: `/v2/manage/import-export` (Manage).

Pantallas:

1. **Export** — presets de scope + árbol + `include_dependencies` + radio **Secrets: Omit (A) | Encrypted (C)** + passphrase si C + destinos (download / mirror).
2. **History** — lista exports, download, re-mirror.
3. **Import** — upload, dry-run plan (create/update/skip), confirm con `sofiaConfirm`, apply.
4. **Schedules** — cron UI, scope guardado, modo A o C (C requiere key de servidor).

Confirmaciones destructivas / apply: `window.sofiaConfirm` (no `window.confirm`).

### 6.5 CLI (fase cercana)

```
gratiamesh config export --scope=... --secrets=omit|encrypted --out=./bundle.tgz
gratiamesh config import --in=./bundle.tgz --dry-run
```

---

## 7. Huecos de schema (bloqueantes / pre-import)

| Gap | Impacto | Mitigación propuesta |
|-----|---------|----------------------|
| `knowledge.name` no UNIQUE | Import no puede resolver “el” knowledge | Migración: unique parcial o `slug` UNIQUE; export emitir `slug` |
| `datasources.name` no UNIQUE | Igual | Idem |
| Sin columna `locked` | Import puede pisar tuneos locales | Opcional post-MVP; dry-run + confirm basta al inicio |
| `bundle_imports` nombre en GitOps | Migración 00030 ya es `data_agents` | Tablas nuevas: `config_exports`, `config_imports`, `config_export_schedules` |

---

## 8. Import — comportamiento multi-entorno

Objetivo: **mismo catálogo de agentes/tools en otra URL/marca**.

| Recurso | Al importar en destino distinto |
|---------|----------------------------------|
| agents / tools / groups / MCP / sandboxes | upsert por logical id |
| llms | upsert; secretos según A (merge) o C (aplicar del payload) |
| knowledge defs | upsert config; **no** copiar corpus — admin lanza sync/reindex en destino |
| datasources | upsert; secretos A/C; hosts/URLs pasan por remap (§8.1) |
| `app_settings` | Solo si el scope lo incluye. **Preset “other brand” lo excluye.** Branding/avatar no se pisan por accidente |
| sandbox `internal_base_url` / k8s names | Campos **destino-local**: detectados en dry-run y remapeables (§8.1) |

`strategy=replace` + prune: **fuera del MVP** (riesgo alto entre marcas).

### 8.1 Wizard search-replace (D9 — cerrado)

Antes del apply, el import siempre puede devolver un **plan** (`dry_run`) que además lista **valores candidatos a remap**:

- URLs / hosts en `datasources.config`, knowledge `*_inline_config`, `mcp_servers.url`, sandbox `config` / `internal_base_url` / nombres k8s.
- Strings que parecen URL (`https?://`, host:port) o keys conocidas (`host`, `base_url`, `endpoint`, `url`, `k8s_name`, …).

Flujo UI:

1. Upload (o S3) + decrypt si modo C.
2. **Dry-run** → plan create/update/skip + tabla **Detected values**.
3. Admin rellena mapa `replacements: [{ from, to }]` (también API).
4. Segundo dry-run opcional con replacements aplicados (preview).
5. Apply: se aplica el bundle **después** de sustituir en memoria (no se muta el fichero original en storage).

API sketch:

```json
POST /api/v1/admin/config-imports
{
  "dry_run": true,
  "secrets_mode": "encrypted",
  "replacements": [
    { "from": "https://gratiamesh.dev.example", "to": "https://gratiamesh.acme.com" },
    { "from": "gratiamesh-mcp-poc", "to": "acme-mcp-prod" }
  ]
}
```

Reglas:

- Replace **literal** de substring (orden: longest `from` first) sobre strings JSON/YAML ya parseados; no regex en MVP.
- Scope del replace: solo campos string (y valores string dentro de JSONB), no keys de objeto.
- Secretos en modo C: el replace corre **después** de decrypt, **antes** de persistir; no loguear valores post-replace si parecen secretos.
- Si un `from` no aparece → warning, no error.
- Persistencia del mapa: opcional guardar “remap profiles” por destino más adelante; **fuera del MVP** (el admin pega el mapa cada vez o lo tiene en notas).

---

## 9. Fases de implementación

> Sin estimaciones temporales. Dimensiones según `AGENTS.md` §14.

| Fase | Entrega | Complejidad / ~LOC / riesgo | Verificación |
|------|---------|------------------------------|--------------|
| **A** | `internal/configbundle` + export builder + redaction A + golden | `L` / ~800 / medio | roundtrip sha; sin secretos en modo A |
| **B** | Cifrado C (passphrase) + tests | `M` / ~250 / alto (crypto) | decrypt roundtrip; A/C mutually exclusive paths |
| **C** | API exports + S3 `exports/` + download | `M` / ~400 / bajo | curl admin + objeto en prefix |
| **D** | Import dry-run + merge apply | `L` / ~600 / alto | idempotencia; A merge secrets; C apply secrets |
| **E** | UI Manage import-export | `M` / ~500 FE / bajo | E2E export download + import dry-run |
| **F** | Schedules + mirror bucket externo | `M` / ~350 / medio | job periódico; objeto mirror |
| **G** | CLI `config export\|import` | `S` / ~200 / bajo | smoke CLI |
| **H** | Unique/slug knowledge+datasources | `S`–`M` / migración / medio | import por slug estable |

Orden recomendado: **A → B → C → D → E → F → G**; **H** en paralelo o antes de D si el import se bloquea.

---

## 10. Tests críticos

1. Modo A: ningún secreto en bytes del `.tar.gz`.
2. Modo C: sin passphrase no se lee; con passphrase roundtrip igual que interior A+secrets.
3. Scope “todo menos llms” no incluye carpeta `llms/`; deps no arrastran llms si `include_dependencies=false`.
4. Tools pack: solo group filtrado + tools miembros.
5. Dry-run no muta DB.
6. Import A dos veces → segunda todo skip.
7. Import C aplica api_keys; re-import A no las borra (merge).
8. `app_settings` excluido → branding destino intacto.
9. Non-admin → 403.
10. Bundle no contiene chunks/embeddings (assert negativo).
11. Schedule encola un solo pending por schedule_id.
12. Remap: dry-run lista hosts; apply con `replacements` cambia `mcp.url` / datasource host; sin mapa, valores origen se importan tal cual (warning).

---

## 11. Relación con otros docs

| Doc | Relación |
|-----|----------|
| [`GITOPS_PLAN.md`](GITOPS_PLAN.md) | Mismo bundle conceptual; este plan **sustituye** la priorización (UI+bucket+cron primero; git después). Secrets GitOps “solo env refs” → **obsoleto para MVP** (A\|C). |
| [`PLAN_ENCRYPTION_AT_REST.md`](PLAN_ENCRYPTION_AT_REST.md) | C reutiliza principios AES-GCM/passphrase; no requiere cifrado columnar previo. |
| [`FEDERATION_PLAN.md`](FEDERATION_PLAN.md) | Bundle = mecanismo hub→spoke; este MVP es el prerequisito. |
| Seed / `gratiamesh apply` | Precedentes operativos; el bundle formal los absorbe. |

---

## 12. Decisiones abiertas (siguientes)

1. ~~Remap URLs/hosts~~ → **D9: wizard search-replace** (§8.1).
2. ¿Passphrase C solo en memoria (header) o también unlock session corto para download del historial cifrado?
3. ¿Mirror externo = credenciales nuevas en settings o reutilizar `datasources` kind S3?
4. ¿Incluir `data_products`/`glossary` en MVP o fase posterior?

---

## Changelog

- **2026-08-26** — Plan inicial: multi-entorno/marca; secretos **A u C**; scope selectivo; UI + S3 + schedule; GitOps diferido.
- **2026-08-26** — D9: remap multi-entorno = wizard search-replace en import (dry-run → mapa → apply).
