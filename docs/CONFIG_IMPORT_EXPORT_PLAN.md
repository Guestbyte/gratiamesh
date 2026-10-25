# CONFIG_IMPORT_EXPORT_PLAN.md — Snapshot de configuración entre entornos

> **Estado:** MVP **cerrado** — épicas A–H + F–G implementadas (export/import, UI, schedules, mirror, CLI, slug).
> **Fuera de alcance (no se ejecutará):** modo B env-refs; perfiles de remap persistidos; catálogo gold; GitOps continuo.
> **Fecha:** 2026-08-26 (actualizado 2026-08-28).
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
| D10 | Passphrase modo C (interactivo) | **Solo en memoria** — cada export/download/import pide passphrase; sin session unlock ni key de servidor para historial. Ver §4.4 |
| D11 | Mirror bucket externo | **Reutilizar datasource S3/MinIO** existente + prefix destino. Sin `export_mirror_*` en settings. Ver §6.2 |
| D12 | Gold catalog | **Fuera del MVP** — `data_products` / `glossary` en fase posterior. Ver §3.1 |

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
| ~~`data_products` / `glossary`~~ | — | **Post-MVP (D12)** — gold catalog; agents pueden exportar `data_product_ids` / `glossary_ids` como refs huérfanas con warning |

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
- Passphrase pedida en UI al export y al import (nunca logueada; no persistir en `config_exports` — ver §4.1 schedule y §4.4 unlock).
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

### 4.4 Unlock passphrase modo C — interactivo (D10 — cerrado)

Flujos **on-demand** (export manual, download desde historial, import upload/S3):

- Passphrase **solo en memoria**: form/header en cada operación (`X-Gratia-Export-Passphrase` o body en POST).
- **No** session unlock (cookie/server session).
- **No** key de servidor para descifrar historial ni downloads — el blob en S3/bucket permanece cifrado; sin passphrase correcta → 401/403.
- Tras la respuesta HTTP, descartar passphrase del request; no cachear en Redis/sesión/logs/audit payload.

UI:

- Export C: modal passphrase al crear.
- History → Download: modal passphrase cada vez.
- Import C: passphrase antes de dry-run y apply (misma sesión de wizard; re-pedir si el usuario recarga la página).

CLI: flag `--passphrase` o prompt TTY (no guardar en perfil YAML).

**Separado de §4.1 (schedule):** export programado con modo C sigue usando `export_encryption_key` / `GRATIA_EXPORT_PASSPHRASE` en secret store del servidor — el operador conoce esa key por runbook, no por UI unlock persistente.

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
└── catalog/                  # reservado — data_products, glossary (post-MVP, D12)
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
| `GET /api/v1/admin/config-exports/{id}/download` | Stream del artefacto cifrado tal cual; **modo C requiere passphrase en cada request** (§4.4) |
| `POST /api/v1/admin/config-imports` | Upload o `s3_key`; `dry_run`, `strategy=merge\|fail_on_conflict`; header opcional `If-Unmodified-Since` |
| `GET/POST/PATCH/DELETE …/config-export-schedules` | Cron + scope + destinos + secrets_mode |

Auth: `role=admin` only.

### 6.2 Destinos

1. **Platform storage** — siempre: `exports/{export_id}/bundle.tar.gz` (+ `.enc` si C).
2. **Download** — UI / CLI.
3. **External mirror (opcional, D11)** — `Put` del mismo artefacto a un bucket referenciado por **datasource** `kind` ∈ `{s3, minio}`:

```json
{
  "destinations": {
    "mirror": {
      "datasource_name": "backup-offsite",
      "prefix": "gratiamesh/exports/",
      "object_name": "{export_id}/bundle.tar.gz.enc"
    }
  }
}
```

- Credenciales: las del datasource (`MergeSecrets` / redaction ya existentes). **No** bloque `export_mirror_*` en `app_settings`.
- UI: dropdown de datasources S3/MinIO habilitados + prefix (default `gratiamesh/exports/`).
- Schedule: mismo `mirror` en la fila `config_export_schedules`.
- Re-mirror desde historial: reusa `datasource_name` + prefix guardados en metadata del export (o el admin elige otro datasource al reintentar).
- Fallo mirror: export en platform storage sigue **completed**; mirror status `failed` + error en metadata (no rollback del export local).

### 6.3 Job

- Kind: `ExportConfigJob` (+ opcional `ImportConfigJob` para imports grandes).
- Scheduler: ticker como knowledge sync; lee `config_export_schedules` due; enqueue sin apilar pending.
- Política: fila en `background_job_kind_policy`.

### 6.4 UI

Ruta: `/admin/manage/import-export` (Manage).

Pantallas:

