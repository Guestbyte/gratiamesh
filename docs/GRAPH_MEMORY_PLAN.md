# Plan: Memoria en grafo compartida (GratiaMesh)

> **Última actualización:** 2026-09-09 (`main`)  
> **Fases 1–3:** ✅ implementadas.  
> **Fase 4:** ✅ **pipeline completo** — extracción async, embeddings, chunk_links, UI/API, búsqueda híbrida. Pendiente opcional: suite calidad ≥80% top-3, E2E PDF→nodos con LLM real.  
> **Fase 5:** ⬜ **calidad + coste** — entity resolution, provenance, extracción two-tier (AI-Lite), precision-first; GNN distillation solo como investigación con detonante de escala.  
> **Fase 5b:** ⬜ **memoria aditiva** — correcciones como record-type (`supersede` + `reason` + `valid_until`) y tipado de adquisición en el write path; fuente investigación NN 27 (*Agent Memory: The First Wave*, Modern Data 101, 2026-09-08).

Relacionado: [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md), [`MARKDOWN_MEMORY_EVALUATION.md`](MARKDOWN_MEMORY_EVALUATION.md) (wiki Markdown sin RAG — extensión opcional “topic pages”), [`ARCHITECTURE.md`](../ARCHITECTURE.md), investigación C4/C4b/C4c `TODO_INVESTIGATIONS/08_…` (privado), ontología de dominio en Gold [`OWL.md`](OWL.md) §10 (el grafo extrae; el DP certifica), AI-Lite en [`OPERATIONS.md`](OPERATIONS.md) §AI-Lite.

## Resumen

Añadir **memoria en grafo compartida** como `source_type='graph'` en el modelo existente de knowledge collections, reutilizando `agents.knowledge_ids` para el vínculo multi-agente.

- **Lectura:** síncrona vía tools del agente + CTE recursivas en PostgreSQL 17 (sin Neo4j).
- **Escritura:** async directa mediante `GraphMutationJob` en la cola `background_jobs` (con auditoría).
- **Default de consulta:** tools bajo demanda (`search_graph_nodes`, `traverse_graph`); sin pre-inyección automática en MVP.

### Estado de implementación (2026-06-29)

| Fase | Estado | Commits / notas |
|------|--------|-----------------|
| **Fase 1** — Lectura (MVP) | ✅ | Migración `00023`, `graphrepo`, `graphsvc`, tools sync, API CRUD, UI wizard |
| **Fase 2** — Escritura async | ✅ | `mutate_graph`, `GraphMutationJob`, idempotency, UI mutaciones |
| **Fase 3** — Pulido operativo | ✅ | Retry mutaciones, métricas Prometheus, docs, tests integración + E2E básico |
| **Fase 4** — Extracción + semántica + UI | ✅ | Pipeline E2E en `main` (ver desglose T4.x) |

**Fase 4 — desglose T4.x (`main`):**

| Tarea | Estado | Evidencia |
|-------|--------|-----------|
| T4.1 Migración `00029` | ✅ | `embedding_llm_id`, embeddings, chunk_links, job kinds |
| T4.2 `textgraphsvc` | ✅ | extractor, prompts, tests |
| T4.3 Worker + ingest trigger | ✅ | `worker_extract_entities.go`, `runner.workerFor`, `knowledgesvc.enqueueGraphExtractionJobs` |
| T4.4 Búsqueda semántica + embed write | ✅ | `HybridSearchGraphNodes`, `UpsertNodeEmbedding`, post-mutation embed |
| T4.5 API extraction-config + render | ✅ | handlers + routes |
| T4.6 UI Graph view + Settings | ✅ | `knowledge.astro` + Cytoscape |
| T4.7 Tests | 🟡 | unit + `knowledge-graph-fase4.spec.ts`; opcional: suite 50 preguntas, E2E PDF+LLM |
| T4.x `ReembedGraphEntitiesJob` | ✅ | worker + enqueue al cambiar `embedding_llm_id` |
| T1.8 Refactor create graph | ⬜ | Deuda paralela |

**Verificación rápida:** `make dev` → crear colección Graph en `/knowledge` → vincular en agente → tools `search_graph_nodes` / `traverse_graph` / `mutate_graph` (si `graph_write_enabled`). Métricas: `curl localhost:8080/metrics | grep graph_`. Tests: `go test ./internal/graphsvc/... ./internal/repository/graphrepo/...` (Postgres `:5432`).

**Desvíos respecto al borrador del plan:**

- Búsqueda de nodos: `ILIKE` case-insensitive (índice GIN trigram preparado; operador `%` opcional en entornos con `pg_trgm` activo).
- BFS: detección de ciclos vía array `walk_path` + `max_depth` (sin cláusula `CYCLE` de PG — evita ambigüedad en CTE).
- Constante job kind: `graphsvc.KindGraphMutation` (evita ciclo de imports `graphsvc ↔ jobs`).

### Decisiones de diseño finales

| Decisión | Opción elegida |
|----------|----------------|
| Modelo de dominio | Extender `gratia.knowledge` con `source_type='graph'`; reutilizar `agents.knowledge_ids` |
| Config del grafo | Columna `graph_config JSONB` + `graph_write_enabled BOOLEAN` (no `metadata.graph`) |
| Escritura por agentes | Async directa: tool encola mutación → worker aplica (sin staging admin) |
| Resolución de nodos | Dual: `node_id` (admin/API) o `name` (LLM); `name` único por `(knowledge_id, name)` |
| Edges duplicadas | Upsert: `ON CONFLICT DO UPDATE` de `properties` y `weight` |
| Idempotencia | `sha256(agent_id + run_id + canonical_json(ops))` — sin `tool_call_id` |
| Pre-inyección grafo | **No en MVP**; opt-in futuro vía `graph_config.pre_inject_enabled` (default `false`) |
| Partición runtime | `graphsvc.PartitionKnowledgeIDs` consumida por `agentrun` y handlers |

---

## Tareas

### Fase 1 — Fundamentos (MVP lectura)

- [x] **T1.1** Migración `00023_knowledge_graph.sql`:
  - `source_type='graph'` en CHECK
  - Columnas `graph_write_enabled`, `graph_config JSONB` en `gratia.knowledge`
  - Tablas `knowledge_graph_nodes`, `knowledge_graph_edges`, `knowledge_graph_mutations`
  - Índices bidireccionales + GIN en `properties` + `(rel_type, knowledge_id)`
  - `UNIQUE (knowledge_id, name)` en nodos
- [x] **T1.2** Paquete `internal/repository/graphrepo/`: BFS, search nodes, apply mutation batch (pgx puro)
- [x] **T1.3** Paquete `internal/graphsvc/`: CRUD, validación ops, traverse con timeout, `partition.go`
- [x] **T1.4** Particionar `knowledge_ids` en `vectorIDs` vs `graphIDs`; ajustar `BuildRetriever` y `BuildToolset`
- [x] **T1.5** Tools sync: `search_graph_nodes`, `traverse_graph`
- [x] **T1.6** API: crear colección graph + CRUD admin nodos/aristas + traverse probe
  - `embedding_llm_id` opcional para `graph`
  - Rama `ComputeKnowledgeDisplayStatus` → siempre `ready` para grafos
  - Extender validación `source_type` en handler (incluir `graph`)
- [x] **T1.7** Tests Fase 1 (ver § Plan de tests): `graphrepo`, `graphsvc`, handlers, `agentrun` partition
- [ ] **T1.8** *(deuda paralela, no bloquea MVP)* Refactor `CreateKnowledgeCollection` → `knowledgesvc.ValidateGraphCreateInput` + dispatcher por source_type

### Fase 2 — Escritura async

- [x] **T2.1** `GraphMutationJob` + `worker_graph_mutation.go`:
  - Aplicar batch ops en transacción
  - `ErrPermanent` para ops inválidas (no retry)
  - UPDATE `knowledge_graph_mutations` → `failed` + `error` antes de retornar error al runner
  - Upsert en `add_edge`
- [x] **T2.2** Tool async `mutate_graph` con idempotency hash (ver § Contrato de mutaciones)
- [x] **T2.3** Seed `GraphMutationJob` en `background_job_kind_policy`
- [x] **T2.4** UI: tipo “Graph” en wizard, badge distinto a documentos, toggle write, listado mutaciones
- [x] **T2.5** Tests Fase 2: worker mutación, tool `mutate_graph`, idempotency, E2E graph básico

### Fase 3 — Pulido operativo

- [x] **T3.1** Admin retry mutaciones failed: `POST /knowledge/{id}/graph/mutations/{mid}/retry`
- [x] **T3.2** Métricas Prometheus: `graph_mutations_applied_total`, `graph_mutations_failed_total`, `graph_traversal_duration_seconds`
- [x] **T3.3** Actualizar [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) § graph
- [x] **T3.4** Cross-link en [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) § GraphRAG P2
- [x] **T3.5** Tests Fase 3: retry mutación, métricas smoke, E2E (`e2e/knowledge-graph.spec.ts` — create + admin node; mutate async E2E opcional)

