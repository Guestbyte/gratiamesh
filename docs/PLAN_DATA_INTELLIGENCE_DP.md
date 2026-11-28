# Plan — Data Intelligence + Data Products (source-agnostic candidates)

> **Status:** **planned** (grill closed 2026-11-28 Europe/Madrid). Not implemented.  
> **Parent:** Gold catalog + [`PLAN_DATA_PRODUCT_RECORDS.md`](PLAN_DATA_PRODUCT_RECORDS.md) (P0–P4 shipped; this plan **replaces** deferred D1 “lite-only / standard|deep ladder”).  
> **Surfaces:** API-first + Console + CLI + assistant `gm_*` + audit/KPIs/Prom/Grafana/docs (feature-surface checklist).  
> **Non-goals:** dual `source_type=graph` collections; auto-certify; auto-merge schema into production; Parquet/DuckDB (separate).

---

## 0. Problem (functional)

Admin creates knowledges from **any** connector (files, SFTP/FTP, 365, S3, Drive, web, RSS, blob…). Today discovery only proposes DPs cheaply from CSV/JSON/graph nodes. PDFs/docs/XLSX do not become governed DP candidates with schema. There is no global DP management page. Graph is a separate collection model.

**Desired:** turn on **Data Intelligence** on a knowledge → Gratia **knows the corpus** (embedded graph + DP/schema proposals) → admin reviews candidates on **Discover → Data Products** → Certify → agents bind → reindex **adds rows** to the DP table.

Example:

| Knowledge | Source | Expected DPs |
|-----------|--------|--------------|
| Clientes | XLS via FTP/SFTP | `clientes` (and possibly more keys from one workbook) |
| Contratos | PDFs · 365 | `contratos` |
| Facturas | docs · 365 | `facturas` |
| General | mix · SFTP | `empleados` + `sucursales` (split by `product_key`) |

---

## 1. Locked decisions (grill)

| ID | Decision |
|----|----------|
| Q1 | Optional **auto-create** DP (`in_review`) + schema; toggle per knowledge |
| Q2 | DB status stays `in_review`; UI label **Candidate** |
| Q3~~ | ~~lite/standard/deep ladder~~ → **superseded by Q12** |
| Q4 | Auto-create default **off** |
| Q5 | Page: `/admin/discover/data-products` |
| Q6 | Agents bind only after **Certify → production**; materialize ≠ bind |
| Q7 | Auto-create sets **`mat:on`** (preview rows before certify) |
| Q8–Q9 | Cluster by LLM **`product_key`** (not 1 file = 1 DP) |
| Q10~~ | ~~freeze production schema~~ → **superseded by Q21** |
| Q11 | Auto-create off → still findings with schema/`product_key`; Promote creates DP |
| Q12 | **DI = Off \| On** only (drop lite/standard/deep as product UX) |
| Q12b | DI On ⇒ **graph mandatory** (part of knowing the corpus) |
| Q13–Q14 | Graph **embedded** in same knowledge; **Graph tab**; no duplicate Knowledge list row |
| Q15 | Legacy graph-only: **backup files → delete → recreate** under new model |
| Q16 | DI runs **auto after reindex/sync** (+ manual Run DI) |
| Q17 | Schema draft: name, type, PII, keys, per-field description |
| Q18–Q19 | Settings default **DI LLM** + per-KB override; **one LLM** for graph+DP; **probe** LLM + **embed** on save |
| Q20 | Reject → `rejected`; same `product_key` not auto-recreated |
| Q21 | **Pending fields** on any status; admin Accept/Reject per column |
| Q21b–Q22 | Per-KB **“propose new columns on sync”** default **off**; sync still may create **new** `product_key`s |
| Q22b | Manual **Rediscover schema** one-shot even if drift-on-sync off |
| Q23 | Knowledge = DI controls + Graph; Data Products = certify/records/drift |
| Q25 | **API + CLI + `gm_*`** required (not Astro-only); full feature-surface |

---

## 2. UX (high level)

### Knowledge detail

