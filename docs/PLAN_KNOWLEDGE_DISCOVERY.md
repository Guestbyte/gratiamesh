# PLAN_KNOWLEDGE_DISCOVERY.md — Hallazgos post-ingest (PII, glosario, DP)

> **Estado:** I1–I4 ✅ (2026-08-23) · I4+ Parquet/`lookup_definition` ⬜ · **Data Intelligence** Off\|Light\|Standard\|Deep  
> **No es:** runtime OWL/SPARQL · DuckDB data agent completo · PAR/ACL doc-level · cross-knowledge ER V1

**Refs:** NN 21 · [`DATA_AGENT_PLAN.md`](DATA_AGENT_PLAN.md) §4.2 · [`OWL.md`](OWL.md) §10 · [`PLAN_GOLDEN_DATASETS.md`](PLAN_GOLDEN_DATASETS.md) · `fixtures/golden/domain-acme/{pii,glossary}-inventory.md`

**Decisión de producto:** knowledge = fuente → **Data Intelligence** (discovery) propone hallazgos → admin **revisa/valida** (status, owner, ofuscación, preview) → agente se ata a DP / términos `production`, no al crudo.

### Implementación (2026-08-23)

| Slice | Entregable | Estado |
|-------|------------|--------|
| **I1** | `discovery_profile` en `gratia.knowledge` + UI selector **Data Intelligence** | ✅ mig `00045`, CRUD API, knowledge create/edit |
| **I2** | `discovery_runs` + `discovery_findings`, `DiscoverKnowledgeJob` L0+L1, enqueue post-ready/reindex | ✅ mig `00046`, `internal/discovery/`, worker + hook |
| **I3** | Bandeja API+UI findings (validate/reject) | ✅ list/patch + detail panel + Run scan |
| **I3.5** | Light lee grafo vinculado (agent `knowledge_ids`) → glossary / entity DP / relationship findings (`detected_by=graph`) | ✅ `scan_graph.go` + worker ReadGraph; no re-extract LLM |
| **I4** | Certify/promote → `pii_registry` / `glossary` / `data_products` + `promoted_to` | ✅ mig `00047`, `discovery.PromoteFinding`, PATCH validate, `GET …/catalog`, agent `data_product_ids`/`glossary_ids` |
| **I4+** | Parquet snapshot · `lookup_definition` tool · UI bind agent completa | ⬜ |

**Código:** `gratia-backend/internal/discovery/` (+ `scan_graph.go`), `internal/jobs/worker_discover_knowledge.go`, `internal/knowledgesvc/discovery_enqueue.go`, `migrations/00045_*`, `00046_*`.

**Fixes colaterales (mismo día):** enqueue `ExtractEntitiesJob` / `GraphMutationJob` sin doble `json.Marshal`; model Bifrost default `google/gemini-2.5-flash-lite`; FK `source_agent_id` nulo para extracción sintética.

---

## 1. Resultado funcional (MVP)

```text
Ingest / reindex knowledge
  → job Discovery (async)
       · findings PII
       · findings término de glosario
       · findings candidato DP (kind + evidence)
  → UI bandeja del knowledge
       · validar | editar | descartar
       · owner_function + pii_handling (sin ACL fino)
  → Certificar → DP / glossary row production
  → agent.data_product_ids ⊆ production
  → lookup_definition / retrieval vía catálogo certificado
```

Acceptance: ingest `golden/domain-acme` (+ packs relacionados) → hallazgos predecibles según inventarios → certify → agent bound → pregunta sin término certificado declara hueco.

---

## 2. Modelo de hallazgos (punto 2 acordado)

Tabla (nombre tentativo) `gratia.discovery_findings`:

| Campo | Notas |
|-------|--------|
| `id` | UUID |
| `knowledge_id` | origen del discovery (**antes** de existir DP) |
| `finding_type` | `pii` \| `glossary_term` \| `data_product_candidate` \| `relationship` (relationship opt-in MVP+) |
| `status` | UI simplificada: **`suggested` \| `in_review` \| `validated` \| `rejected`** (punto 3) |
| `payload` | JSONB: tipo PII / término / kind+name DP / endpoints de relación |
| `evidence` | chunk_ids, column_name, snippet, file_name |
| `confidence` | 0–1 |
| `detected_by` | `regex` \| `heuristic` \| `llm` \| `manual` |
| `owner_function` | editable por admin |
| `pii_handling` | solo si aplica: `allow`\|`mask`\|`redact`\|`block` (punto 4: **no** ACL fino en MVP) |
| `promoted_to` | nullable: `pii_registry.id` / `glossary.id` / `data_products.id` al validar |