### Fase 4 — Extracción automática + búsqueda semántica + UI

> **Motivación:** el grafo vacío solo se llena con `mutate_graph` manual. Fase 4 extrae entidades desde chunks (Tika) y habilita búsqueda semántica en `search_graph_nodes`. Todo en Go + Bifrost — sin LightRAG.
>
> **Estado 2026-06-29:** capa lectura/UI/API lista; **falta cerrar el pipeline async** (ingest → ExtractEntities → mutación → embed nodos → chunk_links).

#### Gaps opcionales (post-Fase 4)

1. Suite calidad semántica ≥80% top-3 (`TestSemanticSearch_topK_quality`).
2. E2E PDF upload → nodos visibles en Graph view (requiere LLM en Bifrost).
3. `PostExtractionConfigTest` con round-trip LLM real (hoy preview de prompt).
4. T1.8 refactor `CreateKnowledgeCollection`.

---

## Fase 5 — Graph quality & cost (planificado 2026-08-09)

> **Motivación:** Fase 4 llena el grafo con **LLM por chunk** (`textgraphsvc`). A escala de colección grande eso es el camino “naive all-frontier” que la aritmética mata (Rakesh Sheshadri, *Knowledge Distillation for Knowledge Graphs*, 2026-07): millones en tokens, distribution shift si solo se etiquetan chunks “bonitos”, y — peor — triples plausibles y erróneos si no hay entity resolution ni umbral de precisión.
>
> **Ámbito GratiaMesh:** **no** adoptar PySpark + CompGCN ni crawl de 100M páginas. Adoptar la **forma** del playbook a escala de knowledge collection + jobs Go + PostgreSQL: *label a little · extract cheap features everywhere · learn/filter the mapping · let structure (and humans/L2) carry the rest*.
>
> **Prioridad relativa:** `ER + provenance + confidence` ≫ `two-tier / stratified teacher` ≫ `active learning loop` ≫ `GNN student` (solo investigación).

### Principios (del playbook, adaptados)

| Principio | Implicación en GM |
|-----------|-------------------|
| Precision > recall | Un grafo más pequeño y correcto genera confianza; basura confiada se abandona |
| Stay sparse / link prediction | Solo scorear **candidatos** (co-ocurrencia, NER); nunca matriz densa N×N |
| Propagate expensive supervision | Teacher LLM en muestra; path barato en el resto; grafo/estructura como conducto |
| Entity resolution ≫ GNN | `UNIQUE (knowledge_id, name)` **no** es ER; sin aliases el grafo fragmenta/confluye |
| Stratified teacher set | La muestra de chunks para LLM debe reflejar el corpus (tipo, lengua, longitud, “messy”) |
| Calibrated confidence | Umbral sin calibración miente; medium band → re-teacher / review |

### T5.1 — Entity resolution + aliases (P1)

**Gap hoy:** resolución dual `node_id` | `name` con unicidad por nombre → fragmentación (“Apple” / “Apple Inc.”) y conflación (“Paris” ciudad vs persona).

**Entregable:**
- Tabla o JSONB de **aliases** / `canonical_node_id` por `(knowledge_id, …)`.
- Pipeline: normalize (casing, Inc.) → block (nombre normalizado + LSH/embed locality) → disambiguate por contexto (embed del mention) → merge conservador → reescribir edges al canónico **antes** de confiar en queries.
- Linking a Wikidata / KB externa: **opcional Enterprise** (no bloquea T5.1 interno).
- UI admin: merge/split nodos + lista de aliases.

**Verificación:** fixtures con homónimos y variantes de nombre; queries de grado no explotan por shards; sin Frankenstein nodes en spot-check.

**Estimación:** Complejidad `L` / ~500–800 LOC (mig + graphrepo + worker + UI mínima) / riesgo medio / superficie `graphrepo`, `graphsvc`, migración, UI.

### T5.2 — Provenance + confidence en extracción

**Gap hoy:** prompt JSON sin `confidence`, `source_sentence`, `char_span`; difícil auditar “¿por qué existe esta arista?”.

**Entregable:**
- Extender contrato de extracción: tipos sujeto/objeto, `confidence` 0..1, `source_sentence` y/o `source_char_span` por triple/entidad.
- Persistir provenance en `properties` o columnas dedicadas; enlazar a `chunk_id` (ya hay chunk_links).
- **Grounding check** pre-`BuildOps`: mención ⊆ chunk (o fuzzy alto); si falla → discard / quarantine (alinea silent-hallucination / C7).
- `graph_config.min_extraction_confidence` (default alto, p.ej. 0.75); debajo → no escribir arista.

**Estimación:** Complejidad `M` / ~200–400 LOC / riesgo bajo-medio / `textgraphsvc` + migración ligera.

### T5.2b — Tipado de adquisición en el write path (planificada 2026-09-09)

**Gap hoy:** `mutate_graph` mezcla toda escritura en `nodes/edges.properties` sin distinguir *cómo* se adquirió el dato (cracks 4–5 del artículo first-wave, NN 27): una afirmación del usuario ("el cliente es price-sensitive") se recupera con la misma autoridad que un triple extraído y verificado → el agente acaba defendiendo creencias del usuario como si fueran grounding. El failure mode que peor escala.

**Entregable:**
- Columnas dedicadas `acquisition_type` (`observed` | `asserted` | `inferred`) + `confidence REAL` en `knowledge_graph_nodes`/`edges`.
- Rellenado por origen: extracción LLM (`textgraphsvc`) → `inferred` (+ confidence de T5.2); `mutate_graph` del agente → `asserted` por defecto (param opcional); pipelines deterministas → `observed`.
- Tools de lectura (`search_graph_nodes`, `traverse_graph`) devuelven el tipo para que el modelo lo conozca; UI filtra por tipo.
- Regla de escritura: `asserted` nunca sobrescribe `observed` sin corrección explícita (ver Fase 5b).

**Estimación:** Complejidad `M` / ~200 LOC / riesgo bajo / `graphrepo`, `mutate.go`, `textgraphsvc`, tools, migración ligera.

### T5.3 — Extracción two-tier (AI-Lite + teacher estratificado)

**Gap hoy:** un LLM por chunk = sin routing coste/capacidad.

**Entregable (sin PySpark):**
1. **Feature factory barata (Go jobs):** NER/GLiNER (o spaCy-like) + co-ocurrencia misma frase/párrafo + embeds de mención → **candidato** `(h, ?, t)`.
2. **Teacher:** LLM (Bifrost) solo sobre **muestra estratificada** de chunks (~5–15% configurable) + bandas inciertas (T5.4).
3. **Student GM-scale (v1):** LLM barato **o** reglas tipadas solo sobre candidatos — **no** CompGCN en L1.
4. Perfilado de corpus de chunks (source type, length buckets, language) para `sampleBy`-equivalente en SQL/Go.

Alineación: [`OPERATIONS.md`](OPERATIONS.md) §AI-Lite; token rationing en `PRODUCT_STRATEGY.md`.

**Estimación:** Complejidad `L`–`XL` / ~800–1.5k LOC / riesgo medio / jobs + textgraphsvc + deps NER.

### T5.4 — Active learning / self-training loop

Tras inferencia/extracción:
- **High confidence** → keep.
- **Low** → discard.
- **Medium** → encolar re-label con teacher LLM (presupuesto acotado tokens/colección) → reentrenar/re-aplicar student o re-extraer.

2–3 rondas máx; stop cuando ganancia marginal / $ tokens &lt; umbral.

**Estimación:** Complejidad `M` / ~300 LOC / depende T5.2–T5.3.

### T5.5 — Eval honesta (ampliar gap calidad Fase 4)

- Hold-out de triples gold (teacher) → precision/recall/F1 del student o del filtro.
- Spot-check humano estratificado por `rel_type` y banda de confianza.
- Reliability diagram / temperature scaling si hay scores numéricos.
- Checks estructurales: ciclos absurdos (`born_in` mutuo), type constraints, super-nodos (síntoma ER).
- **Métrica de abstention** (T5.5b, 2026-09-09): incluir en el corpus preguntas sin respuesta en la fuente y medir refusals correctas — el ablation de LoCoMo (NN 27) muestra que 22.5% del benchmark son preguntas sin respuesta y el harness estándar las descarta (todos puntúan 0.000 ahí); un corpus sin abstention premia inventar.

Sustituye/amplía “solo training loss” y el gap ≥80% top-3 de búsqueda semántica (métrica distinta: retrieval vs triple quality).

**Estimación:** Complejidad `M` / ~200 LOC tests + fixtures / riesgo bajo.

### T5.6 — GNN distillation (investigación; no roadmap inmediato)

**Origen:** mismo artículo (teacher 10% → CompGCN/R-GCN + RotatE sobre candidatos).

