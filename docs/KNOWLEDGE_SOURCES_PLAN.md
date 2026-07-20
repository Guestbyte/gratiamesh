# Plan: Fuentes de Knowledge en GratiaMesh v2

> Última actualización: 2026-07-20 (§2.4 markdown memory eval; §3.1 microsoft365 SharePoint ✅)
> Relacionado: [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) (L3 Datos, L4 Conocimiento), [`LLM_PROVIDERS_PLAN.md`](LLM_PROVIDERS_PLAN.md) (patrón de plan por dominio)

Este documento define el **catálogo de fuentes de datos** para ingestión RAG, la **arquitectura de conectores**, el **roadmap por fases** y las **decisiones de producto** acordadas para GratiaMesh v2.

---

## 1. Principio arquitectónico

GratiaMesh indexa **contenido estable y trazable** en colecciones de knowledge. Las fuentes externas se conectan mediante dos capas:

```
┌─────────────────┐     ┌──────────────────┐     ┌─────────────────────┐
│  Datasource     │────▶│  Knowledge       │────▶│  Pipeline ingest    │
│  (credenciales) │     │  collection      │     │  Tika → chunk →     │
└─────────────────┘     │  source_type     │     │  embed → pgvector   │
                        └──────────────────┘     └─────────────────────┘
```

| Capa | Responsabilidad | Ejemplos |
|------|-----------------|----------|
| **Datasource** | Credenciales, probe, config reutilizable | Postgres, bucket S3, tenant M365 |
| **Knowledge collection** | Colección RAG + `source_type` + sync schedule | "Manuales HR", "Docs producto" |
| **Data retriever** (opcional) | Sync knowledge ↔ datasource con query/path | SQL incremental, carpeta Git |

**Contrato interno unificado** para todo conector (file-like o record-like):

```go
// Documento candidato a ingest — independiente del origen
type SyncDocument struct {
    SourceURI    string            // identificador estable (ej. s3://bucket/key, drive:fileId)
    ContentHash  string            // etag / sha256 / row version
    FileName     string
    ContentType  string
    Bytes        []byte            // o Text para record-like
    Metadata     map[string]any    // author, path, updated_at, acl_tags...
}
```

---

## 2. Dos familias de conectores

### 2.1 File-like (sync por objetos)

Listado remoto → comparación etag/mtime/hash → descarga → **Apache Tika** → chunk → embed.

| Fuente | `source_type` / `datasource.kind` | Sync incremental |
|--------|-----------------------------------|------------------|
| Upload manual | `files` | N/A (evento por upload) |
| S3 / MinIO / SeaweedFS | `s3` | ListObjects + ETag |
| Google Drive | `drive` | Drive API + modifiedTime |
| SharePoint / OneDrive | `microsoft365` | Graph API + delta tokens (MVP: SharePoint doc libraries ✅) |
| SMB / CIFS | `smb` | mtime + size |
| Git | `git` | commit SHA + path filter |
| Azure Blob / GCS | `s3` (compatible) o alias | ETag |
| SFTP/FTP | `sftp` (propuesto) | mtime |
| Web crawl | `web` (propuesto) | content-hash por URL |

**Implementación v2 existente:** `files`, `s3`, `drive` — workers River `worker_sync_s3`, `worker_sync_drive`, `worker_ingest_document`.

### 2.2 Record-like (sync por registros)

Query o API → filas/páginas → texto (sin Tika salvo HTML embebido) → chunk → embed.

| Fuente | Mecanismo | Notas |
|--------|-----------|-------|
| SQL | **Data retriever** `type=sql` | Query + columna(s) de texto; incremental por `updated_at` |
| Confluence | REST API Atlassian | Una página = un documento |
| Jira / ServiceNow / Zendesk | REST API | Ticket cerrado = documento |
| Slack / Teams | Export API / webhooks | Hilos + permisos por canal |
| Notion | Notion API | Bloques → markdown |
| RSS/Atom | Feed parser | Variante ligera de `web` |

**Regla:** SQL **no** es un `source_type` de colección como S3. Usar **data retriever** (`gratia.data_retrievers`, migración 00004).