### PII → `pii_registry` (acordado)

1. Finding `pii` nace ligado a `knowledge_id` (+ columna o span).  
2. Al **validar**, se materializa fila en `pii_registry` (y/o se asocia al DP si ya existe / se crea).  
3. Extender `pii_registry` para permitir `knowledge_id` nullable **o** exigir promoción solo tras DP: **recomendación MVP** — permitir `knowledge_id` XOR `data_product_id` para no bloquear discovery pre-DP.

### Glosario = mismo ciclo que PII (acordado)

| Paso | PII | Glosario |
|------|-----|----------|
| Discover | regex/heurística en CSV/texto | headers, headings `##`, términos en `glossary.md`, métricas nombradas |
| Bandeja | finding `pii` | finding `glossary_term` |
| Admin | status + handling | status + definición + owner + synonyms |
| Validar | → `pii_registry` | → `glossary` (`draft`→`production`) |
| Agente | respeta handling en salida | `lookup_definition` solo `production` |

El LLM **no** certifica ni glosario ni PII.

---

## 3. Estados UI (punto 3)

| UI | Mapeo interno opcional |
|----|------------------------|
| Sugerido | `suggested` |
| En revisión | `in_review` |
| Validado | `validated` → promote production |
| Descartado | `rejected` |

No exponer al admin: `draft|published|archived|deprecated` en la bandeja de hallazgos (eso queda en el objeto Gold ya certificado).

---

## 4. Permisos en MVP (punto 4)

Incluye: `owner_function`, `owner_user_id` opcional, `pii_handling`.  
**Excluye:** ACL por documento, PAR L2, roles por finding. Diferido a roadmap #6 / fases futuras.

---

## 5. Golden como acceptance (punto 5)

| Inventario | Uso |
|------------|-----|
| `domain-acme/pii-inventory.md` | Esperados PII findings |
| `domain-acme/glossary-inventory.md` | Esperados términos / DP labels |
| `PLAN_GOLDEN_DATASETS.md` | Packs + IDs + checklist cifras |

---

## 6. Mitigaciones de riesgos

| Riesgo | Mitigación |
|--------|------------|
| Ambición / scope creep | MVP = bandeja + promote + bind; DuckDB agent / OWL runtime **fuera** |
| `pii_registry` solo con DP | Hallazgos con `knowledge_id`; promote a registry al validar (o FK dual knowledge\|DP) |
| Falsos positivos NER/LLM | Default **regex + heurísticas**; LLM solo “sugerir revisión”; umbral `confidence`; un clic **Descartar**; no auto-`validated` |
| Relaciones frágiles (prosa) | MVP: relaciones solo desde **CSV FK** / headers explícitos; prosa → finding opcional baja confidence o fase 2 |
| PII en chunks libres (salud) | Finding `block` por defecto si categoría especial; no indexar `leave-request-*` en knowledge “público” demo; PAR después |
| Doble bind `knowledge_ids` vs `data_product_ids` | Flag `GOLD_BINDING_REQUIRED` o regla: si agent tiene `data_product_ids` no vacío, retrieval **solo** vía DP; legacy knowledge_ids hasta migración |
| Ontología discovery ≠ canónica | Copy UI: “candidato”; certificación = definición con owner; sin claim “ontología validada” hasta `validated` |
| Coste LLM post-ingest | Job barato por defecto; LLM opt-in por knowledge o sample de chunks |
| Status overload | Solo 4 estados en bandeja (§3) |
| Glosario inventado | Términos solo si aparecen en evidencia (header/columna/heading); definición vacía o stub hasta edición admin |

---

## 7. Validación: ¿el golden identifica glosario de dominio?

**Sí.** El pack `domain-acme` (+ políticas / FAQ / CSV) permite discovery **determinista** de términos; detalle en `glossary-inventory.md`.

Resumen:

| Término / slug | Evidencia en golden | kind sugerido |
|----------------|---------------------|---------------|
| customer / entity_customer | `customers.csv`, pedidos | entity |
| product / sku | `products.csv`, catálogo JSON | entity |
| order / order_id | `orders.csv`, líneas | entity |
| employee | `employees.csv`, org-roles | entity |
| GMV / metric_gmv_paid_q1 | PDF informe, order_lines paid | metric |
| licencia Pro / LIC-202 / ARR | catálogo, email 2.880 EUR | metric / entity |
| vacaciones (25 días) | políticas + rag-faq | rule + metric |
| teletrabajo (3 días) | rag-faq | rule |
| pedido 2093 / entrega comprometida | events, RTF | event |
| contrato laboral vs contrato cloud | rag-faq homónimos | rule / entity (desambiguación glosario) |

Homónimos (“contrato”) son **oportunidad de glosario**: dos términos con context distinto → admin valida ambos.

---

## 8. Oportunidades — fases futuras

### Fase A — MVP (esta doc)
Bandeja hallazgos · PII + glossary_term + DP candidate · 4 status · owner + pii_handling · promote · bind agent · golden acceptance.

### Fase B — Compose y calidad
- UI “crear DP personalizado” relacionando columnas/entidades ya ingeridas (SQL/entity_query).  
- Quality signals en DP (freshness, null_rate).  
- Re-discovery incremental en reindex (diff findings, no spam).

### Fase C — Gobierno avanzado
- PAR / ACL por DP y por knowledge RRHH.  
- Herencia PII entidad → métricas downstream.  
- `data_product_reconciliations` vs dashboard externo.  
- Certificación inmutable (`evidence_hash`).

### Fase D — Semántica rica
- Cross-knowledge entity resolution (ER Fase 5).  
- Relaciones desde prosa con review humano.  
- GLiNER / LLM-NER opt-in por tenant.  
- SchemaScribe datasource en la **misma** bandeja L2.

### Fase E — Runtime agente
- DuckDB data agent V1 bound a DPs.  
- `lookup_definition` + refusal si no `production`.  
- Token rationing: contexto solo catálogo certificado.

### Fase F — Plataforma (no dominio)
- Metadatos `gm:containsPII` en knowledge.  
- Políticas ENS exportables.  
- **No** runtime SPARQL; IRIs `gm:` opcionales en LPG.

---

## 9. Estimación MVP

`Knowledge discovery inbox + promote PII/glossary/DP + agent bind` — `L` / ~1–1.5k LOC / riesgo medio / `jobs` + `dataproducts` + `glossary` + UI bandeja + bind agente / verificación: golden Acme inventarios + E2E certify→chat hueco

---

## 10. Checklist de diseño (cerrado 2026-08-23)

- [x] Hallazgos pre-DP con `knowledge_id`  
- [x] PII validate → `pii_registry`  
- [x] Glosario mismo ciclo admin que PII  
- [x] Status UI simplificados (4)  
- [x] MVP sin ACL fino  
- [x] Golden = acceptance + inventarios PII/glosario  
- [x] Mitigaciones §6  
- [x] Oportunidades fases B–F §8  

---

## 11. Cómo ejecutar discovery (coste, internalización, observabilidad, storage, opt-in)

> Pregunta de producto (2026-08-23): tras chunk/vector/graph, ¿discovery pasa **todo** por LLM? ¿se puede internalizar? ¿observabilidad / ROI pre-run? ¿PG vs bucket? ¿flag o tipo especial de knowledge?

---

### 11.0 LLM vs internalizar — explicación ampliada

#### ¿“Todo por LLM”?

**No.** Discovery **no** envía el corpus entero a Bifrost/ChatGPT.

Hay dos modos mentales:

| | Qué significa | Ejemplo |
|--|---------------|---------|
| **Pasar por LLM** | Cada chunk (o documento) se manda como prompt a un modelo remoto; se pagan tokens; la “inteligencia” es generativa | “Lee este texto y lista PII y términos de negocio” × N chunks |
| **Internalizar** | Código **nuestro** en el worker/API analiza bytes/texto con reglas, parsers y (opcional) modelos **locales**; **0 tokens** Bifrost | Regex DNI; parsear CSV; detectar columna `email` |

**Default = internalizado.** El LLM es un acelerador opt-in para casos difíciles, no el motor.

Flujo mental:

```text
                    ┌─────────────────────────────┐
   contenido        │  INTERNALIZADO (barato)     │
   ya ingerido ──►  │  L0 schema + L1 regex       │──► findings
                    │  (+ L2 NER local si standard)│
                    └─────────────┬───────────────┘
                                  │ solo si profile=deep
                                  │ y hay presupuesto
                                  ▼
                    ┌─────────────────────────────┐
                    │  LLM SAMPLE (caro, acotado) │
                    │  5–50 chunks representativos│
                    │  o findings “dudosos”       │
                    └─────────────────────────────┘
```