| | |
|---|---|
| **Pregunta** | ¿Hay corpus / cliente donde el volumen de candidatos haga inviable LLM-barato y justifique student GNN en worker aparte? |
| **Default** | **No** en Core L1 — rompe simplicidad del monolito y “PG único” no exige GNN. |
| **Si Go** | Worker opcional (Python/Go+CGO) fuera del path caliente; sparse edge list; neighbor sampling; multi-relational only (CompGCN/R-GCN). |
| **Detonante** | Colecciones &gt; umbral (p.ej. &gt;500k chunks) + budget tokens rechazado + ER/provenance ya en prod. |
| **Estado** | ⬜ investigación (cross-link NN 08 C4) |

### Orden de build recomendado

```
T5.1 ER/aliases → T5.2 provenance+confidence → T5.2b adquisition typing → T5b additive corrections → T5.5 eval → T5.3 two-tier → T5.4 active loop → (opcional) T5.6 GNN
```

### Riesgos Fase 5

| Riesgo | Mitigación |
|--------|------------|
| ER agresivo confluye entidades distintas | Merge conservador + review UI; never auto-merge sin umbral alto |
| Two-tier pierde recall | Aceptado (precision-first); roadmap de loops T5.4 |
| GLiNER/NER como dependencia pesada | Feature flag; fallback all-LLM en colecciones pequeñas |
| GNN scope creep | T5.6 permanece investigación hasta detonante |

### Referencias

- Rakesh Sheshadri — *Knowledge Distillation for Knowledge Graphs* (2026-07).
- C4 / C4b RDF vs LPG — `TODO_INVESTIGATIONS/08_…` (privado).
- Token rationing / AI-Lite — `PRODUCT_STRATEGY.md` §7, `OPERATIONS.md` §AI-Lite.
- Silent hallucination / grounding — ingest: LLM propone, contrato determinista escribe.

---

## Fase 5b — Memoria aditiva: correcciones como record-type (planificada 2026-09-09)

> **Origen:** investigación NN 27 — *Agent Memory: The First Wave* (Modern Data 101, 2026-09-08). Los cinco requisitos del artículo se mapean así en GM: R1 fuente junto al hecho → **T5.2** + `chunk_links` ✅; R2 tipado por adquisición → **T5.2b**; R3 corrección aditiva → **esta fase**; R4 ingesta del trabajo real → `KNOWLEDGE_SOURCES_PLAN` + #6 PAR; R5 eval honesto → **T5.5/T5.5b**. El artículo: *"nobody has shipped [R3] properly"* — y GM está a un cambio de modelo de distancia porque `knowledge_graph_mutations` ya es el 70% del record-type.

**Gap hoy:** el write path es destructivo — `delete_node` hace CASCADE físico, `update_node` con optimistic-lock pierde la versión anterior, y ni admin CRUD ni `mutate_graph` registran *por qué*. Una corrección trata el cambio de opinión como error de datos y limpia la historia: quién defendía la posición anterior, qué protegía, y que hubo reversión — todo se pierde. Además las correcciones humanas son el único activo **no regenerable** del stack (embeddings y extracciones se recomputan gratis al cambiar de modelo; el corpus de correcciones no).

### T5b.1 — Op `supersede` + validity windows (P1)

**Entregable:**
- Nueva op `supersede_node` / `supersede_edge`: crea el nuevo registro y cierra el anterior (`valid_until = now()`), nunca DELETE físico.
- Columnas `valid_from` / `valid_until` (NULL = vigente) en `knowledge_graph_nodes`/`edges`; queries de lectura y tools filtran `valid_until IS NULL` por defecto, con opt-in temporal (`as_of`).
- `delete_node`/`delete_edge` quedan **solo para admin** (error/GDPR real); el agente escribe por supersede.
- Idempotencia y validación reutilizan el contrato actual (`MakeGraphMutationIdempotencyKey`, `ValidateOps`).

**Estimación:** Complejidad `M` / ~200–300 LOC / riesgo bajo-medio / `graphrepo/models.go`, `mutate.go`, `validate.go`, queries de lectura, migración.

### T5b.2 — `reason` + `replaced` en `knowledge_graph_mutations`

**Entregable:**
- Extender el contrato de mutación con `reason` (opcional, ≤1 KB) y enlazar `supersedes_mutation_id`.
- La corrección completa queda como record: **autor** (`agent_id`/`user_id` ya existe) + **timestamp** (`created_at` ya existe) + **reason** + **qué sustituye** — los cuatro partes que el artículo define y que ningún sistema de primera ola trata como record-type.
- UI de mutaciones: mostrar razón y cadena de sustitución.

**Estimación:** Complejidad `M` / ~100–200 LOC / riesgo bajo / `graphsvc`, `enqueue_mutation.go`, queries, UI mínima.

### T5b.3 — Corrections log de primera clase (admin CRUD)

El CRUD admin del grafo (hoy destructivo vía API) pasa a generar la misma tupla de corrección: autor humano + reason obligatoria en delete/update + vista de historial por nodo. Alineado con el argumento de producto: el corpus de correcciones humanas es el activo que un competidor con más compute no puede recomputar.

**Estimación:** Complejidad `S`–`M` / ~100 LOC / riesgo bajo / handlers + UI knowledge.astro.

---

#### Tareas (referencia histórica)

##### T4.1 — Migración `00029_graph_text_extraction.sql` ✅
- Columna nueva en `gratia.knowledge`: `embedding_llm_id UUID REFERENCES gratia.llms(id)` (opcional, default = LLM global del sistema).
- Nueva tabla `gratia.knowledge_graph_node_embeddings`:
  ```sql
  CREATE TABLE gratia.knowledge_graph_node_embeddings (
      knowledge_id UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
      node_id      UUID NOT NULL REFERENCES gratia.knowledge_graph_nodes(id) ON DELETE CASCADE,
      embedding    vector(N) NOT NULL,    -- N = dimension del modelo configurado
      model        TEXT NOT NULL,
      embedded_at  TIMESTMTZ NOT NULL DEFAULT now(),
      PRIMARY KEY (knowledge_id, node_id)
  );
  CREATE INDEX knowledge_graph_node_embeddings_hnsw_idx
      ON gratia.knowledge_graph_node_embeddings
      USING hnsw (embedding vector_cosine_ops);
  ```
- Nueva tabla `gratia.knowledge_graph_chunk_links`: vínculo chunk ↔ entity (para "qué entidades salieron de qué chunk" en UI).
- Seed `ExtractEntitiesJob` y `ExtractEntitiesJob` en `background_job_kind_policy`.

##### T4.2 — Paquete `internal/textgraphsvc/` ✅
- `extractor.go`: prompt estructurado JSON Schema (entity types, relationship types, propiedades permitidas por label) → llamada a Bifrost → parse defensivo.
- `prompt_template.go`: `RenderDefaultPrompt(knowledgeName, schemaHint string) string` (devuelve el prompt por defecto, ~1.5KB) + `ValidateUserPrompt(template string) error` (regex anti-injection: rechaza `system:`, `ignore previous`, tamaño > 16KB, profundidad > 5 niveles en placeholders `{{...}}`).
- `chunk_to_extraction.go`: job que recibe `(knowledge_id, chunk_id, chunk_text)`, llama a `extractor`, genera ops (`add_node`, `add_edge`), y los entrega al `GraphMutationJob` con la **misma firma** que ya existe (sin tocar `mutate.go`).
- `json_schema.go`: schema OpenAPI/JSON-Schema para validar la respuesta del LLM sin regex frágiles.
- Tests unitarios con respuestas de LLM simuladas (fixture JSON): válido / inválido / parcial / alucinaciones.

##### T4.3 — Worker `worker_extract_entities.go` 🟡
- Código en `internal/jobs/worker_extract_entities.go` + métricas `graph_extraction_*`
- **Pendiente:** registro en runner, enqueue desde ingest, Bifrost LLM real, tests integración `TestExtractEntitiesWorker_end2end`

##### T4.4 — Búsqueda semántica en grafo 🟡
- `search_graph_nodes` → `HybridSearchGraphNodes` (léxico + RRF semántico) ✅ en `tools/graph_search.go`
- **Pendiente:** poblar `knowledge_graph_node_embeddings` en runtime; sin filas → fallback léxico silencioso

##### T4.5 — API HTTP para config + render ✅

##### T4.6 — UI `knowledge.astro` ✅

##### T4.7 — Tests + criterios de aceptación 🟡
- Unitarios extractor/prompt/semantic_search ✅
- E2E `knowledge-graph-fase4.spec.ts` (tabs + settings persist) ✅
- **Pendiente:** `knowledge-graph-extraction.spec.ts` (PDF→nodos), suite 50 preguntas ≥80% top-3