Compatibilidad v1 (Python): `_RETRIEVER_DS_COMPAT = {"sql": {"sql"}, "file": {"git", "sharepoint", "sharepoint-graph", "drive", "s3", "smb"}}`.

### 2.3 Graph memory (relacional, sin pipeline Tika)

Memoria compartida entre agentes como **property graph en PostgreSQL** (`source_type=graph`). No usa `SyncDocument`, Tika ni chunks: nodos/aristas viven en tablas dedicadas; lectura vía tools del agente (`search_graph_nodes`, `traverse_graph`); escritura async vía `mutate_graph` + `GraphMutationJob`.

| Aspecto | Comportamiento |
|---------|----------------|
| Ingest | CRUD admin API + mutaciones async del agente |
| Embedding | Opcional (Fase 4); MVP sin vectores en nodos |
| Multi-agente | Misma colección en `agents.knowledge_ids` que documentos |

Plan detallado: [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md).

### 2.4 Knowledge tipo Wiki (`source_type=wiki`)

Colección **Wiki**: job LLM (**M2**) compila fuentes → `index.md` + `topics/*.md` en SeaweedFS. Agente **read-only**. Sin graph.

- Acordado 2026-07-20: nombre **Wiki** · M2 · RO · KPIs + browser RO · prompt compile + Tika · [`MARKDOWN_MEMORY_EVALUATION.md`](MARKDOWN_MEMORY_EVALUATION.md) §1.2–1.5.
- Estado: **no implementado**; listo para plan cuando se priorice.

---

## 3. Estado actual (v2)

### 3.1 Implementado

| Fuente | `source_type` | Backend | UI |
|--------|---------------|---------|-----|
| Upload manual | `files` | ✅ upload + ingest | ✅ |
| S3 | `s3` | ✅ sync + schedule | ✅ |
| Google Drive | `drive` | ✅ sync + schedule | ✅ |
| Git | `git` | ✅ clone + sync por commit SHA (`00018`, `worker_sync_git`) | ✅ probe + sync en `/knowledge` |
| Web crawl | `web` | ✅ BFS crawl + tombstone (`00019`, `worker_sync_web`) | ✅ probe + sync en `/knowledge` |
| RSS/Atom | `rss` | ✅ feed fetch + entry ingest (`00022`, `worker_sync_rss`) | ✅ probe + sync en `/knowledge` |
| **Graph memory** | `graph` | ✅ property graph PG + tools + async mutations (`00023`, `GraphMutationJob`) | ✅ CRUD nodos/aristas en `/knowledge` |
| **SharePoint (M365)** | `microsoft365` | ✅ Graph sync + probe + schedule (`00024`, `SyncKnowledgeMicrosoft365Job`) | ✅ wizard + sync en `/knowledge` |

Constraint DB actual (`migrations/00024_knowledge_microsoft365.sql` extiende `00023`):

```sql
CHECK (source_type IN ('files', 's3', 'drive', 'git', 'web', 'rss', 'graph', 'microsoft365'))
```

Campos graph en `gratia.knowledge`: `graph_write_enabled`, `graph_config` (JSONB). Tablas `knowledge_graph_nodes`, `knowledge_graph_edges`, `knowledge_graph_mutations`. Plan detallado: [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md).

Campos Git en `gratia.knowledge`: `git_connection_mode`, `git_inline_config`, `git_path_prefix`, `git_branch`, `git_last_commit_sha`. Datasource `kind=git` con probe en `POST /api/v1/knowledge/git-probe`.

### 3.2 Parcial / en curso

| Componente | Estado |
|------------|--------|
| Datasource probe SQL (Postgres) | ✅ |
| Datasource probe S3, Drive | ✅ |
| Data retrievers CRUD | ✅ schema + API |
| Data retriever sync SQL/file | ⏳ pendiente workers |
| MySQL probe | ❌ driver pendiente |

### 3.3 Paridad v1 (SofIA Python) — pendiente en v2

Tipos en `backend/domain/datasource_types.py`:

- `sql`, `sharepoint`, `sharepoint-graph`, `smb` — **pendientes**
- `git`, `drive`, `s3` — **implementados en v2**

---

## 4. Catálogo acordado (núcleo)

Fuentes validadas como **core del producto**:

| Fuente | Familia | Edición | Prioridad |
|--------|---------|---------|-----------|
| **Files** | file-like | Core OSS | ✅ hecho |
| **S3** | file-like | Core OSS | ✅ hecho |
| **Google Drive** | file-like | Core OSS | ✅ hecho |
| **SharePoint** | file-like | Core OSS | ✅ MVP (`microsoft365`, ver [`MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md`](MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md)) |
| **Git** | file-like | Core OSS | ✅ fase 2 (2026-05-30) |
| **SMB** | file-like | Core OSS | P0 — fase 2 |
| **SQL** | record-like | Core OSS | P0 — fase 2 (data retriever) |

---

## 5. Fuentes adicionales recomendadas

### 5.1 Fase 3 — alto ROI, esfuerzo moderado

| Fuente | Familia | Justificación |
|--------|---------|---------------|
| **Confluence** | record-like | Wiki enterprise; mucho conocimiento operativo |
| **Web crawl** (`web`) | file-like | Help centers, docs públicas, intranet estática |
| **Azure Blob / GCS** | file-like | Mismo patrón S3; clientes multi-cloud |
| **OneDrive** | file-like | Subconjunto M365; compartir auth Graph con SharePoint |
| **SFTP/FTP** | file-like | Intercambio B2B legacy |

### 5.2 Fase 4 — Enterprise / demand-driven

| Fuente | Familia | Justificación |
|--------|---------|---------------|
| **Slack / Teams** | record-like | Decisiones y runbooks en chat |
| **Jira / ServiceNow / Zendesk** | record-like | Tickets resueltos = knowledge operativo |
| **Notion** | record-like | Popular en scale-ups |
| **Box / Dropbox** | file-like | Alternativas a Drive |
| **IMAP / Exchange** | record-like | Archivo email — **alto riesgo PII** |
| **RSS/Atom** | record-like | Changelogs, boletines |
| **Salesforce** | record-like | CRM notes, knowledge articles |
| **REST/GraphQL genérico** | record-like | Enterprise upsell; conector configurable |

---

## 6. Web crawl (`web`) — diseño detallado

**Sí como fuente acotada e indexada en RAG. No como búsqueda web en tiempo real.**

| Aspecto | Decisión |
|---------|----------|
| Alcance | URLs seed + sitemap opcional + crawl BFS por profundidad |
| Seguridad | Allowlist de dominios, anti-SSRF, rate limit, `robots.txt` |
| Extracción | HTML → bytes en SeaweedFS → **Tika** (ya soporta `.html`/`.htm`) |
| Sync | Re-crawl programado; **content-hash SHA-256** por URL; tombstone si URL desaparece |
| Auth | **MVP: solo público** (`auth: none`). Basic/bearer/cookies → fase 2 |
| SPA / JS | **MVP: no headless**. Solo HTML estático + enlaces `<a href>`. Playwright → fase 3 |

**No confundir con:** búsqueda web en vivo (Tavily, Serper, Bing) → **tool del agente**, no knowledge indexado.

### 6.1 Encaje en la arquitectura v2

Reutiliza el patrón file-like ya probado en S3 / Drive / Git:

```mermaid
flowchart LR
  UI["/knowledge UI"] --> API["POST sync-web / web-probe"]
  API --> Job["SyncKnowledgeWebJob"]
  Job --> Crawl["webcrawl: discover URLs"]
  Crawl --> Enq["IngestKnowledgeDocumentJob"]
  Enq --> Tika["Tika extract"]
  Tika --> Embed["embed + pgvector"]
  Job --> Tomb["tombstone URLs missing"]
```

