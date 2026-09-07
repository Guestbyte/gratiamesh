# Plan: Data Contracts en GratiaMesh

> **Estado:** Plan de diseño + especificación técnica (borrador).
> **Origen:** 2026-09-07 · análisis del artículo "The Death of Traditional ETL: How AI Agents Are Rewriting Data Engineering" (Rotimi Ademola, 2026-03) — *context data products* y *data contracts as code*.
> **Relación con otros planes:** [`OWL.md`](OWL.md) §10 (ontología plataforma vs dominio; CDM) · [`DATA_AGENT_PLAN.md`](DATA_AGENT_PLAN.md) (Gold/medallion, FASE 2) · [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) (enforcement) · [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md) (gate de calidad del agente) · [`PLAN_KNOWLEDGE_DISCOVERY.md`](PLAN_KNOWLEDGE_DISCOVERY.md) (I1–I4) · migración **`00047_gold_catalog.sql`** · `internal/dataagent/` (FASE 0).

---

## 1. Taxonomía: qué es (y qué no es) un "data contract"

El término se usa para tres cosas distintas. GratiaMesh debe nombrarlas por separado para no confundir mecanismos.

| # | Concepto | Pregunta que responde | Dónde vive hoy en GM | Estado |
|---|----------|----------------------|----------------------|--------|
| **A** | **Retorno estructurado** (structured output) | ¿Cómo **serializo/parseo** el resultado de un tool/agente/LLM? | `attempt_completion` + `result`, schemas de tools, jueces eval, `/v1/responses` structured output, `response_format` | ✅ implementado |
| **B** | **Data contract** (el del artículo) | ¿Qué **garantizo del dato** a lo largo del tiempo: schema, calidad, owner, lineage, versionado? | Gold (`data_products`/`glossary`) + CDM (`manifest.json`) + `data_agent_schemas` — **dispersos**, sin objeto "contract" único | 🟡 parcial (schema base; calidad/SLA/gate por hacer) |
| **C** | **Gate de calidad del agente** | ¿El **comportamiento/respuesta del agente** cumple expectativas? | Eval suites + ARS + guardrails (`require_rag_citation`, `spend_cap`,…) | ✅ robusto |

**Conclusión clave:** en GratiaMesh, un "data contract" **no es** un control de retorno estructurado (A). A es la **herramienta** con la que se validan los datos; el data contract (B) es el **objeto de gobierno del dato en sí**, consumido por muchos agentes. C (gate del agente) se apoya en A y B, pero no los sustituye.

**Definición operativa de data contract en GM:**

> Objeto versionado que declara, para un artefacto de datos: **schema**, **reglas de calidad** (freshness, completitud, validez, SLA), **owner**, **lineage**, **PII/seguridad**, y **status de gobernanza** (`draft → in_review → production → deprecated`). Es "contract as code": exportable, auditable, y **gateable** antes de promocionar a `production`.

### 1.1 Desambiguación: "dataset" vs "data contract" (qué se abandona y qué no)

En GratiaMesh conviven **cuatro acepciones** de "dataset/activo". El data contract aplica solo a una; las demás **se mantienen intactas**. No se abandona la gestión de datasets de evaluación.

| Concepto | Artefacto | Pregunta que responde | ¿Lo toca el plan? |
|----------|-----------|----------------------|--------------------|
| **Eval dataset** | `eval_datasets` + `eval_dataset_versions` + `eval_dataset_rows` (mig `00072–00075`) | ¿El **agente** responde bien? (casos `query`+`expected_behavior` para suites/judges) | ❌ Intacto — capa C |
| **Golden dataset** | `fixtures/golden/` + `PLAN_GOLDEN_DATASETS.md` | ¿El **retrieval** recupera bien? (`precision@k`; importable a eval datasets) | ❌ Intacto |
| **Data product (Gold)** | `data_products` + `glossary` + `pii_registry` (mig `00047`) | ¿El **dato** que los agentes consumen está certificado y sano? | ✅ **Este es el data contract** (capa B) |
| **Data agent source** | `data_agents` → Parquet/CSV/knowledge (mig `00030`) | ¿Con qué **dataset local** responde el data agent? | ✅ Indirecto: bind recomendado a DP `production`; DP `failed` → no boot |

Relación (capas, no alternativas):

```text
Capa C  eval datasets + goldens          →  "¿el agente cumple expectativas?"   (se valida el agente)
Capa B  data products (el contract)      →  "¿el dato es fiable?"               (se gobierna el dato)
Ejec.   data agent (Parquet/CDM)         →  "responde con datos certificados"
```

El plan **refuerza** la capa `data_products` (calidad + gate + evidencia); **no** renombra, sustituye ni abandona los eval/golden datasets.

---

## 2. Qué existe ya (inventario real)