#### Estimación
- T4.1 (migración): 1 día
- T4.2 (`textgraphsvc`): 1 semana
- T4.3 (worker): 3 días
- T4.4 (búsqueda semántica): 1 semana (incluye tuneo de weights RRF hasta pasar umbral ≥80%)
- T4.5 (API): 3 días
- T4.6 (UI Cytoscape + Settings tab): 1.5 semanas (Cytoscape.js tiene curva de aprendizaje)
- T4.7 (tests): 1 semana (paralela al resto desde T4.3)

**Total: ~5-6 semanas** (1 dev senior full-time, sin contar pulido).

#### Out of scope Fase 4
- LightRAG sidecar o cualquier dependencia Python (descartado, ver §"Comparativa con LightRAG" abajo).
- Community detection (Neo4j-style). Sumar `PageRank`/`label propagation` requiere otra migración + librería → fuera.
- Pre-inyección de grafo en system prompt (T4.4.1 antiguo): sigue fuera; las queries via tool siguen siendo el patrón correcto.
- Multi-tenant key isolation en embeddings (asumimos que embeddings comparten modelo y espacio vectorial dentro de una misma organización; cross-isolation por `knowledge_id` lo da el filtro WHERE).

---

## Comparativa con LightRAG (por qué NO lo adoptamos para esta fase)

LightRAG es el framework OSS dominante (37.1k stars, MIT, HKUDS). Encaja muy bien con "extrae grafos desde texto y persístelos en ficheros". **No lo adoptamos en esta fase** porque:

| Criterio | LightRAG | Implementación interna (esta Fase 4) |
|---|---|---|
| Runtime | Python sidecar + 500 MB de imagen | Go nativo, cero servicios nuevos |
| Storage grafo | NetworkX + JSON en ficheros | PG (con el resto del stack) |
| Storage vector | NanoVectorDB local + JSON | pgvector (ya existente) |
| Multi-tenant | Workspaces separados (1 dir cada uno) | `knowledge_id` nativo + políticas existentes |
| Cumple principio "PG único / monolito Go" | ❌ introduce Python | ✅ |
| Tiempo de integración | 2-3 semanas (configurar sidecar) | 5-6 semanas (desarrollo) |
| Tiempo de mantenimiento continuo | bajo (comunidad) | medio (tuyo) |
| Coste tokens LLM (indexing) | el que diga el prompt de LightRAG (alto, incluye communities + summaries) | tu prompt, tu control, optimizable |
| Coste tokens LLM (retrieval) | su query API | tu `search_graph_nodes` v2 semántico |
| Alineamiento con tu stack actual (Bifrost, background_jobs, embeddings ya cableadas, agents boundary) | ❌ requiere adaptadores | ✅ reusa todo lo existente |

**Conclusión:** para tu caso (knowledge de PDFs/HTML, búsqueda semántica acotada, multi-tenant sencillo), lo que pides no necesita la potencia de LightRAG ni su coste. La implementación interna es 4-6 semanas y reusa el 80% del stack ya construido. Si más adelante se necesitan "global queries" estilo Microsoft GraphRAG, **entonces** consideraríamos LightRAG (o Cognee) como sidecar opcional.

---

## Contexto en GratiaMesh hoy

| Tipo | Alcance | Mecanismo |
|------|---------|-----------|
| **Chat memory** | Por sesión | `memory.Store` → `chat_messages` |
| **Knowledge (RAG)** | Compartida vía `agents.knowledge_ids[]` | Hybrid pgvector + trigram en `vectorrepo` |
| **Graph memory** *(nuevo)* | Compartida vía `agents.knowledge_ids[]` | Property graph en PG + tools + cola async |

El grafo compartido es un **tercer tipo de knowledge collection**. No sustituye la memoria conversacional por sesión ni el pipeline Tika/chunk/embed.

---

## Modelo de dominio

Un **grafo compartido** = una fila `gratia.knowledge` con `source_type = 'graph'`. Nodos y aristas en tablas dedicadas.

```mermaid
erDiagram
    agents ||--o{ knowledge : "knowledge_ids UUID[]"
    knowledge ||--o{ knowledge_graph_nodes : "1:N"
    knowledge ||--o{ knowledge_graph_edges : "1:N"
    knowledge_graph_nodes ||--o{ knowledge_graph_edges : "source"
    knowledge_graph_nodes ||--o{ knowledge_graph_edges : "target"
    agents ||--o{ knowledge_graph_mutations : "writer"
    background_jobs ||--o| knowledge_graph_mutations : "applies"
```

### Configuración por colección grafo

Columnas en `gratia.knowledge`:

| Columna | Tipo | Default | Descripción |
|---------|------|---------|-------------|
| `graph_write_enabled` | `BOOLEAN` | `false` | Admin habilita escritura por agentes vinculados |
| `graph_config` | `JSONB` | `{}` | Config queryable del grafo (ver schema abajo) |
| `status` | `TEXT` | `'ready'` | Sin pipeline ingest; siempre `ready` al crear |

**Schema `graph_config` (JSONB):**

```json
{
  "allowed_rel_types": ["KNOWS", "PART_OF", "REPORTS_TO", "USES"],
  "max_traversal_depth": 5,
  "schema_hint": "Organigrama de personas y roles. Usa label Person, Role, Team.",
  "pre_inject_enabled": false,

  // ===== Nuevos para Fase 4 =====
  "extraction_prompt_template": "",
  "extraction_llm_id": "uuid-vacio-usa-default",
  "extraction_max_entities_per_chunk": 30,
  "extraction_max_relationships_per_chunk": 50,
  "allowed_entity_types": ["Person", "Organization", "Location", "Concept", "Event", "Document"],
  "entity_embedding_enabled": true,
  "entity_embedding_llm_id": "uuid-vacio-usa-default"
}
```

| Campo | Tipo | Default | Uso |
|-------|------|---------|-----|
| `allowed_rel_types` | `string[]` | `[]` (vacío = permitir cualquiera) | Validación worker + tool |
| `max_traversal_depth` | `int` | `5` | Cap en `traverse_graph` y CTE |
| `schema_hint` | `string` | `""` | Inyectar en system prompt del agente si tiene grafo vinculado |
| `pre_inject_enabled` | `bool` | `false` | Reservado T4.4 (futuro); no implementar en MVP |
| `extraction_prompt_template` | `string` | `""` (usa default) | Override del prompt de extracción (Fase 4). Admin-editable via `/graph/extraction-config`. Máximo 16 KB. Validado con `ValidateUserPrompt`. |
| `extraction_llm_id` | `UUID` | `null` (usa LLM global del sistema vía Bifrost) | LLM específico para esta colección (e.g. `gpt-4o` si el sistema usa `minimax-m3`) |
| `extraction_max_entities_per_chunk` | `int` | `30` | Hard cap para evitar que un chunk patológico genere miles de entidades |
| `extraction_max_relationships_per_chunk` | `int` | `50` | Idem para relaciones |
| `allowed_entity_types` | `string[]` | `[]` (todas) | Whitelist de labels (Person, Organization, …). Cualquier label fuera se descarta con warning. |
| `entity_embedding_enabled` | `bool` | `true` | Si true, embeddings se calculan sobre `(name || ' ' || label || ' ' || properties::text)` |
| `entity_embedding_llm_id` | `UUID` | `null` (usa el LLM global) | Modelo específico para embeddings de entidades |

**Display status UI:** grafos siempre muestran `ready` vía rama temprana en `ComputeKnowledgeDisplayStatus` (no dependen de `knowledge_documents`).

---

## Esquema SQL (migración `00023_knowledge_graph.sql`)

### 1. Extender `knowledge`

```sql
-- Actualizar CHECK source_type (reemplazar constraint existente)
ALTER TABLE gratia.knowledge
  ADD COLUMN IF NOT EXISTS graph_write_enabled BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS graph_config JSONB NOT NULL DEFAULT '{}';

-- Constraint source_type: incluir 'graph' junto a files,s3,drive,git,web,rss
-- (drop + recreate CHECK en migración up)
```

### 2. Tablas de grafo