| Pieza existente | Uso en web |
|-----------------|------------|
| `background_jobs` + fases `list → tombstone → finalize` | Igual que `s3sync_run.go` / `gitsync_run.go` |
| `IngestKnowledgeDocumentJob` | Un job por URL nueva o con hash cambiado |
| `source_uri` en `knowledge_documents` | Identificador estable por página |
| `sync_schedule` + `next_sync_at` | Cron nocturno (mismo campo que S3/Drive/Git) |
| `appsettings` límites S3 sync | Reutilizar `MaxEnqueue`, `EnqueueBatch`, `MaxPending` (renombrar genérico después si hace falta) |
| `index_run` / `degraded` | Mismo ciclo de indexación |

**Nuevos artefactos (estimación):**

```
migrations/00019_knowledge_web.sql
internal/knowledgesvc/webconfig.go      # parse + validate JSON
internal/knowledgesvc/webconnection.go  # inline vs datasource (fase 2 auth)
internal/knowledgesvc/webcrawl.go       # fetch + parse links + robots
internal/knowledgesvc/webcrawl_run.go   # fases sync (copia s3sync_run)
internal/knowledgesvc/webprobe.go       # probe: 1 URL + conteo enlaces
internal/jobs/worker_sync_web.go
internal/jobs/schedule_web.go
internal/datasources/web_probe.go       # opcional si auth en datasource
handlers: sync-web, web-probe en knowledge_collections.go
UI: bloque web en knowledge.astro + datasources (si datasource reutilizable)
```

### 6.2 Modelo de datos (migración 00019)

```sql
-- source_type
CHECK (source_type IN ('files', 's3', 'drive', 'git', 'web'))

ALTER TABLE gratia.knowledge
  ADD COLUMN web_inline_config JSONB,
  ADD COLUMN web_last_crawl_at TIMESTAMPTZ,
  ADD COLUMN web_page_count INT NOT NULL DEFAULT 0;
```

**`web_inline_config` (JSONB en colección):**

```json
{
  "seed_urls": ["https://docs.example.com/getting-started"],
  "sitemap_url": "https://docs.example.com/sitemap.xml",
  "allowed_domains": ["docs.example.com", "www.docs.example.com"],
  "max_depth": 2,
  "max_pages": 500,
  "respect_robots": true,
  "include_patterns": ["/docs/", "\\.(html|htm)$"],
  "exclude_patterns": ["/login", "/admin", "\\?print="],
  "user_agent": "GratiaMesh-Crawler/2.0 (+https://gratia.dev/bot)",
  "rate_limit_rps": 1.0,
  "follow_subdomains": false,
  "auth": "none"
}
```

| Campo | Default | Notas |
|-------|---------|-------|
| `seed_urls` | obligatorio ≥1 | Punto de entrada del BFS |
| `sitemap_url` | opcional | Precarga cola antes del BFS (sitemap.xml estándar) |
| `allowed_domains` | derivado de seeds si vacío | **Hard allowlist** — rechazar cualquier host no listado |
| `max_depth` | 2 | Profundidad desde seeds (0 = solo seeds) |
| `max_pages` | 500 | Tope por sync; alineado con `MaxEnqueue` |
| `respect_robots` | true | Consultar `robots.txt` por host |
| `include_patterns` | opcional | Regex sobre path; si vacío → todo HTML en dominio |
| `exclude_patterns` | opcional | Prioridad sobre include |
| `rate_limit_rps` | 1 | Pausa entre GETs al mismo host |
| `auth` | `none` | Fase 2: `basic`, `bearer` en datasource |

**Datasource `kind=web` (opcional fase 2):** credenciales + headers compartidos entre colecciones (mismo patrón `git_connection_mode`).

### 6.3 Identidad de documentos

```text
source_uri = "web:" + canonical_url
```

Ejemplo: `web:https://docs.example.com/guide/install`

- **Canonicalización:** scheme `https`, host lowercase, sin fragment `#`, query ordenada opcional, trailing slash consistente.
- **file_name:** último segmento de path o `index.html` si termina en `/`.
- **content_type:** `text/html` (Tika extrae texto).
- **content_hash:** SHA-256 del body raw (header `ETag`/`Last-Modified` como hint, no como verdad).
- **Dedup:** si hash igual → skip ingest; si hash distinto → re-ingest documento existente.
- **Tombstone:** tras crawl, URLs en DB con prefijo `web:` no vistas → marcar doc eliminado / quitar chunks (igual S3).

