# Evaluación: memoria de agente en Markdown (sin RAG)

> **Estado:** producto acotado (Wiki + M2 + RO + UI KPIs); impacto M2 documentado.  
> **Fecha:** 2026-07-20.  
> **Fuente:** [The Road to Unlimited Agent Memory — No RAG, No Papers, Just Markdown](https://medium.com/@andrew_zhu/the-road-to-unlimited-agent-memory-no-rag-no-papers-just-markdown) (Andrew Zhu, 2026-07-12).  
> **Relacionado:** [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md), [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md), [`TODO.md`](../PUBLIC_ROADMAP.md) § Investigación.

---

## TL;DR — Recomendación

| Pregunta | Respuesta |
|----------|-----------|
| ¿Nombre del tipo? | **`source_type=wiki`** (UI: “Wiki”). El formato de las páginas es Markdown; “wiki” describe el producto. |
| ¿Cómo se construye? | **M2:** un job LLM **compila** fuentes → `index.md` + `topics/*.md` (+ enlaces), análogo a “compilar” vectores, pero el artefacto es una wiki navegable. |
| ¿El agente escribe? | **No.** Solo lectura (`list_index`, `read_page`, follow links). |
| ¿Graph? | **No.** Sin nodos; colección independiente de `graph`. |
| ¿Sustituye RAG? | **No** como default; otro modo de retrieval (navegar wiki vs RRF). |
| ¿Admin ve la wiki? | **Sí (MVP):** KPIs + abrir `.md` read-only (§1.4). |
| ¿Prompt / Tika? | **Sí:** prompt de compile dedicado (default + override); **Tika** para extraer texto (bypass `.md`/`.txt`) — §1.5. |
| ¿Implementar ya? | **No aún** — plan cuando se priorice; impacto M2 es `XL` (ver §1.2). |

**Decisiones (Fernando, 2026-07-20):** puro MD en storage · tipo **Wiki** · **M2** · agente read-only · sin graph · **UI admin KPIs + browser RO**.

**Estimación MVP Wiki M2:** Complejidad `XL` / ~1.5–2.5k LOC / riesgo `alto` / jobs LLM + storage + tools + partition + **UI KPIs/browser** + reindex/idempotencia.

---

### Los “Ms” (solo ingest)

| Modo | En una frase | Estado |
|------|--------------|--------|
| **M1 — espejo** | 1 doc → 1 `.md` | Alternativa más barata; no elegida |
| **M2 — sintetizar** | LLM organiza topics + links | **Elegido** |
| **M3 — híbrido** | M1/M2 + edición humana post-hoc | Complemento útil (admin edita wiki) |

```text
  FUENTES                    COMPILACIÓN              RUNTIME
  ───────                    ───────────              ───────
  PDF/MD/… ──► Tika ──► Job LLM (M2) ──► wiki .md     agente ──► tools RO
                              │              + índice
                              └─ (parecido en rol a
                                 embed→vectores, pero
                                 el índice es la wiki)
```

---

## 1.2 Impacto de M2 (y analogía con vectores)

### La analogía “como un vector” — sí, a nivel de producto

| | Pipeline vectorial (RAG) | Pipeline Wiki M2 |
|--|-------------------------|------------------|
| Entrada | Documentos fuente | Igual |
| Compilación | Embed → `chunk_embeddings` | LLM → páginas `.md` + `index.md` |
| Artefacto | Vectores (opacos, similitud) | Wiki (legible, navegación por links) |
| Runtime | RRF / cosine | Tools: listar índice, leer página, seguir link |
| **Recompilar al cambiar “modelo”** | Re-embed todo **obligatorio** | Recompile **opcional**; wiki vieja sigue legible (§1.3) |
| Fuente de verdad | Sigue siendo el doc original | Igual — la wiki es **derivada** |

O sea: M2 **no evita** el coste de “indexar con un modelo”; lo **cambia de forma**. Pasas de tokens de embedding a tokens de **generación** (suele ser más caro por documento) y el resultado es inspeccionable.

### Impactos concretos

| Dimensión | Impacto M2 | Notas |
|-----------|------------|--------|
| **Coste $ / tokens** | **Alto** en indexación | Generar/reescribir N topics por ingest o reindex. Peor que embed si el LLM es frontier. Mitigar: modelo barato dedicado (`wiki_llm_id`), batch, límites de páginas. |
| **Latencia index** | Minutos, async | Como extract graph / reindex; UI “indexing…” + job status. |
| **Incremental** | **Difícil** | ¿Doc nuevo mergea en topics existentes o regenera todo? Regenerar todo = estable pero caro. Merge incremental = barato pero drift/duplicados. Decisión de diseño clave. |
| **Idempotencia / drift** | **Alto riesgo** | Dos runs M2 del mismo corpus pueden producir slugs/topics distintos → rompe bookmarks y citas. Mitigar: slugs estables por tema canónico, o versionado de wiki (`wiki_generation`). |
| **Calidad / alucinación** | **Medio–alto** | LLM puede fusionar mal, inventar facts o omitir detalle. Mitigar: citar `source_uri` en cada página; conservar extracto Tika enlazado; reindex + diff en UI. |
| **Pérdida de detalle** | Real | Resumen ≠ documento completo. Para compliance/citas literales, RAG o adjunto al source sigue siendo mejor. |
| **Solape con graph extract** | **Alto conceptualmente** | `textgraphsvc` ya hace “LLM organiza conocimiento” → nodos/aristas. Wiki M2 hace lo mismo → ficheros MD. **No compartir tablas**; sí se puede compartir patrones (job, prompt schema, Bifrost, métricas). Evitar dos extractores divergentes sin reutilizar prompts/helpers. |
| **Operación** | Reindex al cambiar prompt/LLM | Igual que cambiar `embedding_llm_id`; hace falta `RecompileWikiJob` + política “quién gana” si admin editó a mano (M3). |
| **Escala corpus** | Mejor en **decenas–cientos** de fuentes | Miles de docs → índice enorme o topics demasiado genéricos. Para UC-01 masivo, Hybrid RAG sigue siendo el default. |
| **Runtime agente** | Más tool rounds | list → read → maybe follow = más latencia/tokens en **query time** vs un solo retrieve RRF. A cambio: contexto de página completa, sin chunk roto. |
| **Seguridad** | Menor que write | Read-only reduce M10-style injection write; sigue el riesgo de prompt injection en **contenido fuente** que el LLM copia a la wiki. |
| **Complejidad eng.** | `XL` | Migration, materialize, LLM compile, storage layout, catalog, partition, tools, UI, reindex, tests calidad. |

### Qué no “arregla” M2 respecto al artículo

El artículo vende “sin RAG / sin embeddings”. M2 **sí evita vectores en retrieval**, pero **introduce** un LLM en indexación. La ventaja real es **inspeccionabilidad**, **páginas enteras** y —sobre todo— **desacoplo en query time** (ver §1.3), no “gratis e inmutable”.

### 1.3 Acoplamiento al modelo: Wiki vs embeddings

| | Embeddings (RAG) | Wiki M2 |
|--|------------------|---------|
| ¿Hace falta el mismo modelo al **buscar**? | **Sí.** Query y chunks deben vivir en el mismo espacio. Mezclar modelos = ruido. | **No.** El agente solo **lee Markdown**. Cualquier LLM de chat sirve. |
| ¿Cambiar el modelo de indexación “rompe” lo ya indexado? | **Sí, de inmediato** si no re-embebes todo (o si mezclas vectores viejos/nuevos). | **No.** La wiki ya escrita sigue siendo texto válido. No hay espacio semántico que invalidar. |
| ¿Conviene recompilar al cambiar `wiki_llm_id`? | N/A (obligatorio re-embed) | **Opcional.** Recompile = wiki *distinta* (topics/slugs pueden moverse), no un índice “corrupto”. |
| ¿Rompe el proceso operativo? | Re-embed masivo = downtime/coste duro | Cambio de compiler LLM **sin** recompile = cero impacto en retrieval. Con recompile = coste + posible drift de estructura (bookmarks a paths). |

```text
  VECTORES                         WIKI
  ────────                         ────
  embed_model_A → vectors_A        wiki_llm_A → topics/*.md
  embed_model_B → (incompatible)   wiki_llm_B → (opcional recompile)
  query debe usar el mismo modelo  query: cualquier LLM lee el .md
```

**Conclusión:** no estáis acoplados a un único LLM en el sentido del embedding. El acoplamiento es solo en la **fase compile** (calidad/estilo de la wiki). El artefacto publicado es **portable** entre modelos de runtime.

Implicaciones de producto:

1. **`wiki_llm_id`** por colección (compiler), independiente del LLM del agente; cambiarlo no invalida la wiki existente (§1.3).
2. UI: aviso suave al cambiar compiler — “Recompile recommended…” — no error duro.
3. **Fuentes anexas** en cada topic (`source_uri`).
4. **Rebuild v1:** full recompile a petición; incremental = fase 2.
5. **`wiki_revision`** para la revisión current.
6. **M3 opcional:** edición admin con `user_edited`.
7. **No** mezclar tablas `knowledge_graph_*`; reutilizar patrones de jobs/`textgraphsvc`.
8. **UI admin KPIs + browser RO** (§1.4).
9. **Prompt compile + Tika** (§1.5).

### 1.4 UI admin — KPIs y ficheros (requisito de producto)

El valor de Wiki frente a vectores es que el admin **ve y entiende** el índice. La UI de detalle de la colección (`/knowledge`, panel tipo Wiki) debe exponer métricas y lectura de páginas **en el MVP**, no como nice-to-have.

#### KPIs (última compilación + acumulados)

| KPI | Descripción | Persistencia sugerida |
|-----|-------------|------------------------|
| **Estado compile** | `idle` / `compiling` / `ready` / `failed` (+ error) | columnas o job status |
| **Wiki revision** | id/generación actual | `wiki_revision` |
| **Páginas generadas** | nº de `topics/*.md` (+ si `index.md` cuenta aparte) | `COUNT` catálogo / `wiki_page_count` |
| **Tamaño total** | bytes en SeaweedFS (suma páginas + index) | `wiki_total_bytes` al cerrar job |
| **Fuentes ingeridas** | nº docs/fuentes que alimentaron el compile | count de inputs del job |
| **Tokens ingest/compile** | prompt + completion (y total) del `CompileWikiJob` | `wiki_prompt_tokens`, `wiki_completion_tokens` (última run); opcional histórico |
| **Coste estimado** | opcional si hay precio/1k en LLM config | derivado o `wiki_cost_usd` |
| **Duración generación** | wall time del compile | `wiki_last_compile_duration_ms` + `wiki_last_compiled_at` |
| **Compiler LLM** | nombre/`wiki_llm_id` usado en la última run | snapshot en métricas |
| **Lecturas agente** | opcional: sum `retrieved_count` del catálogo | agregado |

Mostrar en cabecera del detalle (badges/fila de stats), alineado al patrón actual de `detail-doc-count` / status en `knowledge.astro`.

#### Browser de ficheros (read-only)

| Capacidad | Notas |
|-----------|--------|
| Listar árbol / tabla | `index.md` + `topics/*` (path, título, tamaño, updated_at) |
| Abrir página | Visor Markdown **solo lectura** (preview renderizado + toggle fuente cruda) |
| Descargar | Opcional MVP: download `.md` individual |
| Buscar en lista | Filtro por título/path |
| Enlace a sources | Desde frontmatter/`## Sources` → docs origen si existen |
| Sin edición en MVP | Write/M3 = fase posterior; UI no ofrece save |

API mínima (admin auth):

- `GET /api/v1/knowledge/{id}/wiki/stats` — KPIs
- `GET /api/v1/knowledge/{id}/wiki/pages` — listado catálogo
- `GET /api/v1/knowledge/{id}/wiki/pages/{path}` — contenido RO (o por page id)

El job `CompileWikiJob` **debe** escribir estos contadores al finalizar (éxito o fallo parcial), no calcularlos solo en el frontend listando S3.

### 1.5 Prompt de compilación y Tika

#### ¿Hay un prompt específico?

**Sí.** M2 no es “sube el PDF al chat”: hay un **prompt de compilación** (`CompileWiki`) que instruye al LLM a producir la estructura wiki (p.ej. JSON/schema → `index` + lista de `{path, title, body_markdown, sources[], related[]}`), no prosa libre sin contrato.

| Pieza | Comportamiento |
|-------|----------------|
| **Default** | Prompt de sistema/plantilla embebido en código (`wikisvc` / similar), versionado con el producto |
| **Override** | `wiki_prompt_template` (o en `wiki_config` JSONB), editable por admin — mismo patrón que `extraction_prompt_template` del graph |
| **Validación** | Reutilizar ideas de `ValidateUserPrompt` (tamaño, anti-injection); el override va como parte del user/content, no como system root si se puede evitar |
| **Test/preview** | `POST .../wiki/compile-config/test` con texto de muestra → preview de páginas (como graph extraction-config/test) |
| **Salida** | Schema estricto (JSON) validado en Go antes de escribir SeaweedFS; si falla → job `failed` / retry |
| **Contexto** | Nombre de colección, lista de fuentes (`source_uri`, título) + **texto extraído** (posiblemente troceado por límites de contexto) |

El prompt del **agente en runtime** (chat) es otro: solo tools `list_wiki_index` / `read_wiki_page`. No reutiliza el prompt de compile.

#### ¿Hay que pasar por Tika?

**Sí, en el caso general** — mismo criterio que el ingest documental actual (`knowledgesvc` + `extraction.TikaClient`).

```text
  upload/sync ──► SeaweedFS (blob original)
                      │
                      ▼
                   Tika extract ──► texto plano (extracted_text)
                      │
                      ▼
               CompileWikiJob + prompt ──► topics/*.md + index.md
```

| Entrada | ¿Tika? | Notas |
|---------|--------|--------|
| PDF, DOCX, HTML, imágenes OCR, etc. | **Sí** | Sin texto no hay M2 útil |
| `.md` / `.txt` / `text/plain` / `text/markdown` | **Bypass opcional** | Leer bytes como UTF-8; Tika sigue siendo fallback si falla el decode |
| Fuentes ya texto (p.ej. paste API) | No | Directo al compile |

**Importante:** Tika **no** sustituye al LLM. Solo produce texto. El LLM **organiza** ese texto en wiki. Tampoco hace falta el pipeline chunk→embed de RAG en el path hot de Wiki (salvo que en el futuro se ofrezca híbrido).

**Límite de contexto:** si el corpus extraído supera la ventana del `wiki_llm`, el job debe **particionar** (map-reduce: compile por lotes de fuentes → merge de topics, o outline primero y luego rellenar). Eso es parte del coste `XL` de M2; documentar en el plan de implementación.

---

## 1. Qué propone el artículo

Idea central: la memoria a largo plazo del agente **no necesita vectores**. Bastan archivos Markdown enlazados:

```
memory/
├── index.md              ← índice unificado (topics, fechas, retrieved, rank)
└── topics/
    ├── your_agent.md
    ├── user_preferences.md
    └── gpu_benchmarks.md
```

Flujo:

1. El agente **crea/actualiza** un `.md` con el contenido a recordar.
2. Añade referencias en el **índice** y en el archivo origen.
3. Al recordar: lee `index.md`, ordena por rank (retrievals + recencia), carga top-N y **sigue enlaces** entre topics.

Críticas a RAG que el autor destaca:

| Problema RAG | Afirmación del artículo |
|--------------|-------------------------|
| Chunking | Corta información a mitad; “acceptable” ~60% de retrievals útiles |
| Cambio de embedding model | Re-embed de **todo** el corpus; espacio semántico incompatible |
| Opacidad | Vector DB no inspeccionable; Markdown sí |

Ranking propuesto: más retrievals → mayor rank; boost de recencia; sin cosine similarity.

### 1.1 Variante de producto en GratiaMesh (acordada)

**Cerrado (2026-07-20):**

| Decisión | Valor |
|----------|-------|
| Tipo | Nuevo **`source_type=wiki`** (label UI “Wiki”; páginas en Markdown) |
| Compilación | **M2** — job LLM organiza topics + índice + enlaces |
| Almacenamiento | SeaweedFS: `index.md` + `topics/*.md` |
| Graph | **No** |
| Agente | **Solo lectura** |
| Retrieval | Tools sobre índice + páginas; **sin** chunks/embeddings en path hot |

```mermaid
flowchart LR
  Src["Upload / sync"] --> Store["SeaweedFS original"]
  Store --> Tika["Tika extract (o bypass .md/.txt)"]
  Tika --> Job["CompileWikiJob + prompt M2"]
  Job --> S3["SeaweedFS: index.md + topics/*.md"]
  Job --> Cat["PG: catálogo páginas + revision + KPIs"]
  Agent["Agente knowledge_ids"] --> Tools["list_wiki_index / read_wiki_page"]
  Tools --> Cat
  Tools --> S3
```

| Pieza | Comportamiento |
|-------|----------------|
| **Colección** | `source_type=wiki`; `wiki_llm_id` opcional; entra en `agents.knowledge_ids` |
| **Ingest** | Fuentes → Tika → **CompileWiki** (M2) → escribe `.md` + catálogo |
| **Catálogo** | PG: path, title, rank counters, storage_key, wiki_revision |
| **Retrieval** | Partition fuera de `BuildRetriever`; tools RO en `BuildToolset` |
| **Write agente** | Deshabilitado |

¿Por qué **Wiki** y no “Markdown”? Markdown es el **formato** de página; Wiki es el **modo de conocimiento** (índice + topics enlazados compilados). En CHECK/API: `wiki`. En UI: “Wiki”.

---

## 2. Estado GratiaMesh (mapas de memoria / knowledge)

GratiaMesh ya tiene **tres capas distintas** que el artículo mezcla bajo “agent memory”:

| Capa | Qué es hoy | ¿Es la memoria del artículo? |
|------|------------|------------------------------|
| **Session memory** | `internal/agents/memory` → `PostgresMessageStore` (historial de chat) | No — corto plazo, turnos |
| **Document RAG** | `source_type` ∈ `files\|s3\|drive\|git\|web\|rss\|microsoft365` → Tika → chunk → embed → RRF | No — knowledge **externo** indexado; lectura dominante |
| **Graph memory** | `source_type=graph` → nodos/aristas en PG; tools `search_graph_nodes`, `traverse_graph`, `mutate_graph` | **Pariente cercano** — linked knowledge, escritura agente, sin Tika/chunk en MVP |

Además:

- **Git knowledge** ya puede ingerir un repo de Markdown (wiki Obsidian/GitBook) **vía RAG** (sí chunk/embed).
- **Skills** en presets son `.md` estáticos de instrucción, no memoria mutable.
- **Fase 4 graph** añadió embeddings opcionales en nodos → reaparece el “re-embed tax” que el artículo critica, pero **solo en el grafo semántico**, no en la lectura tool-driven básica.

```mermaid
flowchart TB
  subgraph short["Corto plazo"]
    SM[PostgresMessageStore]
  end
  subgraph long["Largo plazo / knowledge"]
    RAG[Document RAG híbrido]
    GR[Graph memory PG]
    MD["Markdown wiki (propuesto artículo)"]
  end
  Agent --> SM
  Agent -->|pre-inject + search_knowledge| RAG
  Agent -->|tools sync/async| GR
  Agent -.->|tools read/write index| MD
  MD -.->|solape fuerte| GR
```

---

## 3. Comparación con tipos existentes y planeados

### 3.1 Matriz

| Dimensión | Document RAG | Graph (`graph`) | Git → RAG | Markdown wiki (artículo) |
|-----------|--------------|-----------------|-----------|---------------------------|
| Unidad | Chunk + embedding | Nodo / arista | Archivo → chunks | Página `.md` completa |
| Enlaces | Implícitos (similitud) | Explícitos (`edges`) | Path / commit | Enlaces Markdown |
| Escritura agente | No (ingest externo) | Sí (`mutate_graph`) | No (sync pull) | Sí (crear/editar páginas) |
| Inspección humana | Parcial (UI docs) | UI Cytoscape + JSON props | Repo git | Cualquier editor |
| Escala corpus | Miles–decenas de miles docs | Cientos–miles nodos | Igual RAG | Decenas–cientos topics (luego degrada) |
| Re-embed al cambiar modelo | Sí (todo) | Opcional Fase 4 | Sí | No |
| Chunking | Sí | No (MVP) | Sí | No |
| Multi-hop | Débil | Fuerte (BFS/CTE) | Débil | Medio (seguir links) |
| Encaje UC-01 enterprise | **Núcleo** | Complemento relacional | Fuente file-like | Preferencias / scratchpad agente |
| Implementado | ✅ | ✅ Fases 1–4 | ✅ | ❌ |

### 3.2 Críticas del artículo vs realidad GratiaMesh

| Crítica | En GratiaMesh | Mitigación ya prevista |
|---------|---------------|------------------------|
| Chunking rompe contexto | Real (800/100 hardcoded) | `PLAN_RETRIEVAL_TESTING_TOOL`, parent-child chunking en backlog |
| Re-embed al cambiar modelo | Real (`embedding_llm_id` por colección; reindex) | Reindex job; graph tiene `ReembedGraphEntitiesJob` |
| RAG “siempre” | No — graph es tool-only; `rag_mode` (`always`/`tool_only`/`auto`) | Ya existe partición vector vs graph |
| Opacidad | Chunks en PG + UI; no es “caja negra” total | Citas / retrieval testing P1 |

Conclusión: las críticas son **válidas para corpora documentales**, pero GratiaMesh ya ofrece un escape hatch (**graph**) sin abandonar RAG donde sí aporta (UC-01).

### 3.3 Solape con Graph Memory

El artículo es, en la práctica, un **grafo de documentos** con:

| Artículo | Equivalente graph |
|----------|-------------------|
| Topic file | Nodo + `properties.body` (Markdown) |
| Related Memories links | Edges `rel_type=related` |
| `index.md` tabla | Vista materializada / query `ORDER BY retrieved_count, updated_at` |
| Rank | Columna o fórmula en `graph_config` |
| Agente escribe | `mutate_graph` (ya async + auditoría) |

**Gap real hoy:** nodos graph son `name` + `properties` JSONB; no hay UX de “página Markdown”, ni índice rank-first, ni tools `read_page` / `upsert_page` orientados a prosa. La mutación es de grafo estructurado, no de wiki.

### 3.4 Fuentes planeadas (no confundir)

Del [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md): Confluence, Notion, SMB, SQL retrievers, etc. son **ingest externo → RAG**, no memoria writable del agente. Un `md_wiki` **no** sustituye esos conectores.

---

## 4. Opciones de implementación en GratiaMesh

### Opción elegida — `source_type=wiki` (M2, read-only)

1. Migración: CHECK `wiki` + tabla `knowledge_wiki_pages` + `wiki_llm_id`, `wiki_revision`.
2. `CompileWikiJob`: texto fuente → LLM → escribe `topics/*.md` + `index.md` en SeaweedFS + catálogo.
3. Partition + tools RO: `list_wiki_index`, `read_wiki_page`.
4. UI admin: wizard “Wiki”, panel KPIs (§1.4), browser de ficheros **read-only**, estado compile; sin “agent write”.
5. Recompile full en v1; M3 (edición admin) opcional en fase 2.

Complejidad: `XL` / riesgo `alto` — ver §1.2.

### Opción B (graph topic pages) — descartada

### Opción C (git→RAG) / D (skill) — no aplican

---

## 5. Decisión de producto

### Acordado

1. **`source_type=wiki`**, páginas Markdown en object storage.
2. Compilación **M2** (LLM), rol análogo a indexar vectores pero artefacto = wiki.
3. Agente **solo lectura**; sin graph nodes.
4. No sustituye Document RAG.
5. **Admin UI:** KPIs de compile + abrir ficheros RO (§1.4).
6. **Prompt compile** dedicado + **Tika** en ingest de fuentes no-texto (§1.5).

### Pendiente de implementación (no de producto)

- Plan técnico detallado (`PLAN_WIKI_KNOWLEDGE.md` o sección en este doc) cuando se priorice.
- Política incremental vs full rebuild; modelo default `wiki_llm_id`.

### No-Go

- Write tools para el agente.
- Mezclar tablas graph.
- Usar Wiki como default en corpora masivos UC-01 (mantener Hybrid RAG).

---

## 6. Detonantes para promover a P1 / implementación

| Destino | Detonante |
|---------|-----------|
| **Plan + MVP Wiki M2** | Prioridad de producto / piloto con corpus pequeño–mediano donde la wiki legible aporte más que RRF |
| **M3 UI edit** | Admins piden editar topics sin recompile completo |
| **Incremental compile** | Coste full-rebuild inaceptable |

Estado actual: investigación + decisiones cerradas; **listo para plan** cuando salga de “prioridad baja”.

---

## 7. Riesgos y anti-patrones

| Riesgo | Mitigación |
|--------|------------|
| Índice enorme en un solo tool result | Paginar `list_markdown_index` (top por rank + query opcional) |
| Escala > ~200 páginas sin búsqueda | ILIKE/`pg_trgm` en catálogo **sin** embeddings |
| Listar S3 en cada tool call | Catálogo PG obligatorio; S3 = blob store |
| Confundir con graph / session memory | `source_type` distinto; docs UI |
| Esperar “mapa” del artículo con solo M1 | Documentar que Related links ricos = M2 o edición M3 |

---

## 8. Checklist MVP (`wiki`, M2, read-only)

- [ ] Plan de implementación (prompts, full recompile, `wiki_llm_id`, layout S3, métricas job, map-reduce si contexto corto)
- [ ] Migración `source_type=wiki` + tabla páginas + revision + columnas KPI (§1.4)
- [ ] Prompt default + `wiki_prompt_template` + validación + preview test (§1.5)
- [ ] Extracción: Tika (reuse `knowledgesvc`) + bypass texto/Markdown
- [ ] `CompileWikiJob` + persistir tokens/duración/bytes/page_count al cerrar
- [ ] API `wiki/stats`, `wiki/pages`, `wiki/pages/{path}` (RO)
- [ ] Partition + tools RO agente; sin embeddings en path hot
- [ ] UI wizard Wiki + panel KPIs + browser/visor MD RO + editor prompt compile
- [ ] Tests (fixture LLM + stats) + 1 E2E; citar `source_uri` en páginas
- [ ] Actualizar `KNOWLEDGE_SOURCES_PLAN.md` catálogo

---

## 9. Referencias internas

| Doc | Uso |
|-----|-----|
| [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) / `textgraphsvc` | Patrón job LLM de organización (reutilizar ideas, **no** tablas) |
| [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) | Catálogo `source_type` |
| [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) | Hybrid RRF default documental |
| [`PLAN_AGENTIC_RAG.md`](PLAN_AGENTIC_RAG.md) | Retrieve-as-tool |