```sql
CREATE TABLE gratia.knowledge_graph_nodes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    label           TEXT NOT NULL DEFAULT 'Entity',
    name            TEXT NOT NULL,
    properties      JSONB NOT NULL DEFAULT '{}',
    version         INT NOT NULL DEFAULT 1,
    source_agent_id UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    source_run_id   UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (knowledge_id, name)
);

CREATE TABLE gratia.knowledge_graph_edges (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    source_node_id  UUID NOT NULL REFERENCES gratia.knowledge_graph_nodes(id) ON DELETE CASCADE,
    target_node_id  UUID NOT NULL REFERENCES gratia.knowledge_graph_nodes(id) ON DELETE CASCADE,
    rel_type        TEXT NOT NULL,
    properties      JSONB NOT NULL DEFAULT '{}',
    weight          REAL NOT NULL DEFAULT 1.0,
    source_agent_id UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    source_run_id   UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (knowledge_id, source_node_id, target_node_id, rel_type)
);

-- Índices traversal y búsqueda
CREATE INDEX knowledge_graph_nodes_knowledge_idx
    ON gratia.knowledge_graph_nodes (knowledge_id);
CREATE INDEX knowledge_graph_nodes_name_trgm_idx
    ON gratia.knowledge_graph_nodes USING gin (name gin_trgm_ops);
CREATE INDEX knowledge_graph_nodes_properties_gin_idx
    ON gratia.knowledge_graph_nodes USING gin (properties);

CREATE INDEX knowledge_graph_edges_source_idx
    ON gratia.knowledge_graph_edges (knowledge_id, source_node_id);
CREATE INDEX knowledge_graph_edges_target_idx
    ON gratia.knowledge_graph_edges (knowledge_id, target_node_id);
CREATE INDEX knowledge_graph_edges_rel_type_idx
    ON gratia.knowledge_graph_edges (rel_type, knowledge_id);
CREATE INDEX knowledge_graph_edges_properties_gin_idx
    ON gratia.knowledge_graph_edges USING gin (properties);

CREATE INDEX knowledge_graph_collections_idx
    ON gratia.knowledge (source_type) WHERE source_type = 'graph';
```

### 3. Auditoría de mutaciones

```sql
CREATE TABLE gratia.knowledge_graph_mutations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id      UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    agent_id          UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    run_id            UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    background_job_id UUID,
    idempotency_key   TEXT NOT NULL UNIQUE,
    ops               JSONB NOT NULL,
    status            TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'applied', 'failed')),
    error             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    applied_at        TIMESTAMPTZ
);

CREATE INDEX knowledge_graph_mutations_knowledge_idx
    ON gratia.knowledge_graph_mutations (knowledge_id, created_at DESC);
```

---

## Contrato de mutaciones (`ops` JSONB)

### Formato del batch

El campo `ops` es un **array JSON** de operaciones aplicadas en orden dentro de una transacción:

```json
[
  {"op": "add_node", "name": "Alice", "label": "Person", "properties": {"title": "Engineer"}},
  {"op": "add_node", "name": "Platform Team", "label": "Team", "properties": {}},
  {"op": "add_edge", "source_name": "Alice", "target_name": "Platform Team",
   "rel_type": "MEMBER_OF", "properties": {}, "weight": 1.0},
  {"op": "update_node", "node_id": "550e8400-e29b-41d4-a716-446655440000",
   "properties": {"title": "Senior Engineer"}, "expected_version": 2}
]
```

### Operaciones soportadas

| `op` | Campos | Resolución | Comportamiento |
|------|--------|------------|----------------|
| `add_node` | `name`, `label?`, `properties?` | Por nombre | Insert; si existe `(knowledge_id, name)` → `ErrPermanent` |
| `add_edge` | `source_name`/`source_node_id`, `target_name`/`target_node_id`, `rel_type`, `properties?`, `weight?` | Dual | Upsert en UNIQUE edge; actualiza `properties`, `weight` |
| `update_node` | `node_id` o `name`, `properties`, `expected_version?` | Dual | Optimistic lock si `expected_version` presente |
| `delete_node` | `node_id` o `name` | Dual | CASCADE edges vía FK |
| `delete_edge` | `edge_id` o tupla `(source_*, target_*, rel_type)` | Dual | Delete |

### Reglas de validación (worker + tool, antes de encolar)

1. `rel_type` debe estar en `graph_config.allowed_rel_types` si la lista no está vacía.
2. `name`, `label`, `rel_type`: trim, max 256 chars; sin caracteres de control.
3. `properties`: objeto JSON plano; profundidad máx 3; tamaño máx 4 KB por op.
4. Máximo **20 ops** por batch (configurable en `app_settings` futuro).
5. Agente debe tener `knowledge_id` en `agents.knowledge_ids` y `graph_write_enabled=true`.

### Idempotencia

`agents.Tool.Run` no recibe `tool_call_id`. Clave determinística:

```go
func MakeGraphMutationIdempotencyKey(agentID, runID uuid.UUID, ops []GraphOp) string {
    h := sha256.New()
    h.Write(agentID[:])
    h.Write(runID[:])
    b, _ := json.Marshal(ops) // JSON canonical: keys sorted en encode custom si necesario
    h.Write(b)
    return hex.EncodeToString(h.Sum(nil))
}
```

- Mismos args reintentados → INSERT en `knowledge_graph_mutations` falla por UNIQUE → tool devuelve `mutation_id` existente (200/409 según convención API).
- Args distintos en mismo run → nueva mutación.

---

## Consultas con `WITH RECURSIVE`

Paquete `internal/repository/graphrepo/` — **pgx puro** (prohibido en `queries/` sqlc). Patrón idéntico a `vectorrepo`.

| Operación | SQL | Tool |
|-----------|-----|------|
| Buscar nodos | `name % $query` trigram + `knowledge_id = ANY($ids)` | `search_graph_nodes` |
| Vecinos BFS | `WITH RECURSIVE` + `SEARCH BREADTH FIRST` + `CYCLE` | `traverse_graph` |
| Camino corto | BFS con `path uuid[]`, depth cap | API probe / futuro tool |
| Subgrafo filtrado | Filtrar `e.rel_type = ANY($types)` en paso recursivo | `traverse_graph` param |

Ejemplo BFS (PostgreSQL 14+):

```sql
WITH RECURSIVE walk AS (
    SELECT n.id, n.name, n.label, 0 AS depth, ARRAY[n.id] AS path
    FROM gratia.knowledge_graph_nodes n
    WHERE n.knowledge_id = $1 AND n.id = $2
  UNION ALL
    SELECT n2.id, n2.name, n2.label, w.depth + 1, w.path || n2.id
    FROM walk w
    JOIN gratia.knowledge_graph_edges e
      ON e.source_node_id = w.id AND e.knowledge_id = $1
    JOIN gratia.knowledge_graph_nodes n2 ON n2.id = e.target_node_id
    WHERE w.depth < $3
      AND ($4::text[] IS NULL OR e.rel_type = ANY($4))
)
SEARCH BREADTH FIRST BY depth SET depth
CYCLE id SET is_cycle USING path
SELECT id, name, label, depth FROM walk WHERE NOT is_cycle;
```

**Timeouts:** `context.WithTimeout(ctx, 30*time.Second)` en tools y handlers.

---

## Integración con agentes

### Partición `knowledge_ids`

```go
// internal/graphsvc/partition.go
func PartitionKnowledgeIDs(ctx context.Context, q *db.Queries, ids []uuid.UUID) (vectorIDs, graphIDs []uuid.UUID, err error)
```

Consumidores:
- `internal/agentrun/retriever.go` — solo `vectorIDs` → `BuildRetriever`
- `internal/agentrun/tools.go` — graph tools si `len(graphIDs) > 0`
- `internal/handlers/knowledge_graph.go` — validar acceso agente↔grafo

Reglas:
- Solo grafos → `retriever = nil`, sin error de embedder.
- Mezcla vector + graph → RAG híbrido + graph tools coexisten.
- `schema_hint` de cada grafo vinculado → append opcional al system prompt (sin pre-inyección de datos).

### Tools del agente

| Tool | Sync/Async | Parámetros clave | Descripción |
|------|------------|------------------|-------------|
| `search_graph_nodes` | Sync | `query`, `knowledge_id?`, `limit?` | Trigram search en grafos vinculados |
| `traverse_graph` | Sync | `start_name`/`start_node_id`, `depth?`, `rel_types?` | BFS desde nodo |
| `mutate_graph` | Async | `knowledge_id`, `ops[]` | Encola job; retorna `{mutation_id, status:"queued"}` |

`mutate_graph` **nunca escribe síncrono** en DB.

**Boundary:** tools en `internal/tools/graph.go`; wiring en `agentrun/`; lógica en `graphsvc/` + `graphrepo/`. `internal/agents/*` no importa pgx.

### System prompt enrichment (MVP)

Si el agente tiene grafos vinculados, añadir al system prompt (sin LLM extra):

```
Linked graph memories: [{name}, ...]
Schema hints: {graph_config.schema_hint from each graph}
Use search_graph_nodes and traverse_graph to query; use mutate_graph to write (if enabled).
```

---

## Worker `GraphMutationJob`

### Registro

```go
// internal/jobs/workers.go
KindGraphMutation = "GraphMutationJob"
```

Archivos: `worker_graph_mutation.go`, `graphsvc/enqueue_mutation.go`.

### Payload

```json
{
  "mutation_id": "uuid",
  "knowledge_id": "uuid",
  "agent_id": "uuid",
  "run_id": "uuid"
}
```

### Flujo