**Internalizar en concreto (MVP):** paquete Go `internal/discovery/`:

1. **Estructura:** si el doc es CSV/JSON → columnas, tipos (email/número/fecha), FKs por nombre (`customer_id`), candidatos a entity/metric.  
2. **PII:** expresiones regulares + validadores (DNI letra, IBAN checksum ligero, tarjetas Luhn opcional).  
3. **Glosario:** nombres de columna + headings Markdown (`## Política de vacaciones` → término `vacaciones`) + diccionario de keywords del tenant (configurable después).  
4. **DP candidate:** “este CSV parece `entity_order` porque tiene `order_id` + `customer_id`”.

Nada de eso llama a Bifrost.

**Cuándo sí LLM (deep):** prosa larga sin esquema (“este PDF legal define churn así…”), desambiguar homónimos con contexto, proponer fórmula de métrica en lenguaje natural. Siempre con **sample + techo de tokens**, nunca full-scan.

---

### 11.1 Posición en el pipeline (no bloquear ingest)

```text
extract → chunk → embed → (graph opcional)
        → knowledge/docs ready
        → [si discovery_profile ≠ off] enqueue DiscoverKnowledgeJob
              · lee extracted_text / columnas estructuradas / sample de chunks
              · NO re-extrae Tika; NO re-embebe
              · escribe discovery_findings (+ métricas)
```

Reglas:

- Discovery es **job aparte** (`background_jobs`), nunca sincroniza el upload HTTP.  
- Fallo de discovery → knowledge sigue `ready`; bandeja muestra error del run (no DLQ del ingest).  
- Reindex: discovery incremental (solo docs nuevos/cambiados) salvo “Force rediscovery”.

---

### 11.2 Perfiles `discovery_profile` — detalle

Campo en `knowledge` (ortogonal a `source_type`):

```text
discovery_profile ∈ { off, lite, standard, deep }
```

| Profile | Qué ejecuta | Tokens Bifrost | CPU | Cuándo usarlo | Auto post-ingest |
|---------|-------------|----------------|-----|---------------|------------------|
| **`off`** | Nada | 0 | 0 | Knowledge solo RAG clásico; sin bandeja de hallazgos | No |
| **`lite`** | L0 + L1 (schema + regex/heurística) | 0 | bajo | CSV/JSON/MD con estructura; **golden Acme**; demos | Sí |
| **`standard`** | lite + **NER local** (L2) sobre sample o todos los chunks de texto | 0 | medio–alto | Mucha prosa (políticas, actas) donde regex no basta | Sí (si NER instalado; si no, degrada a lite + aviso) |
| **`deep`** | standard + **LLM sample** (L3) con caps | sí, acotado | bajo + cola Bifrost | Auditoría fina, dominio nuevo, desambiguación | **No** automático: estimate + confirmación |

Comportamiento fino:

- **`off`:** no hay `DiscoverKnowledgeJob`; UI no muestra bandeja (o vacía con CTA “activar perfil”).  
- **`lite`:** solo docs con `extracted_text` / ficheros parseables; ignora binarios sin texto; ideal 0 $ / predicible.  
- **`standard`:** igual que lite **más** pasar texto por NER local; si el worker no tiene modelo → log warning + hallazgos solo lite.  
- **`deep`:** requiere estimate UI; `max_chunks` / `max_tokens` / `max_usd`; escribe `usage_log`; puede **enriquecer** findings lite (subir confidence, proponer definiciones de glosario), no sustituir L0/L1.

---

### 11.2b ¿Qué es NER local?

**NER** = *Named Entity Recognition*: detectar en texto libre menciones de tipo persona, organización, lugar, dinero, fecha, etc.

| | NER **local** | NER vía **LLM** |
|--|---------------|-----------------|
| Dónde corre | Proceso en el **worker** (o sidecar), sin salir a Bifrost | Prompt a modelo remoto |
| Ejemplos | **spaCy**, **GLiNER**, modelos ONNX | “Extrae entidades de: …” |
| Coste $ | Licencia/infra (CPU/RAM), **0 tokens** | Por token |
| Calidad | Buena en tipos genéricos; configurable (GLiNER zero-shot labels) | A menudo mejor en dominio raro; cara e inestable |
| Ops | Imagen worker más pesada; versionar modelo | Ya tenéis Bifrost |