Metadata en documento (JSON en `knowledge_documents` o campo futuro):

```json
{
  "final_url": "https://...",
  "title": "<title>",
  "depth": 1,
  "discovered_from": "https://...",
  "content_hash": "sha256:...",
  "fetched_at": "2026-05-30T12:00:00Z",
  "http_status": 200
}
```

### 6.4 Algoritmo de crawl (MVP)

**Fase A — discover (job `SyncKnowledgeWebJob`, sub-fase `list`):**

1. Resolver config (`web_inline_config`).
2. **SSRF guard:** rechazar IPs privadas, `localhost`, metadata cloud (`169.254.169.254`), esquemas no-http(s).
3. Cargar `robots.txt` por host (cache en memoria del job, TTL 1h).
4. Encolar URLs:
   - seeds (depth 0);
   - URLs de `sitemap.xml` si configurado (depth = 0 o inferido).
5. BFS con cola persistente en job args (`frontier[]`, `visited` bloom o set acotado):
   - GET con `User-Agent` configurado, timeout 30s, max body **5 MB**.
   - Solo `Content-Type: text/html` (ignorar PDFs enlazados en MVP — fase 2 descargar PDFs como S3).
   - Parsear enlaces con **goquery** (`a[href]`) — no ejecutar JS.
   - Normalizar URL, filtrar `allowed_domains`, `include/exclude`, robots `Disallow`.
   - Si profundidad < `max_depth` → encolar hijos.
6. Por cada URL nueva o hash cambiado:
   - PUT bytes en SeaweedFS (`storage.Key(...)`).
   - `CreateKnowledgeDocument` o update + encolar `IngestKnowledgeDocumentJob`.
7. Si `enqueued_total >= max_pages` o batch lleno → requeue job (mismo patrón S3).

**Fase B — tombstone:** borrar docs cuyo `source_uri` no esté en `seen_urls`.

**Fase C — finalize:** `finalizeKnowledgeIndexRun`, actualizar `web_last_crawl_at`, `web_page_count`.

### 6.5 Probe (`POST /api/v1/knowledge/web-probe`)

Respuesta útil para la UI antes de crear la colección:

```json
{
  "ok": true,
  "seed_url": "https://docs.example.com/",
  "http_status": 200,
  "title": "Example Docs",
  "content_type": "text/html",
  "robots_allowed": true,
  "links_found": 42,
  "sample_links": ["https://docs.example.com/a", "..."],
  "warnings": ["redirected to https://www.example.com/"]
}
```

Validaciones: SSRF, allowlist, robots, tamaño muestra.

### 6.6 Seguridad (crítico)

| Riesgo | Mitigación |
|--------|------------|
| **SSRF** a red interna | Resolver DNS; bloquear RFC1918, loopback, link-local, metadata; solo puertos 80/443 |
| **Crawl amplio** | `max_pages`, `max_depth`, `allowed_domains` obligatorio |
| **DoS al target** | `rate_limit_rps` por host; concurrencia 1–2 por colección |
| **DoS propio** | Reutilizar `MaxPending` ingest; timeout + max body |
| **Legal / ética** | `respect_robots: true` por defecto; User-Agent identificable |
| **Contenido auth** | MVP rechaza 401/403 (no indexar); no cookies en v1 |

Variable de entorno global opcional: `KNOWLEDGE_WEB_CRAWL_ENABLED=true` (default true en dev).

### 6.7 Stack Go propuesto

| Necesidad | Librería | Notas |
|-----------|----------|-------|
| HTTP client | `net/http` + context timeout | Sin Colly entero (demasiado opinión); control fino |
| Parse HTML / links | `github.com/PuerkitoBio/goquery` | Estándar en Go |
| robots.txt | `github.com/temoto/robotstxt` | Mantenida, API simple |
| Sitemap | parser XML stdlib | `<url><loc>` + sitemap index recursivo con límite |
| URL normalize | `net/url` + helper propio | Evitar duplicados `http` vs `https` |
| Hash | `crypto/sha256` | content_hash |