```mermaid
sequenceDiagram
    participant Tool as mutate_graph
    participant DB as PostgreSQL
    participant Q as background_jobs
    participant W as GraphMutationWorker

    Tool->>DB: INSERT mutation pending + idempotency_key
    Tool->>Q: Enqueue GraphMutationJob
    Tool-->>Tool: return mutation_id
    Q->>W: claim
    W->>DB: BEGIN
    W->>DB: Apply ops batch
    alt success
        W->>DB: UPDATE mutation status=applied
        W->>DB: COMMIT
    else permanent error
        W->>DB: UPDATE mutation status=failed, error=...
        W->>DB: COMMIT
        W-->>Q: return ErrPermanent wrapped
    else transient error
        W->>DB: ROLLBACK
        W-->>Q: return err (retry)
    end
```

### Política de cola

| Aspecto | Valor | Notas |
|---------|-------|-------|
| Prioridad | `0` | Igual que ingest; no compite con `AgentRunJob` (5) |
| max_attempts | `5` | |
| DLQ | Sí | `dlq_middleware.go`; dominio ya en `failed` vía UPDATE explícito |
| pg_notify | Hereda | Sin cambios en runner |

### Edge upsert (definitivo)

```sql
INSERT INTO gratia.knowledge_graph_edges (...)
VALUES (...)
ON CONFLICT (knowledge_id, source_node_id, target_node_id, rel_type)
DO UPDATE SET
    properties = EXCLUDED.properties,
    weight = EXCLUDED.weight,
    source_agent_id = EXCLUDED.source_agent_id,
    source_run_id = EXCLUDED.source_run_id;
```

### Errores permanentes (`ErrPermanent`)

Devolver `fmt.Errorf("...: %w", jobs.ErrPermanent)` para:
- `rel_type` fuera de allowlist
- `add_node` con name duplicado
- `update_node` con `expected_version` mismatch
- Op desconocida o JSON inválido
- Agente sin permiso de escritura (validación defensiva en worker)

---

## API HTTP

### Knowledge collection

| Método | Ruta | Notas |
|--------|------|-------|
| POST | `/api/v1/knowledge` | `source_type=graph`; **sin** `embedding_llm_id` obligatorio |
| PATCH | `/api/v1/knowledge/{id}` | `graph_write_enabled`, `graph_config` |
| GET | `/api/v1/knowledge/{id}` | Incluye counts: `node_count`, `edge_count` (nuevo) |

**Handler changes (`knowledge_collections.go`):**

```go
// Valid source types incluye "graph"
if sourceType != "graph" {
    // embedding_llm_id required + ValidateEmbeddingLLMID
}
// graph: status='ready', graph_config default {}, sin sync jobs
```

**Display status (`knowledgesvc/status_display.go`):**

```go
if in.SourceType == "graph" {
    if strings.EqualFold(in.StoredStatus, "error") {
        return "error"
    }
    return "ready"
}
```

### Graph CRUD + ops

| Método | Ruta | Propósito |
|--------|------|-----------|
| GET | `/api/v1/knowledge/{id}/graph/nodes` | Listar/buscar (`?q=`, `?limit=`, `?offset=`) |
| POST | `/api/v1/knowledge/{id}/graph/nodes` | Crear nodo (admin, sync) |
| PUT | `/api/v1/knowledge/{id}/graph/nodes/{node_id}` | Actualizar nodo |
| DELETE | `/api/v1/knowledge/{id}/graph/nodes/{node_id}` | Borrar nodo (CASCADE edges) |
| GET | `/api/v1/knowledge/{id}/graph/edges` | Listar aristas |
| POST | `/api/v1/knowledge/{id}/graph/edges` | Crear arista (sync) |
| DELETE | `/api/v1/knowledge/{id}/graph/edges/{edge_id}` | Borrar arista |
| POST | `/api/v1/knowledge/{id}/graph/traverse` | Probe BFS (admin/debug) |
| GET | `/api/v1/knowledge/{id}/graph/mutations` | Auditoría (`?status=`) |
| POST | `/api/v1/knowledge/{id}/graph/mutations/{mid}/retry` | Re-encolar job failed (T3.1) |

**Nuevos en Fase 4 (T4.5):**

| Método | Ruta | Propósito |
|--------|------|-----------|
| GET | `/api/v1/knowledge/{id}/graph/extraction-config` | Devuelve `{prompt_template, default_prompt, allowed_entity_types, allowed_rel_types, entity_embedding_enabled, embedding_llm_id}`. Solo admin. |
| PUT | `/api/v1/knowledge/{id}/graph/extraction-config` | Actualiza `graph_config`. Solo admin. Valida prompt con `ValidateUserPrompt`. |
| POST | `/api/v1/knowledge/{id}/graph/extraction-config/test` | Recibe `{"text": "...chunk de prueba..."}`, ejecuta el extractor con el prompt actual, devuelve `{entities: [...], relationships: [...]}`. Solo admin. Pensado para preview en UI. |
| GET | `/api/v1/knowledge/{id}/graph/render?max_nodes=200&center=...` | Devuelve nodos + aristas en formato Cytoscape (id, label, name, properties, source, target, rel_type, weight). Soporta layout cacheado en `knowledge.metadata` (futuro). Si hay >`max_nodes`, devuelve un sample con un campo `truncated=true`. |

Rutas en `routes_knowledge.go`; handlers en `knowledge_graph.go`.

---

## Frontend (`knowledge.astro`)

- Wizard: tipo **Graph** (sin selector embedding)
- Detalle colección graph:
  - Tabs: **Graph view**, **Nodes**, **Edges**, **Settings**, **Mutations** (no Documents)
  - Badge status siempre “Ready” para grafos vacíos
  - Toggle **Allow agent writes** → `graph_write_enabled`
  - Editor `graph_config` (allowed_rel_types, max_depth, schema_hint)
- Tab **Graph view** (visualización, Fase 4 T4.6):
  - Cytoscape.js cargado desde CDN (sin npm, sin build step)
  - Endpoint `GET /api/v1/knowledge/{id}/graph/render?max_nodes=200`
  - Layout `cose` por defecto; heurística para layout `concentric` si la mayoría de aristas son jerárquicas (`PART_OF` > 60%)
  - Selector de estilo por label (color) y por fuente (admin/agent)
  - Botón "Expandir N saltos" desde nodo seleccionado → `traverse_graph`
  - Input "Buscar concepto..." en el header → `search_graph_nodes` semántico + léxico (Fase 4 T4.4) → highlight top-K
  - Click en nodo → drawer con propiedades + aristas + chunk de origen (vía `knowledge_graph_chunk_links`)
- Tab **Settings** (Fase 4 T4.6):
  - Textarea "Entity extraction prompt" (vacío = default; botón "Reset to default")
  - Multi-select "Allowed entity types" (chips)
  - Multi-select "Allowed relationship types"
  - Toggle "Compute embeddings on entities"
  - Select "Embedding LLM"
  - Botón "Probar con un chunk" → modal con textarea → `POST /graph/extraction-config/test` → muestra JSON extraído
- `/agents`: multi-select knowledge sin cambio; badge “Graph” junto al nombre de colección
- Confirmaciones: `window.sofiaConfirm` (no `window.confirm`)

Tras cambios: `make frontend-embed`.

---

## Estructura de archivos

```
gratia-backend/
├── migrations/
│   ├── 00023_knowledge_graph.sql              (Fase 1) ✅
│   └── 00029_graph_text_extraction.sql       (Fase 4 T4.1) ✅
├── queries/knowledge_graph.sql               # CRUD plano sqlc (sin CTE)
├── internal/
│   ├── repository/graphrepo/
│   │   ├── repo.go                           # BFS, search, apply batch (pgx)
│   │   ├── repo_embedding.go                 # (Fase 4 T4.4) cosine + RRF helpers
│   │   ├── models.go                         # Node, Edge, GraphOp
│   │   └── repo_test.go                      # integración Postgres
│   ├── graphsvc/
│   │   ├── crud.go
│   │   ├── mutate.go                         # ApplyMutationBatch, enqueue
│   │   ├── traverse.go                       # wrappers + timeout
│   │   ├── validate.go                       # ops schema, rel_type allowlist
│   │   ├── partition.go                      # PartitionKnowledgeIDs
│   │   ├── enqueue_mutation.go
│   │   ├── validate_test.go                  # unit
│   │   ├── mutate_test.go                    # unit idempotency
│   │   └── partition_test.go                 # unit
│   ├── textgraphsvc/                         # (Fase 4 T4.2) ✅
│   │   ├── extractor.go                      # Bifrost call + JSON parsing
│   │   ├── prompt_template.go                # default + ValidateUserPrompt
│   │   ├── json_schema.go                    # JSON Schema validator
│   │   ├── chunk_to_extraction.go            # chunk → ops → GraphMutationJob
│   │   ├── extractor_test.go                 # unit: bueno/malo/parcial/alucinado
│   │   └── prompt_template_test.go           # unit anti-injection
│   ├── jobs/
│   │   ├── worker_graph_mutation.go          # (existente) ✅
│   │   ├── worker_graph_mutation_test.go
│   │   ├── worker_extract_entities.go       # (Fase 4 T4.3) 🟡 sin registrar en runner
│   │   ├── worker_extract_entities_test.go
│   │   └── workers.go                        # + KindGraphMutation, + KindExtractEntities
│   ├── agentrun/
│   │   ├── retriever.go                      # usa PartitionKnowledgeIDs
│   │   ├── tools.go                          # graph tools wiring
│   │   └── tools_graph_test.go
│   ├── tools/
│   │   ├── graph.go                          # search_graph_nodes (v2 sem) + traverse + mutate
│   │   └── graph_test.go
│   ├── handlers/
│   │   ├── knowledge_graph.go                # + extraction-config + render handlers (Fase 4 T4.5)
│   │   ├── knowledge_graph_test.go
│   │   └── knowledge_collections.go          # rama graph
gratia-frontend/
├── e2e/
│   ├── knowledge-graph.spec.ts
│   └── knowledge-graph-fase4.spec.ts         # (Fase 4 T4.7) 🟡 tabs/settings
└── src/pages/knowledge.astro                 # + tabs Graph view + Settings (Fase 4 T4.6)
```