1. **Export** — presets de scope + árbol + `include_dependencies` + radio **Secrets: Omit (A) | Encrypted (C)** + passphrase si C + destinos (download / mirror vía datasource S3).
2. **History** — lista exports; download con modal passphrase si C; re-mirror.
3. **Import** — upload, dry-run plan (create/update/skip), confirm con `gmConfirm`, apply.
4. **Schedules** — cron UI, scope guardado, modo A o C (C requiere key de servidor), mirror datasource opcional.

Confirmaciones destructivas / apply: `window.gmConfirm` (no `window.confirm`).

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

## 9. Plan de implementación (funcional + complejidad)

> Sin estimaciones temporales. Dimensiones según `AGENTS.md` §14.
> **Orden:** H (schema) en paralelo con A; luego **A → B → C → D → E → F → G**.

### 9.1 Mapa de dependencias

```mermaid
flowchart LR
  H[Schema slug unique] --> D
  A[Bundle + export builder] --> B[Crypto modo C]
  A --> C[API export + S3]
  B --> C
  C --> E[UI export/history]
  A --> D[Import plan + apply]
  B --> D
  D --> E
  C --> F[Schedule + mirror]
  E --> G[CLI]
```

### 9.2 Capacidades funcionales (MVP)

Cada fila = lo que el **admin** puede hacer cuando la épica está cerrada.

| # | Capacidad funcional | Épica | Complejidad | ~LOC | Riesgo | Superficie | Depende de |
|---|---------------------|-------|-------------|------|--------|------------|------------|
| F1 | Elegir qué exportar (tipos, filtros, deps, presets) | Scope engine | M | ~200 | medio | `configbundle/scope` | — |
| F2 | Exportar defs a bundle YAML/tar.gz (modo A) | Export builder | L | ~600 | medio | `configbundle`, queries | F1 |
| F3 | Exportar con secretos cifrados (modo C) | Crypto envelope | M | ~250 | alto | `configbundle/crypto` | F2 |
| F4 | Ver historial de exports y descargar artefacto | API + storage | M | ~350 | bajo | handlers, migrations, `storage/` | F2, F3 |
| F5 | Programar export recurrente | Schedules + job | M | ~300 | medio | jobs, SQL, ticker | F4 |
| F6 | Enviar copia a bucket externo (datasource S3) | Mirror | S–M | ~150 | medio | job worker, datasource client | F4 |
| F7 | Subir bundle e importar con dry-run (plan) | Import planner | L | ~400 | alto | `configbundle/import` | F2, H |
| F8 | Remapear URLs/hosts antes de apply | Remap wizard | M | ~200 | medio | import + UI step | F7 |
| F9 | Aplicar import (merge, secretos A/C) | Import applier | L | ~350 | alto | handlers, tx por recurso | F7, F8 |
| F10 | UI Manage: export / import / history / schedules | Admin UI | M | ~500 | bajo | `admin/manage/import-export.astro`, E2E | F4–F9 |
| F11 | CLI `config export` / `import` | CLI | S | ~200 | bajo | `gratiamesh-cli` | F4, F7 |
| F12 | Identidad estable knowledge/datasource | Schema | S–M | ~80 + SQL | medio | migrations, export/import | — |

### 9.3 Desglose por épica

#### Épica A — Bundle core + export (F1, F2)

**Funcional:** admin (vía API/CLI) obtiene un `.tar.gz` con solo los recursos del scope, sin secretos en claro (modo A).

| Tarea | Qué hace | Cx / LOC |
|-------|----------|----------|
| A1 | Tipos `Bundle`, `Manifest`, defs por recurso (`AgentDef`, …) | S / ~120 |
| A2 | **Scope engine**: parse `include`/`exclude`/`filters`/`include_dependencies`; resolver deps (agent → llm, tools, knowledge, MCP) | M / ~180 |
| A3 | **Serializers** por tabla: read DB → YAML; refs UUID → logical name | L / ~350 |
| A4 | **Redaction A**: reutilizar patrones LLM/datasource/knowledge; linter anti-fuga | M / ~120 |
| A5 | Empaquetado tar.gz + `manifest.yaml` + `meta.yaml` (sha256, scope, secrets_mode) | S / ~80 |
| A6 | Golden tests: seed roundtrip, scope “todo menos llms”, tools pack | M / ~150 |

**Épica A —** `L` / ~800 LOC backend / riesgo **medio** / `internal/configbundle/` + tests / `make test` + golden files.

---

#### Épica B — Modo C cifrado (F3)

**Funcional:** mismo bundle que A pero interior con secretos; exterior AES-256-GCM (o age) con passphrase; blob opaco en storage.

| Tarea | Qué hace | Cx / LOC |
|-------|----------|----------|
| B1 | `EncryptBundle(tarGz, passphrase)` / `DecryptBundle` | M / ~120 |
| B2 | Integrar en export pipeline; extensión `.tar.gz.enc` | S / ~40 |
| B3 | Tests: wrong passphrase, tamper, roundtrip con api_keys dentro | M / ~90 |

