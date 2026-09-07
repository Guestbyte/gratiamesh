# Plan: Data Contracts en GratiaMesh

> **Estado:** Plan de diseño + especificación técnica (borrador).  
> **Última validación:** 2026-09-07 (relectura cruzada vs mig `00030`/`00045`–`00047`, `internal/discovery/promote.go`, `PLAN_KNOWLEDGE_DISCOVERY.md` I1–I4 ✅ / I4+ ⬜, UI real).  
> **Origen:** análisis del artículo "The Death of Traditional ETL…" (Rotimi Ademola, 2026-03) — *context data products* y *data contracts as code*.  
> **Relación:** [`OWL.md`](OWL.md) §10 · [`DATA_AGENT_PLAN.md`](DATA_AGENT_PLAN.md) · [`PLAN_KNOWLEDGE_DISCOVERY.md`](PLAN_KNOWLEDGE_DISCOVERY.md) (**este plan elabora su §8 Fase B “Quality signals”**) · [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) · [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md).

---

## 0. Validación (2026-09-07) — qué se corrige respecto al borrador anterior

| Hallazgo | Impacto en el plan |
|----------|--------------------|
| **Promote ya escribe `production` directo** (`discovery.promoteDataProduct` / `promoteGlossary`) | El gate "Certify" **no es UI nueva aislada**: se engancha en `PromoteFinding` + endpoint de re-certify. Hoy "production" es claim al validar finding, sin checks de calidad. |
| **No existe UI `/v2/manage/data-products`** | La superficie UI real es: **bandeja Data Intelligence del knowledge** + **bind en Agents** (+ futuro catalog del knowledge). No inventar CRUD DP como prerequisito. |
| **CDM Parquet/`manifest.json` = I4+ ⬜** (`PLAN_KNOWLEDGE_DISCOVERY`) | El plan **no** puede asumir DuckDB-over-Parquet en MVP. `QualityCheckJob` V1 = checks **metadata/PG**; V2 = Parquet tras `PublishCatalogSnapshotJob`. |
| **`lookup_definition` = I4+ ⬜** | Enforcement de glosario: diseñado, **no implementado**. No marcar como ✅. |
| **Linaje JSONB + tabla `data_lineage`** era duplicado | MVP: **solo tabla** `data_lineage`. Sin columna JSONB redundante. |
| **Paquetes inventados** (`internal/datacontract/`, `internal/dataproducts/` inexistentes) | Extender `internal/discovery/` + helpers en paquete nuevo mínimo `internal/dataproducts/` solo si hace falta; no crear motor paralelo. |
| **SLA como tipo de calidad en MVP** | Diferir. Contract clásico MVP = **freshness / completeness / validity**. SLA → Fase B+ o FinOps. |
| **Este plan vs Discovery §8 Fase B** | No es track paralelo: **es la especificación** de “Quality signals en DP (freshness, null_rate)” ya anticipada allí. |

**Veredicto:** dirección correcta (DP = contract; no tocar eval datasets). Ajustes de alcance y orden abajo. Taxonomía A/B/C se mantiene.

---

## 1. Taxonomía: qué es (y qué no es) un "data contract"

| # | Concepto | Pregunta | Dónde vive hoy | Estado |
|---|----------|----------|----------------|--------|
| **A** | Retorno estructurado | ¿Cómo parseo tool/agente/LLM? | tools schemas, `attempt_completion`, jueces eval, `/v1/responses` | ✅ |
| **B** | **Data contract** | ¿Qué garantizo del **dato** (schema, calidad, owner, lineage, versión)? | `data_products` + `glossary` + discovery promote — **sin quality_rules ni gate real** | 🟡 |
| **C** | Gate de calidad del agente | ¿El agente responde bien? | Eval suites + ARS + guardrails | ✅ |

**Definición operativa:**

> En GratiaMesh, **el data contract IS el `data_products` (Gold)** enriquecido con reglas de calidad versionables, lineage auditables y un gate de promoción a `production` que deja de ser un claim. No es una tabla nueva “contracts” ni un control de structured output.

### 1.1 Desambiguación: "dataset" vs "data contract"