- Embedding LLM + DI LLM (override); **probe both** on save.
- Switches: **DI On/Off** · **Auto-create DP candidates** · **Propose new columns on sync**.
- Actions: **Run DI** · **Rediscover schema** · Sync/Reindex.
- Tab **Graph** (embedded nodes/edges).
- Link to Data Products filtered by this knowledge.

### Discover → Data Products

- Global list: status (Candidate / production / rejected), knowledge, kind, has pending columns.
- Detail: active schema · pending columns Accept/Reject · Records CRUD · Certify · Reject · mat flag · lineage.

### Agents

- Unchanged rule: bind **production** only.

---

## 3. Pipeline (per knowledge, DI On)

```
Sync/reindex
  → docs ready + vectors
  → embedded graph extract (incremental, DI LLM)
  → DP propose (LLM; CSV/JSON/XLSX headers+sample as evidence)
       → upsert by product_key
       → optional auto-create in_review + mat:on
       → if drift-on-sync OR rediscover: pending_fields on existing DPs
  → MaterializeRecordsJob (rows) when mat:on
Certify → production → agent tools
```

---

## 4. API (frontal-ready)

**Exists today:** `GET/PUT` catalog products + attribute-schema; records CRUD; certify; knowledge↔DP links; materialize; discover scan.

**Add in this plan:**

| Area | Endpoints (intent) |
|------|-------------------|
| DI flags | PATCH knowledge: `di_enabled`, `di_auto_create_dp`, `di_schema_drift_on_sync`, `di_llm_id` |
| Probes | POST probe embed / DI LLM before accept save |
| Discover modes | `POST …/discover` with `mode=full\|schema_only` |
| DP list | Rich filters: status, knowledge_id, has_pending_fields |
| Pending fields | GET on product; POST accept/reject per field |
| Reject DP | PATCH status `rejected` + product_key denylist behavior |
| Optional | POST create DP manual (without finding) |

OpenAPI via Chi registration. No Console-only logic.

---

## 5. CLI + assistant

| Surface | Ship |
|---------|------|
| **CLI** | `gratiamesh get data-products` / get by id; schema get/put; records list/upsert; certify; reject; `knowledge di run` / `rediscover-schema` (or thin wrappers over `api`) |
| **`gm_*`** | list/get DP; put schema; accept/reject pending field; certify/reject; trigger DI/rediscover (`confirm=true` on writes). Extend beyond today’s `data_products.records.*` |
| **Audit** | mutations on schema accept, reject, DI flag changes |
| **KPIs / Prom / Grafana** | candidate counts, DI runs, pending_fields; N/A or defer with reason if thin |
| **Docs** | PRODUCT_MAP, STATUS, CLI.md, PLATFORM_ASSISTANT.md |

---

## 6. Implementation phases

| Phase | Scope | Complexity | Risk |
|-------|--------|------------|------|
| **A** | DI On/Off model + embedded graph (write nodes to same `knowledge_id`) + Graph tab; deprecate create graph-only in UI; probes | L | medium |
| **B** | D1 DP propose (LLM + product_key cluster) + auto-create + mat:on; findings path when auto-create off | L | medium |
| **C** | Data Products page + rich list API | M | low |
| **D** | Pending fields + drift toggle + rediscover schema | M | medium |
| **E** | CLI + `gm_*` + audit/KPIs/docs surface pass | M | low |
| **F** | Legacy graph hard-reset runbook (backup → delete → recreate) | S | low (ops) |

Order: **A → B → C → D → E** (F docs anytime).

Verification: Go tests (discovery upsert, pending accept DDL), E2E Data Products + DI toggles, CLI smoke, `go test ./internal/platformassist/`, manual 4-KB scenario (Clientes/Contratos/Facturas/General).

---

## 7. Mapping from old discovery profiles

| Old | New |
|-----|-----|
| `off` | DI Off |
| `lite` / `standard` / `deep` | Migrate to **DI On** (full corpus); drop tier UX |
| Separate graph knowledge | Embedded graph when DI On |

---

## 8. Explicit deferrals

- P5 partitions / Parquet analytics.
- G2 fine-grained PII policy engine beyond schema hints.
- Auto-merge columns without Accept.
- Graph-only collections as first-class create path.
- Time estimates (use complexity matrix only).