En el plan: NER local = capa **L2** del profile `standard`. **No** es obligatorio en MVP (`lite` basta para golden estructurado).

---

### 11.3 Internalizar — resumen operativo

Ver §11.0. Paquete `internal/discovery/` = path default. LLM solo `deep`. GLiNER = `standard` (fase B).

---

### 11.3b Job `DiscoverKnowledgeJob` — pasos detallados

**Trigger:** knowledge pasa a agregado `ready` (o admin pulsa “Ejecutar discovery”) y `discovery_profile ≠ off`.

**Payload tipico:** `{ knowledge_id, profile, force?: bool, estimate_id?: uuid }`.

```text
1. CREATE discovery_runs (status=running, profile, estimate_json)
2. LOAD lista de documentos ready del knowledge
   · si !force: filtrar doc_id ya cubiertos por run exitoso anterior (incremental)
3. BRANCH por profile
   3a. lite / base de standard/deep:
       FOR each doc:
         · si content-type tabular (csv/json) OR filename .csv/.json:
              ParseStructural → column findings (PII types, glossary=column name, DP candidate)
         · si texto (md/html/extracted_text):
              RegexPII → pii findings
              Heading/KeywordGlossary → glossary_term findings
         · UPSERT discovery_findings (dedupe por type+fingerprint)
   3a2. IF knowledge has graph nodes/edges (cualquier source_type):
         ReadGraph(knowledge_id) → entity/relationship/glossary findings
         Merge/dedupe con 3a (evidence puede citar graph:node_id)
         · NO encolar textgraphsvc / LLM graph extract
   3b. if profile ∈ {standard, deep} AND ner.Available():
       SampleOrAll text chunks (cap chars)
       LocalNER.Extract → entity-like glossary/DP hints (low confidence unless also in L0)
   3c. if profile == deep:
       BuildSample(chunks, stratified by doc)
       if tokens_est > budget: FAIL run with clear error (no partial silent LLM)
       Bifrost complete (structured JSON schema: pii[], terms[], dp_candidates[])
       Merge into findings (detected_by=llm, confidence from model or fixed)
       usage_log source=discovery
4. AGGREGATE counts → discovery_runs.actual_json
5. UPDATE discovery_runs status=completed|failed
6. METRICS + structured log event=discovery.done
```

**Idempotencia:** fingerprint = hash(finding_type + normalized payload key + doc_id|graph_node_id). Re-run no duplica filas `suggested` iguales; puede refrescar `evidence`.

**Concurrencia:** un run activo por `knowledge_id` (SKIP LOCKED / unique partial index).

**No hace:** re-chunk, re-embed, mutar `knowledge_documents.status`, crear DP/`glossary` en `production` (solo findings `suggested`).

#### Grafo ingerido — ¿lo considera el job?

**Sí, como señal de entrada (read-only), no como segundo LLM graph extract.**

Hoy el grafo (`knowledge_graph_nodes` / edges, `textgraphsvc`) es un pipeline **aparte** (a menudo ya costoso en tokens). Discovery **no** vuelve a llamar al extractor de grafo.

| Si el knowledge tiene grafo | Qué hace `DiscoverKnowledgeJob` |
|-----------------------------|----------------------------------|
| Nodos con `label` / `name` | Proponer `glossary_term` y/o `data_product_candidate` kind=`entity` (fingerprint por label+name) |
| Edges tipadas | Proponer `relationship` findings (kind=`relationship`) con endpoints |
| Properties JSON | Heurística PII en values (email/tel) si aparecen |
| Sin grafo / source ≠ graph | Paso omitido (no error) |

Orden de fusión de señales (mayor → menor peso en confidence):

```text
L0 tabular (CSV/JSON)  >  grafo ya materializado  >  L1 regex/headings  >  L2 NER  >  L3 LLM sample
```

Si el mismo concepto aparece en CSV **y** en grafo → **un** finding (dedupe), `evidence` lista ambas fuentes (`doc:orders.csv`, `graph:node_id=…`).

**No hacer:** encolar `textgraph` desde discovery; ni tratar nodos NER crudos como Gold certificado (siguen siendo `suggested` hasta admin).

---

### 11.4 Estimación de coste / ROI **pre-discovery**

Antes de encolar (UI “Run discovery” / toggle al crear):