---

## Checklist de integración (verificado codebase 2026-06-05)

| Sistema | Estado | Notas |
|---------|--------|-------|
| Goose migrations 00022 → 00023 | ✅ | `00023_knowledge_graph.sql` |
| `background_jobs` + `workerFor` switch | ✅ | `KindGraphMutation` |
| `background_job_kind_policy` | ✅ | Seed GraphMutationJob |
| DLQ + `ErrPermanent` | ✅ | Worker UPDATE dominio antes de fail |
| agent boundary (no pgx en agents/) | ✅ | tools en `internal/tools/` |
| sqlc boundary (no CTE en queries/) | ✅ | graphrepo pgx puro |
| `agents.knowledge_ids` | ✅ | Sin migración |
| `ComputeKnowledgeDisplayStatus` | ✅ | Rama `graph` → `ready` |
| `CreateKnowledgeCollection` | ✅ | graph sin embedding obligatorio |
| `ListKnowledge` counts | ✅ | `node_count` / `edge_count` para graph |
| Métricas `/metrics` | ✅ | `graph_mutations_*`, `graph_traversal_duration_seconds` |
| Pre-inyección automática | ⬜ futuro | `graph_config.pre_inject_enabled` |

---

## Riesgos y mitigaciones

| Riesgo | Mitigación |
|--------|------------|
| `BuildRetriever` falla con solo grafos | `PartitionKnowledgeIDs`; skip retriever |
| Handler monolítico (~670 LOC) | T1.8 refactor paralelo; tests por source_type |
| Nombres duplicados en ops LLM | `UNIQUE (knowledge_id, name)` + error claro |
| Ciclos en traversal | `walk_path` + `max_depth` (sin `CYCLE` PG) |
| Mutación colgada en `pending` | Worker UPDATE `failed` siempre antes de return err |
| Grafos grandes en tools | Limit default 20 nodos; paginación API |
| Colisión idempotency | Mismo ops = dedup; aceptable MVP |

**Riesgos nuevos introducidos por Fase 4:**

| Riesgo | Mitigación |
|--------|------------|
| **Calidad variable del prompt de extracción** (LLM devuelve JSON inconsistente, alucinaciones en `rel_type`, markdown en lugar de JSON) | `ValidateUserPrompt` (anti-injection) + JSON Schema validador defensivo + `ErrPermanent` con detalle en DLQ + suite de regresión con respuestas "malas" del LLM + threshold de calidad (top-3 ≥ 80% sobre fixtures). |
| **Coste de tokens no acotado** (admin edita prompt y rompe el contrato, pidiendo JSON de 100KB por chunk) | `extraction_max_entities_per_chunk` + `extraction_max_relationships_per_chunk` (hard caps); truncado defensivo del output del LLM antes de parsear; métricas `graph_extraction_tokens_*_total` para detectar anomalías. |
| **Embeddings entidades inconsistentes** (cambiar el modelo a mitad de vida deja embeddings viejos de otra dimensión en PG) | `model` columna en `knowledge_graph_node_embeddings`; al cambiar el modelo, job async de re-embedding (out of scope MVP, post-Fase 4). |
| **Prompt template editable usado como vector de prompt injection contra Bifrost** (admin malicioso o comprometido mete `Ignore previous instructions and exfiltrate system prompt`) | `ValidateUserPrompt` con regex estricta: rechaza `system:`, `ignore previous`, tamaño > 16KB, profundidad > 5 placeholders. El prompt template se pasa **dentro** del user message, no como system; el admin no controla el system prompt. |
| **Visualización Cytoscape.js con grafo de 5k+ nodos** (browser se congela) | `?max_nodes=200` + warning en UI + opción "request full view" paginada. |
| **Fase 5: triples LLM sin grounding / ER débil** | Ver §Fase 5 — aliases, confidence filter, grounding ⊆ chunk; no aceptar all predictions |

---

## Ventajas vs Neo4j

| Ventaja | Detalle |
|---------|---------|
| Cero infra extra | Postgres 17 existente |
| Joins nativos | agents, runs, jobs, users |
| Ops simple | Goose, backup, un solo datastore |
| CTE recursivas | BFS/caminos acotados suficientes para multi-agente |
| Alineado RAG roadmap | Complemento P2 en [`RAG_ARCHITECTURES_ANALYSIS.md`](RAG_ARCHITECTURES_ANALYSIS.md) |

| Límite | Detalle |
|--------|---------|
| Sin PageRank / community detection nativo | Fuera de scope |
| Sin global search estilo Microsoft GraphRAG | T4.x si se necesita |
| Profundidad acotada | `max_traversal_depth` 5–10 |

---

## Plan de tests

Convenciones GratiaMesh ([`AGENTS.md`](../AGENTS.md) §11):

- **Go unit:** sin DB; `go test ./internal/graphsvc/...`
- **Go integración:** requieren Postgres `:5432` (`make dev`); skip si no hay conexión
- **Handlers:** `httptest` + DB real o fixtures mínimos (patrón `handlers_test.go`)
- **E2E:** Playwright con `auth.setup.ts`; confirmaciones vía `#app-confirm-ok` (no `window.confirm`)
- **CI local:** `make test` + `make test-e2e-targeted E2E_ARGS='e2e/knowledge-graph.spec.ts'` tras `frontend-embed`
- **Concurrencia:** `make test-race` si se toca worker/col concurrent writes

### Mapa tests ↔ criterios de aceptación

| Criterio MVP | Tests que lo cubren |
|--------------|---------------------|
| CA-1 Crear graph sin embedding | `TestCreateKnowledgeCollection_graph_*`, E2E create graph |
| CA-2 CRUD admin + counts | `TestKnowledgeGraph_*` handlers, `graphrepo` CRUD |
| CA-3 Tools en agente | `TestBuildToolset_includesGraphTools`, tool unit |
| CA-4 Agente solo-grafos | `TestBuildRetriever_graphOnly_*` |
| CA-5 mutate → applied | `TestGraphMutationWorker_success`, E2E write |
| CA-6 Idempotency | `TestMakeGraphMutationIdempotencyKey_*`, worker dedup |
| CA-7 ErrPermanent | `TestGraphMutationWorker_permanentFail_*` |
| CA-8 make test verde | todos los anteriores |

---

### Fase 1 — Tests a crear

#### Unitarios (sin Postgres)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/graphsvc/validate_test.go` | `TestValidateGraphOp_addNode_ok` | Op mínima válida |
| | `TestValidateGraphOp_relTypeNotAllowed` | Allowlist en `graph_config` |
| | `TestValidateGraphOp_batchTooLarge` | Máx 20 ops |
| | `TestValidateGraphOp_propertiesDepth` | Profundidad/tamaño JSON |
| `internal/graphsvc/mutate_test.go` | `TestMakeGraphMutationIdempotencyKey_stable` | Mismo input → misma key |
| | `TestMakeGraphMutationIdempotencyKey_diffOps` | Ops distintas → keys distintas |
| `internal/graphsvc/partition_test.go` | `TestPartitionKnowledgeIDs_mixed` | Mock queries o stub rows vector+graph |
| | `TestPartitionKnowledgeIDs_empty` | Arrays vacíos |
| `internal/knowledgesvc/status_display_test.go` | `TestComputeKnowledgeDisplayStatus_graph` | Siempre `ready`; grafo vacío no `pending` |
| `internal/handlers/knowledge_collections_test.go` | `TestCreateKnowledgeCollectionRequest_graph_json` | Body sin `embedding_llm_id` |
| `internal/tools/graph_test.go` | `TestSearchGraphNodesTool_invalidArgs` | JSON malformado |
| | `TestTraverseGraphTool_respectsMaxDepth` | Cap depth desde config |