**Épica B —** `M` / ~250 / riesgo **alto** (crypto) / `configbundle/crypto` / tests unit + §10.2.

---

#### Épica C — API export + persistencia (F4)

**Funcional:** admin crea export async; ve estado; descarga; artefacto en `exports/{id}/` del bucket platform.

| Tarea | Qué hace | Cx / LOC |
|-------|----------|----------|
| C1 | Migración: `config_exports` (id, scope JSON, secrets_mode, status, s3_key, mirror_meta, actor, timestamps) | S / SQL |
| C2 | `POST/GET …/config-exports`; enqueue `ExportConfigJob` | M / ~120 |
| C3 | Worker: scope → builder → Put S3 → update row | M / ~150 |
| C4 | `GET …/download` — stream blob; modo C sin descifrar en servidor (D10) | S / ~60 |
| C5 | Audit event `config_export.completed` | S / ~30 |

**Épica C —** `M` / ~400 / riesgo **bajo** / handlers, jobs, migrations / curl + objeto en prefix.

---

#### Épica D — Import plan + apply (F7, F8, F9)

**Funcional:** admin sube bundle → dry-run con plan → remap URLs → apply merge; replica entorno en otra instancia.

| Tarea | Qué hace | Cx / LOC |
|-------|----------|----------|
| D1 | Parse bundle; validar schema + semver | M / ~100 |
| D2 | **Planner**: diff DB vs bundle → create/update/skip; detect remap candidates | L / ~250 |
| D3 | **Replacements**: apply literal substring map post-decrypt | M / ~120 |
| D4 | **Applier** por tipo: upsert sqlc; refs name→UUID; MergeSecrets (A) / apply secrets (C) | L / ~350 |
| D5 | Orden de apply: llms → knowledge → datasources → tools/groups → MCP → sandboxes → agents → app_settings | M / ~80 |
| D6 | `POST …/config-imports`; tabla `config_imports`; audit | M / ~100 |
| D7 | Warnings: gold refs huérfanas (D12), sandbox k8s names | S / ~40 |

**Épica D —** `L` / ~600 / riesgo **alto** / `configbundle/import`, handlers / §10.5–7, idempotencia.

---

#### Épica E — UI Manage (F10)

**Funcional:** pantalla única para export selectivo, historial, import wizard (dry-run → remap → confirm), schedules.

| Tarea | Qué hace | Cx / LOC |
|-------|----------|----------|
| E1 | Página `/admin/manage/import-export.astro` + nav Manage | S / ~40 |
| E2 | **Export form**: presets scope, árbol tipos, A/C, passphrase modal, mirror datasource | M / ~220 |
| E3 | **History**: tabla exports, download + passphrase modal, re-mirror | M / ~120 |
| E4 | **Import wizard**: upload → dry-run table → remap grid → preview → `gmConfirm` apply | L / ~200 |
| E5 | E2E Playwright: export A, download; import dry-run | M / ~120 |

**Épica E —** `M` / ~500 FE / riesgo **bajo** / `gratia-frontend` / `make test-e2e-targeted`.

---

#### Épica F — Schedule + mirror (F5, F6)

**Funcional:** export automático cada cron; copia opcional a datasource S3; fallo mirror no invalida export local.

| Tarea | Qué hace | Cx / LOC |
|-------|----------|----------|
| F1 | Migración `config_export_schedules` + cron next_run | S / SQL |
| F2 | Ticker + enqueue deduplicado (patrón ReconcileBifrost) | M / ~100 |
| F3 | Mirror Put vía credenciales datasource + prefix (D11) | M / ~120 |
| F4 | Schedule C: `GRATIA_EXPORT_PASSPHRASE` / settings key (§4.1) | S / ~50 |
| F5 | UI schedules CRUD | M / ~80 |

**Épica F —** `M` / ~350 / riesgo **medio** / jobs, handlers, UI / §10.11, 13.

---

#### Épica G — CLI (F11)

**Funcional:** operador scriptea export/import sin UI.

| Tarea | Qué hace | Cx / LOC |
|-------|----------|----------|
| G1 | `gratiamesh config export --scope-file … --secrets omit\|encrypted` | M / ~120 |
| G2 | `gratiamesh config import --dry-run --replacements-file …` | M / ~80 |

**Épica G —** `S` / ~200 / riesgo **bajo** / `gratiamesh-cli` / smoke manual.

---

#### Épica H — Schema identity (F12)

**Funcional:** knowledge y datasources importables de forma determinista entre clusters.

| Tarea | Qué hace | Cx / LOC |
|-------|----------|----------|
| H1 | Migración: `slug` UNIQUE en `knowledge` y `datasources` (backfill desde name) | M / SQL |
| H2 | Export/import usa `slug`; UI muestra slug | S / ~40 |