### 2.1 Tablas y bindings ya en migraciones

| Pieza | Dónde | Estado | Notas |
|-------|-------|--------|-------|
| `data_products` | `00047_gold_catalog.sql` | ✅ tabla | `kind` incluye `entity|event|metric|relationship|rule|tabular|document`; `owner_function`; `formula`/`grain`/`anchors`; `pii_handling`; `UNIQUE (name, version)` |
| `glossary` | `00047` | ✅ tabla | `UNIQUE (term)`; status `draft→in_review→production→deprecated`; `owner_function` |
| `pii_registry` | `00047` | ✅ tabla | scope check knowledge/data_product; `handling` allow/mask/redact/block |
| Bind agente | `00047` | ✅ | `agents.data_product_ids`, `agents.glossary_ids` (solo `production` en diseño) |
| `data_agents` + `data_agent_schemas` + `data_agent_invocations` | `00030_data_agents.sql` | ✅ | Schema detectado al boot; **drift detection native**: si no coincide, `status='failed'` |
| `data_lineage` | ❌ **no existe** | ⬜ | Diseñada en `DATA_AGENT_PLAN.md` FASE 2 (§4.2.3) pero **sin migración** |
| `data_product_reconciliations` | ❌ **no existe** | ⬜ | Companion opcional (OWL §10.4 / DATA_AGENT_PLAN §4.2.3); convierte "certified" en dato queryable |
| Discovery I1–I4 | `00046_discovery_tables.sql` + `00047` | ✅ | `discovery_profiles`, promoción a `data_products` con `promoted_to` |
| Evaluation | `00072–00079` | ✅ | Datasets/suites/runs; judges; compare; schedule; soft+hard gate (409) |
| Guardrails | `00031`–`00032`, `00085`; `internal/guardrails` | ✅ | `token_quota`, `spend_cap`, `max_retries`, `require_rag_citation`, `alert_rules` |

### 2.2 Brechas reales (ordenadas por impacto)

| # | Brecha | Impacto | Ítem propuesto |
|---|--------|---------|----------------|
| **B1** | **Reglas de calidad del dato (freshness/completitud/validez/SLA) no existen como datos** → el "contract" no declara calidad | El article: los agentes solo pueden enforce lo que se articula como contrato. Sin `quality_rules` no hay contract. | Añadir `quality_rules` a `data_products` + `internal/datacontract/` |
| **B2** | **No hay gate "contract as code"**: promocionar a `production` no ejecuta validación de calidad/drift | Sin gate, "production" es un claim, no una propiedad verificada | Validación pre-promotion + `data_product_reconciliations` |
| **B3** | **No existe `data_lineage`** (tabla diseñada, sin migración) | Linaje = parte del contract (ens/auditabilidad) | Migración `data_lineage` OpenLineage-compatible |
| **B4** | **Bind `data_product_ids` sin enforcement de status `production`** | Un agente puede ligarse a un DP en `draft` → contamina respuestas | Validar en `UpdateAgent` / CRUD DP |
| **B5** | **La calidad del dato no alimenta alertas/eval** | El drift/calidad baja no dispara packs de alertas ni soft-gate | Enchufar `quality_rules` a `alert_rules` + eval |

---

## 3. Diseño del objeto Data Contract

### 3.1 Modelo (extends `data_products`)

Un data contract = el `data_products` de `00047` **+** `quality_rules` (nuevo) **+** `data_lineage` (nuevo) **+** `data_product_reconciliations` (nuevo). No se crea otra tabla "contract": **`data_products` ES el contract**, con campos de calidad añadidos.

```sql
-- Migración NNNNN_data_contracts.sql (borrador)

-- 1. Reglas de calidad del dato (el "quality contract")
ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS quality_rules JSONB NOT NULL DEFAULT '[]'::jsonb;
-- [{
--   "id": "freshness_daily",
--   "type": "freshness",          -- freshness | completeness | validity | sla
--   "enabled": true,
--   "config": {
--     "max_age_hours": 24,          -- freshness
--     "required_columns": ["amount"],  -- completeness
--     "validity_sql": "amount >= 0",   -- validity (SELECT only, guardrails validator)
--     "sla_target_p95_ms": 500       -- sla
--   },
--   "on_violation": "fail" | "warn",
-- }]

ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS lineage JSONB NOT NULL DEFAULT '[]'::jsonb;
-- [{"from": "knowledge_001", "to": "data_product_001", "transform": "aggregation"}]

ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS last_checked_at TIMESTAMPTZ;
ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS validation_status TEXT NOT NULL DEFAULT 'unknown'
        CHECK (validation_status IN ('unknown', 'passed', 'failed', 'degraded'));

-- 2. Linaje formal (OpenLineage-compatible, V1 = persistencia, V2 = grafo)
CREATE TABLE IF NOT EXISTS gratia.data_lineage (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    source_type     TEXT NOT NULL,        -- 'knowledge' | 'data_product' | 'datasource' | 'external'
    source_id       UUID,
    source_name     TEXT,                 -- readable fallback si source_id es NULL
    transform       TEXT,                 -- descripción del transform
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS data_lineage_dp_idx ON gratia.data_lineage (data_product_id);

-- 3. Reconciliación vs fuente de verdad externa (convierte "certified" en dato)
CREATE TABLE IF NOT EXISTS gratia.data_product_reconciliations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    status          TEXT NOT NULL CHECK (status IN ('passed', 'failed')),
    checked_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    rows_compared   INTEGER,
    errors          JSONB NOT NULL DEFAULT '[]'::jsonb,
    notes           TEXT
);
CREATE INDEX IF NOT EXISTS data_product_reconciliations_dp_idx
    ON gratia.data_product_reconciliations (data_product_id, checked_at DESC);
```