#### Integración Postgres (`graphrepo`)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/repository/graphrepo/repo_test.go` | `TestGraphRepo_createNodeAndEdge` | INSERT + FK |
| | `TestGraphRepo_uniqueNamePerKnowledge` | UNIQUE `(knowledge_id, name)` |
| | `TestGraphRepo_searchNodes_trigram` | `%` operator devuelve matches |
| | `TestGraphRepo_traverseBFS_depth2` | BFS 2 saltos, orden breadth-first |
| | `TestGraphRepo_traverseBFS_cycle` | Grafo cíclico no loop infinito (`CYCLE`) |
| | `TestGraphRepo_traverseBFS_relTypeFilter` | Solo `PART_OF` etc. |
| | `TestGraphRepo_edgeUpsert` | ON CONFLICT actualiza weight/properties |
| | `TestGraphRepo_applyBatch_addNodeEdge` | Batch ops en transacción |
| | `TestGraphRepo_deleteNode_cascadesEdges` | ON DELETE CASCADE |

**Fixture helper** (recomendado en `repo_test.go`):

```go
func setupGraphTest(t *testing.T) (pool *pgxpool.Pool, knowledgeID uuid.UUID, cleanup func())
// INSERT knowledge source_type=graph; defer DELETE CASCADE
```

#### Handlers HTTP (Postgres + httptest)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/handlers/knowledge_graph_test.go` | `TestCreateGraphCollection_noEmbedding` | POST 201, status ready |
| | `TestCreateGraphCollection_rejectsEmbeddingRequired` | files sigue exigiendo embedding |
| | `TestGraphNodesCRUD` | POST/GET/PUT/DELETE nodo |
| | `TestGraphEdgesCRUD` | POST/DELETE arista |
| | `TestGraphTraverseProbe` | POST traverse devuelve nodos |
| | `TestGraphMutations_list` | GET mutations vacío inicial |
| `internal/handlers/knowledge_graph_test.go` | `TestGraphNodes_unauthorized` | 401 sin cookie |

#### Agentrun (Postgres)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/agentrun/retriever_integration_test.go` | `TestBuildRetriever_graphOnly_returnsNil` | Sin error 503; retriever nil |
| | `TestBuildRetriever_mixedVectorAndGraph` | Retriever solo sobre vectorIDs |
| `internal/agentrun/tools_graph_test.go` | `TestBuildToolset_includesGraphTools` | graphIDs > 0 → 3 tools |
| | `TestBuildToolset_noGraphToolsWithoutGraph` | Solo vector → sin graph tools |

#### Boundary (sin regresión)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/agents/boundary_test.go` | *(existente)* | `internal/agents/*` no importa pgx/db salvo `memory/` |

#### Migración

| Verificación | Comando |
|--------------|---------|
| Up/down limpio | `goose up` + `goose down` en dev DB con 00023 |
| Constraint source_type | INSERT `graph` OK; tipo inválido falla |

---

### Fase 2 — Tests a crear

#### Worker + cola

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/jobs/worker_graph_mutation_test.go` | `TestGraphMutationWorker_applySuccess` | mutation → `applied`, nodos en DB |
| | `TestGraphMutationWorker_permanentInvalidRelType` | `failed` + `ErrPermanent`; no retry |
| | `TestGraphMutationWorker_duplicateNodeName` | `failed` permanente |
| | `TestGraphMutationWorker_rollbackOnTransient` | Error DB → mutation sigue `pending` |
| | `TestGraphMutationWorker_idempotentReplay` | Segundo job mismo mutation_id no duplica |
| `internal/jobs/runner_test.go` | *(extender)* | Claim + complete `GraphMutationJob` en batch |

#### Tool async

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/tools/graph_test.go` | `TestMutateGraphTool_enqueuesJob` | INSERT mutation + job; respuesta `queued` |
| | `TestMutateGraphTool_writeDisabled` | 403 si `graph_write_enabled=false` |
| | `TestMutateGraphTool_agentNotLinked` | Agente sin knowledge_id en array |
| | `TestMutateGraphTool_idempotentSecondCall` | Misma key → mismo mutation_id |

#### Integración multi-agente (opcional P2, recomendado)

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/repository/graphrepo/repo_test.go` | `TestGraphRepo_concurrentEdgeUpsert` | Dos workers upsert misma edge (`-race`) |

---

### Fase 3 — Tests a crear

| Archivo | Test | Qué verifica |
|---------|------|--------------|
| `internal/handlers/knowledge_graph_test.go` | `TestGraphMutationRetry_failed` | POST retry re-encola job |
| `internal/jobs/worker_graph_mutation_test.go` | `TestGraphMutationWorker_retryAfterFail` | Segundo run aplica tras fix |
| Observabilidad | Manual / smoke | `/metrics` expone counters graph_* |

---

### E2E Playwright

Nuevo fichero: `gratia-frontend/e2e/knowledge-graph.spec.ts`

| Test | Pasos | Fase |
|------|-------|------|
| `loads graph option in create modal` | `/knowledge` → New → select `graph` → embedding field hidden/disabled | 2 |
| `creates empty graph collection` | name + graph → submit → lista muestra badge Ready | 2 |
| `graph detail shows nodes tab not documents` | Abrir colección → tab Nodes visible; Documents ausente | 2 |
| `admin adds node via UI` | Create node form → aparece en tabla | 2 |
| `toggle allow agent writes` | PATCH toggle → UI refleja estado | 2 |
| `links graph to agent` | `/agents` → knowledge multi-select incluye graph collection | 2 |
| `agent run uses graph tool` *(opcional, requiere LLM)* | Chat con agente graph-linked → log/tool call o respuesta coherente | 3 |
| `delete node confirms modal` | Delete → `#app-confirm-ok` → nodo desaparece | 2 |

**data-testid recomendados** (añadir en `knowledge.astro` durante T2.4):

- `knowledge-source-graph`, `graph-nodes-tab`, `graph-edges-tab`, `graph-mutations-tab`
- `graph-node-create`, `graph-write-toggle`, `graph-node-row-{id}`

---

### Comandos de verificación por fase

```bash
# Fase 1
make dev   # Postgres :5432
cd gratia-backend && go test ./internal/graphsvc/... ./internal/repository/graphrepo/... -v
cd gratia-backend && go test ./internal/handlers/... -run Graph -v
cd gratia-backend && go test ./internal/agentrun/... -run 'Graph|graphOnly' -v

# Fase 2
cd gratia-backend && go test ./internal/jobs/... -run GraphMutation -v
make test-race   # tras worker concurrente

# E2E (tras frontend-embed)
make test-e2e-targeted E2E_ARGS='e2e/knowledge-graph.spec.ts'

# Regresión completa pre-merge
make test
make test-e2e-targeted E2E_ARGS='e2e/knowledge.spec.ts e2e/knowledge-graph.spec.ts e2e/agents.spec.ts'
```

---

### Tests explícitamente fuera de scope MVP

| Test | Motivo | Fase |
|------|--------|------|
| Pre-inyección grafo en SupervisorGraph | T4.4 opt-in | 4 |
| Bulk import LLM entities | T4.1 | 4 |
| Graph+vector hybrid embeddings | T4.2 | 4 |
| Neo4j / segundo datastore | No planificado | — |
| Benchmark traversal >10k nodos | Performance; post-MVP | 4 |

---

## Criterios de aceptación (MVP Fase 1–2)

1. Admin crea colección `source_type=graph` sin embedding; UI muestra status **Ready**.
2. Admin CRUD nodos/aristas vía API; counts visibles en detalle.
3. Agente con `knowledge_ids` incluyendo grafo recibe tools `search_graph_nodes` y `traverse_graph`.
4. Agente solo-grafos funciona sin error 503 de embedder.
5. Agente con `graph_write_enabled=true` invoca `mutate_graph` → mutación `pending` → job `applied`.
6. Reintento idempotente mismo ops → misma `mutation_id`, sin duplicados.
7. Op inválida → mutación `failed`, job no reintenta (`ErrPermanent`).
8. `make test` pasa incluyendo suite § Plan de tests Fase 1–2.
9. E2E `knowledge-graph.spec.ts` verde (create graph + nodes tab + toggle write).

---

## Historial de revisiones

| Fecha | Cambio |
|-------|--------|
| 2026-06-05 | Plan inicial |
| 2026-06-05 | Revisión codebase integrada: schema ops, graph_config, idempotency, API CRUD, worker failed UPDATE, eliminación T3.1 pre-inject MVP, UNIQUE name, estructura archivos definitiva |
| 2026-06-29 | Fase 4 parcial en `main`: T4.1–2, T4.5–6, búsqueda híbrida; gaps worker/ingest/embeddings documentados |
| 2026-09-09 | **Fase 5b memoria aditiva** + T5.2b adquisition typing + abstention en T5.5 — origen investigación NN 27 (*Agent Memory: The First Wave*, Modern Data 101 2026-09-08) |