**Épica H —** `S`–`M` / ~80 + migración / riesgo **medio** / migrations, bundle / import estable.

---

### 9.4 Resumen por fase (referencia rápida)

| Fase | Épicas | Entrega | Cx / ~LOC / riesgo | Verificación |
|------|--------|---------|-------------------|--------------|
| **A** | A | Bundle + export A + scope | L / ~800 / medio | golden; sin secretos en tar |
| **B** | B | Cifrado C | M / ~250 / alto | decrypt roundtrip |
| **C** | C | API + S3 + download | M / ~400 / bajo | curl admin |
| **D** | D (+ H) | Import dry-run + apply + remap | L / ~600 / alto | idempotencia; merge C→A |
| **E** | E | UI Manage | M / ~500 FE / bajo | E2E |
| **F** | F | Schedule + mirror | M / ~350 / medio | job + mirror fail isolated |
| **G** | G | CLI | S / ~200 / bajo | smoke CLI |
| **H** | H | slug unique | S–M / ~80 / medio | import cross-env |

**Total MVP (orden de magnitud):** ~2.8k LOC backend + ~500 FE + 3 migraciones SQL.

### 9.5 Hitos funcionales (demo al usuario)

| Hito | Capacidades | Épicas |
|------|-------------|--------|
| **H1 — Export manual** | F1, F2, F4 (sync pequeño) | A + C (sin job async al inicio) |
| **H2 — Clone seguro** | F3, F7 (dry-run only) | B + D parcial |
| **H3 — Clone completo** | F8, F9 | D completo + H |
| **H4 — Operación admin** | F10 | E |
| **H5 — Backup automático** | F5, F6 | F |
| **H6 — Automatización** | F11 | G |

---

## 10. Tests críticos

1. Modo A: ningún secreto en bytes del `.tar.gz`.
2. Modo C: sin passphrase no se lee; con passphrase roundtrip igual que interior A+secrets; download historial re-pide passphrase (D10).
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
13. Mirror: export completed en platform aunque Put al datasource falle; re-mirror reintenta solo el mirror.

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

Todas cerradas para MVP:

1. ~~Remap URLs/hosts~~ → **D9: wizard search-replace** (§8.1).
2. ~~Passphrase C en historial~~ → **D10: solo en memoria** (§4.4).
3. ~~Mirror externo~~ → **D11: datasource S3/MinIO** (§6.2).
4. ~~Gold catalog~~ → **D12: fuera del MVP** (§3.1).

**Post-MVP (no planificado):** scope `catalog` (data_products, glossary, pii_registry); ~~perfiles de remap guardados~~; ~~modo B env-refs~~.

---

## Changelog

- **2026-08-26** — Plan inicial: multi-entorno/marca; secretos **A u C**; scope selectivo; UI + S3 + schedule; GitOps diferido.
- **2026-08-26** — D9: remap multi-entorno = wizard search-replace en import (dry-run → mapa → apply).
- **2026-08-27** — D10: passphrase modo C interactivo solo en memoria (sin session unlock; schedule C sigue con key de servidor §4.1).
- **2026-08-27** — D11: mirror bucket externo vía datasource S3/MinIO existente (sin settings dedicados).
- **2026-08-27** — D12: gold catalog (`data_products`, `glossary`) fuera del MVP.
- **2026-08-27** — §9: plan funcional por épicas (F1–F12), tareas, hitos H1–H6.
- **2026-08-27** — Épica A: `gratia-backend/internal/configbundle` (tipos, scope, redact A, pack tar.gz, Export from DB).
- **2026-08-27** — Épicas B+C: AES-GCM passphrase (`crypto.go`); `config_exports` + `ExportConfigJob`; admin API create/list/get/download.
- **2026-08-27** — Épica D: parse/plan/replace/apply; `config_imports` + `POST/GET …/config-imports` (dry-run + merge); tests parse/remap/secrets merge.
- **2026-08-27** — Épica H: `slug` UNIQUE en knowledge/datasources; export/import por slug (`00063`).
- **2026-08-27** — Épica E: UI `/admin/manage/import-export` (export/import/history) + E2E smoke.
- **2026-08-27** — Épica F: `config_export_schedules` (`00065`) + ticker; mirror S3/MinIO datasource + remirror; UI Schedules; `GRATIA_EXPORT_PASSPHRASE` para schedule C.
- **2026-08-27** — Épica G: CLI `gratiamesh config export|import` + docs/CLI.md. MVP import/export **cerrado** (A–H).
- **2026-08-28** — Épica H2 UI: slug visible/editable en `/admin/discover/knowledge` y `/admin/discover/datasources`; list API knowledge incluye `slug`.
- **2026-08-28** — MVP cerrado. Modo B y perfiles de remap marcados fuera de alcance.