| Concepto | Artefacto | ¿Lo toca el plan? |
|----------|-----------|-------------------|
| **Eval dataset** | `eval_datasets`… (00072–00075) | ❌ Intacto — capa C |
| **Golden dataset** | `fixtures/golden/` | ❌ Intacto |
| **Data product (Gold)** | `data_products` + `glossary` + `pii_registry` (00047) | ✅ **Este es el contract** |
| **Data agent source** | `data_agents` Parquet/CSV/knowledge (00030) | ✅ Indirecto (solo cuando el source esté ligado a un DP) |

```text
Capa C  eval datasets + goldens     →  ¿el agente cumple?
Capa B  data_products (contract)   →  ¿el dato es fiable?
Ejec.   data agent / RAG           →  consume catálogo certificado
```

---

## 2. Inventario real (post-validación)

### 2.1 Ya existe

| Pieza | Dónde | Notas |
|-------|-------|-------|
| `data_products` / `glossary` / `pii_registry` | `00047` | kinds + owner + formula/grain/anchors; **sin** quality_rules |
| Bind agente | `00047` + `UpdateAgentCatalogBindings` | **Sin** check de status `production` al bind |
| Discovery I1–I4 | `00045`–`00047`, `internal/discovery/` | Validate finding → `PromoteFinding` → **status=`production` inmediato** |
| List production DPs | `ListProductionDataProductsByKnowledge` | Filtra `production\|published` en lectura catalog |
| Data agent schemas | `00030` | Drift al boot del data agent (schema detectado) |
| Alertas discovery | `alerts.MaybeDiscoveryFindingDataProduct` | Finding, no calidad del DP |

### 2.2 No existe / overclaimed antes

| Pieza | Estado real |
|-------|-------------|
| `quality_rules` / `validation_status` | ⬜ |
| Gate real antes de `production` | ⬜ (promote salta checks) |
| `data_lineage` | ⬜ (diseñado en DATA_AGENT_PLAN; sin mig) |
| `data_product_reconciliations` | ⬜ companion |
| `PublishCatalogSnapshotJob` + `manifest.json` | ⬜ I4+ |
| `lookup_definition` | ⬜ I4+ |
| UI CRUD `/data-products` | ⬜ — UI = bandeja knowledge + bind agents |

### 2.3 Brechas (prioridad)

| # | Brecha | Ítem |
|---|--------|------|
| **B0** | Promote → `production` sin checks (métrica sin grain, sin owner, sin quality) | I2 |
| **B1** | No hay `quality_rules` como datos | I1 |
| **B2** | Bind agente acepta cualquier UUID de DP (incl. draft si se insertara) | I5 |
| **B3** | Sin lineage auditable | I3 |
| **B4** | Sin job periódico de calidad (y sin Parquet aún) | I4 (V1 metadata) |
| **B5** | Reconciliación vs fuente externa | I6 (Fase C) |

---

## 3. Diseño del objeto

### 3.1 Modelo (extends `data_products` — sin duplicar lineage)

```sql
-- Migración NNNNN_data_contracts.sql (borrador post-validación)

ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS quality_rules JSONB NOT NULL DEFAULT '[]'::jsonb;
-- [{
--   "id": "freshness_daily",
--   "type": "freshness",       -- freshness | completeness | validity  (sla = diferido)
--   "enabled": true,
--   "config": {
--     "max_age_hours": 24,                 -- freshness (vs knowledge last sync / DP.updated_at / source mtime)
--     "required_columns": ["amount"],      -- completeness
--     "max_null_ratio": 0.05,              -- completeness
--     "validity_sql": "amount >= 0"        -- validity: SOLO si hay source queryable (sql_query / parquet); SELECT-only
--   },
--   "on_violation": "fail" | "warn"
-- }]

ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS last_checked_at TIMESTAMPTZ;
ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS validation_status TEXT NOT NULL DEFAULT 'unknown'
        CHECK (validation_status IN ('unknown', 'passed', 'failed', 'degraded'));

-- Linaje formal (única fuente; NO columna lineage JSONB en MVP)
CREATE TABLE IF NOT EXISTS gratia.data_lineage (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    source_type     TEXT NOT NULL,  -- knowledge | data_product | datasource | discovery_finding | external
    source_id       UUID,
    source_name     TEXT,
    transform       TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS data_lineage_dp_idx ON gratia.data_lineage (data_product_id);

-- Companion (Fase C)
CREATE TABLE IF NOT EXISTS gratia.data_product_reconciliations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    status          TEXT NOT NULL CHECK (status IN ('passed', 'failed')),
    checked_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    rows_compared   INTEGER,
    errors          JSONB NOT NULL DEFAULT '[]'::jsonb,
    notes           TEXT
);
```