**No en MVP:** Playwright/chromedp, Readability ML, Colly distribuido.

Tika ya convierte HTML ruidoso a texto; no hace falta extraer main content en v1 (mejora fase 2 con go-readability).

### 6.8 UI (`knowledge.astro`)

Campos al elegir `source_type = web`:

- Seed URLs (textarea, una por línea)
- Sitemap URL (opcional)
- Allowed domains (tags, autofill desde seeds)
- Max depth (0–5), max pages (slider capped por settings)
- Include / exclude patterns (opcional, advanced accordion)
- Respect robots (checkbox, default on)
- Sync schedule (cron preset: daily 3am)
- Botón **Probe** → preview links count
- Tras crear: **Sync now** + KPIs (`web_page_count`, last crawl, index status)

### 6.9 MVP vs fases posteriores

| MVP (00019) | Fase 2 | Fase 3 |
|-------------|--------|--------|
| HTML estático, auth none | PDF/doc enlazados → download + Tika | Headless para SPA (Playwright sidecar) |
| BFS + sitemap | Basic / Bearer auth vía datasource | Readability / main content extraction |
| Inline config only | `web_connection_mode` + datasource | Respeto `nofollow` granular |
| Probe + sync manual/schedule | Per-host rate en app_settings | ACL tags si crawl autenticado |

### 6.10 Tests

- Unit: URL normalize, allowlist, SSRF blocks, robots disallow, include/exclude regex.
- Unit: parse sitemap sample, link extraction fixture HTML.
- Integration: httptest server local con 3 páginas → sync → N docs + tombstone al quitar enlace.
- E2E smoke: crear colección web apuntando a sitio de prueba estático (fixture en repo o `example.com` con mock).

### 6.11 Estimación de esfuerzo

| Bloque | Días (~) |
|--------|----------|
| Migración + sqlc + config validation | 0.5 |
| `webcrawl` + SSRF + robots + sitemap | 1.5 |
| `webcrawl_run` + worker + schedule | 1 |
| Handlers probe/sync + extract path | 0.5 |
| UI knowledge.astro | 1 |
| Tests + docs | 1 |
| **Total MVP** | **~5–6 días** |

Comparado con SharePoint (~2–3 semanas por Graph OAuth) o SMB (~1 semana), web crawl es **autocontenido** y encaja limpio en el pipeline existente.

---

## 7. Decisiones de producto

### 7.1 Microsoft 365 unificado

Agrupar **SharePoint + OneDrive** bajo datasource `microsoft365` (Graph API):

```json
{
  "tenant_id": "...",
  "client_id": "...",
  "client_secret": "...",
  "resource_type": "site | drive | folder",
  "site_hostname": "...",
  "folder_id": "..."
}
```

En v1 existían `sharepoint` (REST) y `sharepoint-graph` (Graph). **Preferir Graph** en v2.

### 7.2 Git como file-like

- Filtro de paths: `docs/**`, `*.md`, `*.pdf`
- Sync por commit SHA (no reindexar repo entero en cada push)
- `source_uri`: `git:{repo}:{commit}:{path}`

### 7.3 SQL vía data retriever

- Query explícita con preview en UI
- Incremental: `WHERE updated_at > :last_sync`
- Un documento por fila (o agregación configurable)
- Metadata: `table`, `pk`, `updated_at`

### 7.4 Knowledge indexado vs tools en vivo

| Patrón | Cuándo |
|--------|--------|
| **Knowledge source** | Contenido estable, sync periódico, citas en RAG |
| **Agent tool** | Consulta en tiempo real (SQL live, web search, API externa) |

### 7.5 Metadata y gobierno (Enterprise)

Todo documento indexado debe preservar:

- `source`, `source_uri`, `updated_at`, `author` (si disponible)
- Tags ACL cuando el origen los exponga (SharePoint, Drive)
- Campos OWL en metadata: `containsPII`, `SecurityLevel` (ver `OPEN_SOURCE_STRATEGY.md` §4)

---

## 8. Roadmap por fases