```text
estimate = f(
  doc_count, total_extracted_bytes, structured_file_count,
  profile,      // off|lite|standard|deep
  sample_rate,   // deep only
  llm_price_table
)
→ { cpu_seconds_est, llm_tokens_est, llm_usd_est, findings_cap, wall_clock_est }
```

UI muestra: *“Lite: ~0 USD, ~30s · Deep: ~12k tokens / ~$0.X · [Cancelar] [Encolar]”*.

Persistir `discovery_runs.estimate_json` vs `actual_json` para calibrar.

---

### 11.5 Observabilidad (sí, obligatoria)

| Señal | Dónde |
|-------|--------|
| Run | `gratia.discovery_runs` (knowledge_id, profile, status, started/finished, error) |
| Contadores | `gratia_discovery_runs_total{profile,status}` · `gratia_discovery_findings_total{type}` · `gratia_discovery_llm_tokens_total` · `gratia_discovery_duration_seconds` |
| Logs | `event=discovery.start|done|sample_llm` + knowledge_id + profile + counts |
| Usage | Si L3: fila `usage_log` source=`discovery` |
| UI | Banner knowledge: último run, coste real, link bandeja |

---

### 11.6 Almacenamiento: PG vs Parquet/DuckDB — salidas funcionales

#### Principio

| Rol | Store |
|-----|--------|
| Gobierno, bandeja, bind, status | **PostgreSQL** (fuente de verdad) |
| Blobs originales | **Seaweed** (ya) |
| Snapshots tabulares para **data agents** | **Parquet en Seaweed**, versionados, **derivados** (no reemplazan PG) |

#### Por qué los data agents necesitan snapshots

DuckDB trabaja sobre **tablas**, no sobre chunks RAG. El camino coherente con discovery:

```text
Knowledge → ingest bronze → DiscoverKnowledgeJob (findings)
  → admin valida DP → PublishCatalogSnapshotJob
       s3://…/catalog/{knowledge_id}/gold/{dp}/v{n}.parquet
  → data agent: DuckDB read_parquet(manifest)
```

Sin snapshot, el agent solo podría RAG-ear texto aplanado o escanear PG fila a fila (malo para “suma GMV Q1”).

#### Capas materializadas (funcional)

| Capa | Qué hay en el snapshot | Cuándo | Consumidor |
|------|------------------------|--------|------------|
| **Bronze tabular** | CSV/JSON/XLSX → Parquet tipado | ingest / primer lite | explore crudo; debug |
| **Silver** | findings + (opcional) graph nodes/edges Parquet | tras discovery run | diff runs; auditoría |
| **Gold** | solo DPs **validated**; sin columnas `block` | tras certify + publish | **data agent**; SOW |

Layout sugerido:

```text
s3://{bucket}/catalog/{knowledge_id}/
  bronze/{doc_fingerprint}.parquet
  silver/runs/{discovery_run_id}/findings.parquet
  silver/runs/{discovery_run_id}/graph_nodes.parquet
  gold/{dp_name}/v{semver}.parquet
  gold/{dp_name}/manifest.json   # también referenciado desde PG source_config
```

#### Salidas funcionales

| ID | Salida |
|----|--------|
| F1 | Agent SQL sobre DP descubierto desde knowledge (p.ej. golden Acme orders) |
| F2 | Gold Parquet sin PII `block`; silver puede retenerla offline |
| F3 | Citar `snapshot_version` en la respuesta del agent |
| F4 | Diff silver run N vs N+1 (drift PII/columnas) |
| F5 | Join multi-DP (orders + customers Parquet) |
| F6 | Entrega SOW = zip gold + glosario JSON |
| F7 | Snapshots **no** se re-ingestan como knowledge RAG |

#### Encaje jobs

```text
DiscoverKnowledgeJob       → PG findings
Admin validate             → PG glossary / pii / data_products
PublishCatalogSnapshotJob  → Seaweed Parquet + manifest en PG
Data agent query           → DuckDB read_parquet
```

MVP discovery: solo PG. Vertical data agent: PublishCatalogSnapshot tras certify tabular.

**Documentado (dirección cerrada):** PG = gobierno; Parquet versionado = snapshots para data agents / SOW / diff; gold solo tras validate; no re-ingest Parquet como RAG.

Abiertos a especificar en implementación: schema `manifest.json`, retención silver, XLSX → N Parquet por hoja, preview row-cap (§12).