> **C4b constraint:** se mantiene PostgreSQL único + Parquet CDM. No se introduce runtime OWL/SPARQL (decisión ya cerrada en `OWL.md` §10.5 / `DATA_AGENT_PLAN.md` §9.7).

### 3.2 El contract como artefacto (CDM reconciliation)

`OWL.md` §10.7 ya define el CDM como capa de intercambio. Con esto, el **contract completo** de un DP `production` es:

```text
gold/{dp_name}/v{semver}.parquet   <- datos (CDM)
gold/{dp_name}/manifest.json       <- schema/version/grain/owner/formula (ya diseñado)
+ data_products.quality_rules       <- calidad (nuevo)
+ data_lineage + reconciliations    <- linaje + evidencia de certificación (nuevo)
```

Export/import (#12 GitOps) serializa este paquete; import valida contra el mismo gate.

### 3.3 Status y gate ("contract as code")

Flujo de gobernanza (extiende `OWL.md` §10 / `DATA_AGENT_PLAN.md` FASE 2):

```text
draft → in_review → production        (vía "Certify" en UI; o LLM-assisted sugiere, humano certifica)
          │
          ▼
   Gate de promoción (nuevo): "Certify" ejecuta:
     1. Existe schema + manifest (probe)
     2. Si kind=metric: formula + grain + anchors + owner_function no vacíos   [ya diseñado]
     3. quality_rules presentes y validables
     4. Reconciliación previa (si source externo) = passed   (opt-in)
     5. Sin bloqueos PII pendientes  (pii_registry con handling != block conflictivo)
   → si falla: no se promociona; se devuelve lista de incumplimientos
   → si pasa: status='production', se registra data_lineage, se re-valida el bind
```

**Enforcement mínimo (coherente con OWL §10.4):**
- Bind `agent.data_product_ids` **solo admite** DP `status='production'` → validation en `UpdateAgent` (B4).
- Tool de glosario `lookup_definition` devuelve solo filas `glossary` + DP `production` (ya diseñado en DATA_AGENT_PLAN §4.5).
- Al boot de un data agent: si `validation_status != 'passed'` → no arranca (o avisa), igual que el drift detection existente en `data_agent_schemas`.

---

## 4. Enforcement runtime (cómo se aplica)

### 4.1 Validación periódica (job)

Nuevo `QualityCheckJob` (patrón `background_jobs`):

| Campo | Propuesta |
|-------|-----------|
| Frecuencia | Per-DP configurable (`quality_rules[].config.schedule`), default diario |
| Qué hace | Ejecuta cada rule sobre el Parquet CDM (DuckDB read-only, mismos flags hardening de `DATA_AGENT_PLAN` §2.6.2): freshness (mtime/age), completeness (columnas no nulas %), validity (SQL SELECT-only), sla (latencia de query p95) |
| Salida | `validation_status` = passed/failed/degraded + `last_checked_at` + `data_product_reconciliations` si procede |
| Alerta | Plug en `alert_rules` (mig `00085`): ej. kind `data_quality`, attach_to data_product → email a `owner_function` |

### 4.2 Integración con gate de agente (C)

- **Soft gate** (como eval): un agente con DP `validation_status=failed` → `evalWarning`-like en GET/PUT del agente.
- **Hard loss prevention** (opcional, `app_settings`): `data_contract_enforce` = block si el DP bound está `failed` y el run toca ese DP.
- Buddy con `plan_agent_eval`: `QualityCheckJob` y eval periódico comparten alertas de regresión (S1 de eval backlog).

### 4.3 Structured output (A) como herramienta de validación

No se duplica: el validador/parseo de results ya existe (`attempt_completion` result, jueces, `/v1/responses`). El contract **usa** A para validar validity SQL y reconciliación, no se rediseña.

---

## 5. Backlog — matriz repo

> Formato según `AGENTS.md` §14. Sin estimaciones temporales.

| Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|-------------|------|--------|------------|--------------|
| **I1 — `quality_rules` + `validation_status` + `lineage` en `data_products`** | `M` | ~250 backend + ~60 SQL | medio (schema; no tocar retrieval) | `migrations/NNNNN`, `queries/data_products.sql`, `internal/dataproducts/` | `make sqlc-generate`; unit test: DP con `quality_rules` sin freshness no certifica |
| **I2 — Gate de promoción "Certify"** | `M` | ~300 backend | medio (flujo de status; compat con `published` legacy) | `internal/dataproducts/service.go`, handlers, UI `data-products` | E2E: DP con metric sin `grain` → no pasa a production; con todo → production + lineage |
| **I3 — `data_lineage` tabla + registro en refresh/promote** | `S`–`M` | ~150 backend + ~40 SQL | bajo | migración, `dataproducts`, endpoint `GET /data-products/{id}/lineage` | OpenLineage JSON importable; row por refresh |
| **I4 — `QualityCheckJob` + plug en `alert_rules`** | `M`–`L` | ~400 backend | medio (concurrencia worker; DuckDB read-only) | `internal/jobs/worker_quality_check.go`, `internal/guardrails` o `alerts` | job marca `failed`; `alert_firings` emite a email; test adversarial con Parquet corrupto |
| **I5 — Enforcement bind `production` + `validation_status` en boot de data agent** | `S`–`M` | ~200 backend | medio (regresión bind agente) | handlers agents, `dataagent` boot | 2 usuarios: DP draft → bind rechazado; DP failed → no boot |
| **I6 — `data_product_reconciliations` (companion)** | `M` | ~150 backend + ~40 SQL | bajo | migración, `dataproducts` | reconciliación failed bloquea Certify (opt-in) |

**Fase A (MVP contract):** I1 + I2 + I3 → el contract existe y se puede gatear.
**Fase B (calidad operativa):** I4 + I5 → calidad se enforcea y alerta.
**Fase C (evidencia de certificación):** I6 → "certified" es dato queryable.

---

## 6. Riesgos y anti-patterns (coherentes con PRODUCT_STRATEGY)

- ❌ **No** construir un "contract engine" separado (motor de reglas propio) — se reutiliza `internal/guardrails` + `alert_rules` + eval.
- ❌ **No** meter runtime OWL/SPARQL — decisión C4b cerrada.
- ❌ **No** convertir `quality_rules` en un DSL gigante — JSONB declarativo, validadores read-only.
- ⚠️ **No duplicar** structured output (A): el contract usa jueces/validadores existentes.
- ⚠️ **Compat status `published`** (legacy `00047`) → tratar como alias de `production` en el gate (ya previsto en OWL/DATA_AGENT_PLAN).
- ⚠️ **Reconciliación no debe bloquear MVP**: solo bloquea Certify si el admin la activa.
- ⚠️ Un DP con `source_type='sql_query'` sobre datasource externo: aplicar hardening de sesión `readonly+autocommit+statement_timeout` (DATA_AGENT_PLAN §4.3.1) en `QualityCheckJob`.

---

## 7. Relación con el artículo (resumen accionable)

| Claim del artículo | Traducción a GM |
|--------------------|-----------------|
| "Context Data Products: structured context, embeddings, metadata, vectors que los agentes consumen" | Ya es el core: RAG híbrido + Gold + Data Intelligence. El contract les añade **calidad declarada**, no solo metadata |
| "Data contracts as code: schemas, quality rules y SLAs programáticos" | **Es el gap B1/B2** → este plan: `quality_rules` + gate Certify + `QualityCheckJob` |
| "Los agentes solo pueden enforce lo que los ingenieros articulan como contrato" | El contrato mínimo ya está: "no afirmar sin fila `production`" (lookup_definition). Ahora se le añade "no consumir dato sin calidad contratada" |
| "Reconcile vs fuente de verdad" | `data_product_reconciliations` (I6): convierte "certified" en propiedad verificable |
| "Autonomía self-healing" | GM no vende autonomía L4: detecta degradación (alertas) y exige humano validador (gate) — L2 gobernada |

---

## 8. Estado

| Pieza | Estado |
|-------|--------|
| Inventario de lo existente | ✅ (2026-09-07, verificado contra migraciones `00030`/`00046`/`00047`, `internal/dataagent`, `internal/guardrails`, eval) |
| Taxonomía A/B/C | ✅ fijada (§1) |
| Borrador schema `quality_rules`/`lineage`/`reconciliations` | 🟡 borrador (§3.1) |
| Gate Certify + QualityCheckJob | 🟡 diseño (§3.3, §4.1) |
| Implementación | ⬜ backlog (§5) — requiere decisión de prioridad vs `TODO.md` roadmap #9/#12 |