```
Fase 1 — actual ✅
├── files, s3, drive
├── Tika + chunking + embeddings + reindex
└── sync schedule (S3, Drive)

Fase 2 — paridad v1 + enterprise docs
├── SharePoint / M365 (Graph API) ✅ (00024, probe + sync + UI)
├── Git ✅ (00018, sync + probe + UI)
├── SMB
├── SQL data retriever (worker sync)
├── Extender CHECK source_type en migración Goose (git ✅, web ✅, rss ✅, graph ✅)
└── UI: selector de source_type ampliado en /knowledge (git ✅, web ✅, rss ✅, graph ✅)

Fase 3 — ampliar superficie
├── Confluence
├── web (crawl acotado) ✅ (00019)
├── Azure Blob / GCS (reutilizar cliente S3 o alias)
└── SFTP

Fase 4 — Enterprise / demand-driven
├── Slack / Teams, Jira, Notion
├── Generic REST connector
├── ACL-aware retrieval (filtrar chunks por permisos del usuario)
├── Email (IMAP) con clasificación PII obligatoria
└── RSS/Atom ✅ (00022, feed fetch + entry ingest + probe + UI)
```

---

## 9. Implementación técnica (v2)

### 9.1 Patrón worker (file-like)

Seguir el patrón existente en `internal/jobs/`:

```
worker_sync_<source>.go   → lista cambios, encola ingest
worker_ingest_document.go → descarga, Tika, chunk, embed
schedule_<source>.go      → River periodic jobs
```

Paquetes de dominio en `internal/knowledgesvc/`:

```
s3sync.go, drivesync.go     ← referencia
sharepointsync.go           ← fase 2
gitsync.go, smbsync.go      ← fase 2
webcrawl.go                 ← fase 3
```

### 9.2 Extensión schema

Cada nuevo `source_type` requiere:

1. Migración Goose: ampliar `knowledge_source_type_check`
2. Columnas JSONB de conexión (patrón `s3_inline_config`, `drive_inline_config`)
3. Handler validation en `handlers/knowledge_collections.go`
4. UI en `gratia-frontend/src/pages/knowledge.astro`

### 9.3 Datasources vs source_type

| Concepto | Tabla | Uso |
|----------|-------|-----|
| Datasource reutilizable | `gratia.datasources` | Credenciales compartidas entre retrievers/colecciones |
| Colección knowledge | `gratia.knowledge` | `source_type` + config inline o `datasource_id` |
| Data retriever | `gratia.data_retrievers` | Sync programado knowledge ↔ datasource |

Modos de conexión (patrón S3/Drive):

- `inline` — credenciales en la colección
- `datasource` — referencia a `gratia.datasources.id`

---

## 10. Referencias

| Recurso | Ubicación |
|---------|-----------|
| Tipos datasource v1 | `backend/domain/datasource_types.py` |
| Sync S3 v1 | `backend/services/knowledge_s3_sync.py` |
| Sync Drive v1 | `backend/services/knowledge_drive_sync.py` |
| Data retriever compat | `backend/services/data_retriever_crud.py` |
| Knowledge collections v2 | `internal/handlers/knowledge_collections.go` |
| Workers sync v2 | `internal/jobs/worker_sync_s3.go`, `worker_sync_drive.go` |
| Estrategia OSS L3/L4 | `docs/OPEN_SOURCE_STRATEGY.md` |
| Paridad SofIA | `PARITY_REPORT.md` §Datasources |

---

## 11. Checklist por nueva fuente

Antes de marcar una fuente como "done":

- [ ] Probe en `POST /api/v1/datasources/{id}/probe`
- [ ] Worker sync + schedule River
- [ ] Incremental sync (no full reindex salvo reindex manual)
- [ ] `source_uri` estable + deduplicación por hash
- [ ] Formatos soportados alineados con Tika (`knowledgesvc/formats.go`)
- [ ] UI create/edit collection + estado sync en `/knowledge`
- [ ] Tests unitarios del conector + E2E smoke si aplica
- [ ] Documentación en este plan (mover de "pendiente" a "implementado")