### 3.2 Gate de promoción (dónde vive de verdad)

Hoy:

```text
Finding validated → PromoteFinding → data_products.status = 'production'
```

Objetivo:

```text
Finding validated
  → PromoteFinding
       1. Insert/Upsert DP con status = 'in_review' (o 'suggested')  -- cambio de comportamiento
       2. Run CertifyGate(dp):
            - kind=metric ⇒ formula + grain + anchors + owner_function
            - quality_rules no vacío (mínimo 1 regla freshness o completeness)  -- configurable
            - PII handling coherente si hay pii_registry ligado
            - (opt-in) última reconciliación = passed
       3a. Gate OK  → status='production', validation_status='passed', INSERT data_lineage
       3b. Gate FAIL → status queda 'in_review'; API/UI devuelve checklist de incumplimientos
  → Admin corrige en panel finding/DP → "Certify" / re-validate
```

**Compat:** tratar `published` como alias de `production` en lecturas (ya en `ListProduction…`).  
**Glosario:** mismo patrón — no auto-`production` sin definición no vacía + owner (mínimo).

Código: extender `internal/discovery/promote.go` + helper `CertifyGate` (mismo paquete o `internal/dataproducts/gate.go`).

### 3.3 CDM (no bloquear MVP)

```text
MVP contract (PG only):
  data_products + quality_rules + validation_status + data_lineage

I4+ / vertical data agent:
  gold/{dp}/v{semver}.parquet + manifest.json   ← PublishCatalogSnapshotJob
  QualityCheckJob V2 puede entonces correr validity/completeness sobre Parquet
```

---

## 4. Enforcement runtime

### 4.1 `QualityCheckJob` — dos versiones

| Versión | Dependencia | Qué chequea |
|---------|-------------|-------------|
| **V1 (Fase B)** | Solo PG + knowledge metadata | Freshness (`max_age` vs `knowledge` last sync / `updated_at`); completeness si `source_config` declara columnas; **no** DuckDB |
| **V2 (post I4+)** | `PublishCatalogSnapshot` | Completeness/validity sobre Parquet con DuckDB read-only (hardening DATA_AGENT_PLAN §2.6.2) |

Alertas: kind `data_quality` en `alert_rules` (00085) → email a `owner_function` / admin.

### 4.2 Bind agente (I5)

En `UpdateAgent` / `UpdateAgentCatalogBindings`:

- Cada `data_product_id` debe existir y `status IN ('production','published')`.
- Soft warn si `validation_status='failed'` (mismo patrón que eval soft gate).
- Hard block opcional vía `app_settings.data_contract_enforce`.

Data agent boot: **solo** si el data agent está ligado a un DP (hoy muchos usan parquet/csv directo — no romper ese path).

### 4.3 No rehacer capa A

Structured output / judges / SQL validator existentes se **reutilizan** para `validity_sql` cuando haya source queryable. No nuevo motor de parseo.

---

## 5. UI admin — qué cambia de verdad

| Pantalla existente | Cambio |
|--------------------|--------|
| **Knowledge → Data Intelligence (bandeja findings)** | Al Validate/Certify: si gate falla, modal/lista de incumplimientos (falta grain, falta freshness rule, etc.). Badge `in_review` vs `production` en el finding promovido. |
| **Knowledge → Catalog** (`GET …/catalog`) | Mostrar `validation_status` + última check; link a lineage. |
| **Agents (bind `data_product_ids`)** | Picker solo `production`; warning si DP `failed`/`degraded`. |
| **Operate → Alerts** | Pack/reglas `data_quality` (Fase B). |
| **Nueva página CRUD data-products** | **No requerida en MVP.** Opcional post-MVP si hace falta editar quality_rules fuera de la bandeja. |

Eval datasets (`/v2/operate/eval-*`) **sin cambios**.

---

## 6. Fases de implementación (ajustadas)

> Formato `AGENTS.md` §14. Sin estimaciones temporales.

### Fase A — Gate real + schema de calidad (MVP contract)

| Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|-------------|------|--------|------------|--------------|
| **I1 · `quality_rules` + `validation_status` + mig** | `M` | ~200 BE + ~50 SQL | medio | mig, `queries/gold_catalog.sql`, sqlc | `make sqlc-generate`; insert DP con rules |
| **I3 · tabla `data_lineage` + write en promote** | `S` | ~120 BE + ~40 SQL | bajo | mig, `discovery/promote.go`, `GET …/lineage` | promote crea 1 fila lineage |
| **I2 · CertifyGate en `PromoteFinding` + re-certify API** | `M` | ~350 BE + UI bandeja | **alto** (cambia semántica: ya no auto-production ciego) | `discovery/promote.go`, handlers discovery, knowledge UI | métrica sin grain → `in_review` + checklist; con todo → `production` |

**Orden:** I1 → I3 → I2 (I2 consume columns + lineage).  
**Cierra:** B0, B1, B3.

### Fase B — Enforce + calidad operativa (sin depender de Parquet)

| Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|-------------|------|--------|------------|--------------|
| **I5 · Bind solo `production` + soft warn `validation_status`** | `S`–`M` | ~150 BE + UI agents | medio | `handlers/agents.go`, agents UI | draft UUID → 400; failed → warning |
| **I4 · `QualityCheckJob` V1 (metadata) + `alert_rules` data_quality** | `M` | ~300 BE | medio | `jobs/worker_quality_check.go`, alerts | freshness vencida → `failed` + firing |

**Cierra:** B2, B4 (V1).  
**I4 V2 (DuckDB/Parquet):** bloqueado por I4+ discovery (`PublishCatalogSnapshot`) — trackear como dependencia, no en esta fase.

### Fase C — Evidencia de certificación (companion)

| Ítem | Complejidad | ~LOC | Riesgo | Superficie | Verificación |
|------|-------------|------|--------|------------|--------------|
| **I6 · `data_product_reconciliations`** | `M` | ~150 BE + ~40 SQL | bajo | mig, dataproducts | failed bloquea Certify solo si opt-in |

### Resumen

| Fase | Complejidad | ~LOC | Riesgo | Entrega |
|------|-------------|------|--------|---------|
| **A** | `M` | ~720 BE + UI bandeja | alto en I2 (semántica promote) | Contract gateable en discovery |
| **B** | `M` | ~450 BE | medio | Bind + freshness alerts |
| **C** | `M` | ~190 BE | bajo | Reconciliación queryable |

**Dependencias externas:** I4 V2 y CDM → `PLAN_KNOWLEDGE_DISCOVERY` I4+; `lookup_definition` → I4+ (no bloquea A/B).

---

## 7. Riesgos y anti-patterns

- ❌ Motor “contract” separado de discovery/Gold.
- ❌ Asumir Parquet/CDM en MVP.
- ❌ Nueva UI CRUD data-products como prerequisito.
- ❌ Linaje duplicado (JSONB + tabla).
- ❌ Autonomía L4 / self-heal sin humano (sigue L2: alerta + gate).
- ⚠️ **Breaking soft:** findings que hoy pasan a `production` sin grain pasarán a `in_review` — documentar en release notes; migrar DPs existentes con `validation_status=unknown` y no re-gatear en masa salvo admin “Re-certify all”.
- ⚠️ Compat `published` ≡ `production`.
- ⚠️ Data agents con source parquet/csv **directo** (sin DP) no se rompen en I5.

---

## 8. Relación con el artículo

| Claim | Traducción GM |
|-------|----------------|
| Context Data Products | Gold + RAG; contract añade **calidad declarada** |
| Data contracts as code | `quality_rules` + CertifyGate + QualityCheckJob V1 |
| Solo se enforce lo articulado | Hoy: promote ciego; con plan: checklist explícito |
| Self-healing | No L4: detect + alert + humano certifica |

---

## 9. Estado

| Pieza | Estado |
|-------|--------|
| Validación vs código (2026-09-07) | ✅ §0 |
| Taxonomía A/B/C + desambiguación datasets | ✅ |
| Schema + gate enganchado a promote | 🟡 borrador §3 |
| Fases A/B/C ajustadas | ✅ §6 |
| Implementación | ⬜ — prioridad vs roadmap #9 / Discovery I4+ |