---

### 11.7 Naming UI — evaluación de opciones (2026-08-23)

Campo técnico: `discovery_profile` ∈ `off|lite|standard|deep`  
Niveles: **Off | Light | Standard | Deep**.

| Opción | Veredicto | Notas |
|--------|-----------|-------|
| **Data Intelligence** | **Mejor fit producto** | Premium; más que vectores (PII, entidades, DP). No implica “el resto no gobernado”. |
| **Discovery Scan** | **Mejor fit UX/dev** | Intuitivo en dashboards; un poco genérico vs “intelligence”. |
| Semantic Enrichment | Fuerte técnico | Preciso; menos comercial. |
| Semantic Augmentation | OK | Eco “augmented”; confusión con RAG augmentation. |
| Cognitive Governance | Evitar | Misma trampa que “gobernado”; buzz. |
| Ontology Modeling | Evitar como label principal | Overclaim (no OWL runtime); ok como subtítulo deep. |
| Domain Mapping | Aceptable | Bueno si pitch = data products; flojo para PII. |
| Knowledge Inspection | Aceptable | Suena a audit; menos a “construir catálogo”. |

**Recomendación acordada (2026-08-23):** label UI **Data Intelligence** · niveles **Off | Light | Standard | Deep**.  
Ayuda UI: *Detects PII, glossary terms, and data-product candidates on ingested content.*  
ES opcional: *Inteligencia de datos*.

---

### 11.8 Decisiones cerradas (cómo)

| # | Decisión |
|---|---------|
| H1 | Discovery **async** post-ready; no bloquea ingest |
| H2 | Default **sin LLM**; L0+L1 internalizados en Go |
| H3 | LLM solo profile `deep` + estimate + caps + `usage_log` |
| H4 | Observabilidad: `discovery_runs` + Prometheus + logs |
| H5 | PG = gobierno; Parquet = snapshots data agent |
| H6 | Opt-in `discovery_profile`, no nuevo `source_type` |
| H7 | Naming UI **acordado:** **Data Intelligence: Off \| Light \| Standard \| Deep** |
| H8 | NER local = L2 |
| H9 | Lee grafo ingerido; no re-lanza graph LLM |
| H10 | Admin previsualiza y edita al validar (§12) |

### 11.9 Estimación del trabajo “cómo”

`Discovery L0+L1 + runs/metrics + profile + estimate UI` — `L` / ~800–1200 LOC / medio  

L2 GLiNER — `M`–`L` · L3 deep — `M` · PublishCatalogSnapshot — `M` · UI validate+preview (§12) — `M` / ~400–600

---

## 12. UX admin al validar — preview y corrección

La validación **no** es un Approve ciego. Panel de revisión con **preview + edición** antes de `validated` / `production`.

### 12.1 Qué puede ver

| Objeto | Preview | Evidencia |
|--------|---------|-----------|
| **PII** | Tipo + muestras **enmascaradas** (`ana.***@…`) | doc, columna, chunk, confidence |
| **Glosario** | término, definición stub, synonyms, context | heading / column / snippet |
| **DP candidate** | kind, nombre, schema (columnas), grain/formula | docs fuente + **sample rows** (N≤50) si hay tabular |
| **Relationship** | endpoints + tipo | graph ids / FK |

Reveal unmasked PII = danger + audit log (opt-in).

### 12.2 Si no es lo esperado

| Acción | Efecto |
|--------|--------|
| Descartar | `rejected` |
| Cambiar handling / tipo PII | mask/redact/block, pii_type |
| Editar glosario | definition, synonyms, owner |
| **Quitar campo** del DP | uncheck columna → fuera de gold snapshot / agent |
| **Añadir campo** | map a columna bronze existente o derived |
| Fusionar / split términos o DPs | p.ej. dos “contrato” |
| Add manual | finding `detected_by=manual` |
| Post-validate | editar registry/glossary/DP + **re-publish** Parquet `v{n+1}` |
| Falta contenido | subir doc + re-discovery, o Deep scan, o Compose DP manual |

### 12.3 Flujo MVP

```text
Bandeja → finding/DP
  → Overview | Data preview (masked) | Schema (checkboxes)
  → Reject | Save in_review | Validate
Validate → promote PG → opcional PublishCatalogSnapshot
```

### 12.4 Seguridad preview

Default PII masked; columnas `block` ocultas en preview gold; reveal → audit.
