# Plan — Data Product Records (certified entities with typed rows)

> **Status:** design (not implemented).  
> **Parent:** Gold catalog (`data_products`, discovery I1–I4, data contracts).  
> **Related:** [`OWL.md`](OWL.md) §7–10 · [`AGENT_CONTEXT_PRIMITIVES.md`](AGENT_CONTEXT_PRIMITIVES.md) · [`DUCKDB_OPPORTUNITIES.md`](DUCKDB_OPPORTUNITIES.md) (analytics path, separate) · residual I4+ in discovery.  
> **Non-goal:** hospital “audit queue” UI (vertical). This plan is the **platform** record store under certified data products so external SPAs and agents can CRUD structured instances without a side database.

---

## 0. Problem

Today a certified **data product** is a *definition* (kind, owner, quality rules, PII, glossary link, optional graph label). Agents get `lookup_definition` / `list_certified_objects` only. Document instances live as `knowledge_documents` + vectors; there is **no first-class row store** for “Contrato #017” as a governed entity.

Product intent:

1. After **certify**, a data product becomes an addressable **resource** (like a logical table).  
2. It holds **records** (instances), not only glossary/PII/definition.  
3. Records are filled by **ingest**, **API**, **tools/SDK**, and **agents**.  
4. Linked to **knowledge**, **agents**, and **HTTP API**.  
5. Must tolerate **high volume** with acceptable latency on filter/join — **not** a JSONB-attrs-only MVP.

---

## 1. Vocabulary

| Term | Meaning |
|------|---------|
| **Data product (DP)** | Certified catalog object (`gratia.data_products`). The *type* / contract. |
| **Attribute schema** | Declared fields of instances of that DP (names, types, nullability, indexes, PII flags). |
| **Record** | One instance row of a certified DP (e.g. one contract). |
| **Physical relation** | PostgreSQL table (or partitioned child) that stores records for one DP version. |
| **Knowledge link** | Optional `document_id` / chunk anchors tying a record to RAG corpus. |

**DP ≠ record.** DP `contrato` (definition) vs record `ACME-2024-017` (instance).

---

## 2. When and how attributes are declared

Attributes are a **first-class contract artifact**, not inferred ad hoc at write time.

### 2.1 Lifecycle

| Phase | Status | Attribute schema |
|-------|--------|------------------|
| Discover | finding `data_product_candidate` | Optional **suggested** fields from scanner (column names, entity props). Stored on finding payload only. |
| Promote | DP `in_review` / `draft` | Schema copied into DP as **draft schema** (`attribute_schema` JSON). Admin editable. |
| Edit (Console/API) | `in_review` | Admin declares/edits fields: name, type, required, unique, index, pii_handling, description. |
| **Certify** | gate → `production` | Schema **required** for record-bearing kinds. Gate fails if missing/invalid. Schema **frozen** for this DP `version`. |
| Evolve | new `version` (semver) | Schema change = new version (+ optional migration job). No silent ALTER of live physical table without version bump. |
| Deprecate | `deprecated` / `archived` | Writes rejected; reads allowed per policy. |

### 2.2 Record-bearing kinds

Kinds that **must** declare attribute schema before production when “records enabled”:

- `entity`, `event`, `tabular`, `document` (when used as instance store)

Kinds that may stay definition-only (no physical records):

- `metric` (formula/grain; values may come from query/OLAP later)
- `relationship`, `rule` (unless explicitly opted into records)

Flag on DP: `records_enabled boolean` (default true for entity/event/tabular).

### 2.3 Attribute schema shape (normative)

Store on `data_products.attribute_schema` (JSONB document, **catalog metadata only** — not the row payload store):

```json
{
  "version": 1,
  "primary_key": ["external_key"],
  "fields": [
    {
      "name": "external_key",
      "type": "text",
      "required": true,
      "unique": true,
      "index": "btree"
    },
    {
      "name": "party_name",
      "type": "text",
      "required": true,
      "index": "btree"
    },
    {
      "name": "amount_eur",
      "type": "numeric",
      "required": false,
      "index": "btree"
    },
    {
      "name": "signed_at",
      "type": "timestamptz",
      "required": false,
      "index": "btree"
    },
    {
      "name": "document_id",
      "type": "uuid",
      "required": false,
      "ref": "knowledge_documents"
    }
  ]
}
```

**Hard limit:** **32 user fields** per DP version (excluding system columns). CertifyGate rejects schemas with more. Overflow beyond 32 is not supported via more columns — use another DP, normalize, or (sparingly) one `jsonb` field inside the 32.

**Allowed field types (v1) → PostgreSQL:**

| Schema `type` | PG column | Notes |
|---------------|-----------|--------|
| `text` | `TEXT` | Default for names, keys, free text |
| `boolean` | `BOOLEAN` | |
| `int4` | `INTEGER` | |
| `int8` | `BIGINT` | |
| `numeric` | `NUMERIC` | Money/quantities; no float |
| `timestamptz` | `TIMESTAMPTZ` | Always with time zone |
| `date` | `DATE` | Calendar day without time |
| `uuid` | `UUID` | FKs / ids |
| `jsonb` | `JSONB` | At most **one** user `jsonb` field per DP; not for filter/join of declared attrs |

**Not in v1:** `float4/8`, arrays, `bytea`, enums as PG ENUM (use `text` + validity rule), nested structs as columns.

**System columns (always present, do not count toward 32):** `id`, `external_key` (may also appear in `fields` as PK), `document_id`, `source`, `created_at`, `updated_at`, `created_by`. If `external_key` / `document_id` are listed in `fields`, they map to those system columns (no duplicate).

**CertifyGate additions:**

- `attribute_schema_present` (if `records_enabled`)
- `attribute_schema_valid` (types, primary_key ⊂ fields, **≤ 32 fields**, ≤1 `jsonb`, no reserved names)
- `attribute_schema_pii_aligned` (fields marked PII ⊆ `pii_registry` / handling)

Discovery may *suggest*; **human (or explicit API) owns the schema before certify**.

---

## 3. Storage alternatives (high volume)

### 3.1 Rejected as primary store

| Option | Why not primary |
|--------|------------------|
| **Single `attrs JSONB` table** | Filters/joins on `attrs->>'x'` degrade; planner cannot use normal stats; cross-field joins painful at high cardinality. OK only as overflow or prototype. |
| **EAV** (`record_id, key, value`) | Worst join/filter pattern at scale. |
| **Graph nodes as row store** | Semantic graph ≠ OLTP table; weak typing, weak listing UX, weak secondary indexes. |

### 3.2 Candidates

| ID | Approach | Query/join | Ops cost | Fit |
|----|----------|------------|----------|-----|
| **A. Physical table per DP version** | On certify: `CREATE TABLE gratia_records.dp_<slug>_v<ver> (…typed cols…)` | Best: btree/brin, native joins, `EXPLAIN` normal | DDL lifecycle, migrations on schema evolve | **Primary recommendation for entity/event** |
| **B. Partitioned parent** | One parent `data_product_records` **typed wide** or per-kind; `PARTITION BY LIST (data_product_id)` with typed child tables | Very good if children are typed | Partition mgmt | Good multi-tenant ops story |
| **C. Shared JSONB + expression/generated columns** | Hot fields → generated stored cols + indexes; rest JSONB | Good for few hot keys; collapses when many filterable fields | Low DDL | Interim / low-field DPs only |
| **D. Parquet + DuckDB** | Materialize columnar files for `tabular`/`metric` analytics | Excellent aggregations; poor chatty CRUD | Separate engine | **Analytics path only** (see DuckDB plan) — not SPA CRUD |

### 3.3 Decision (platform default)

**Hybrid by kind:**

1. **OLTP records (SPA/API/agent CRUD):** **Alternative A** — physical typed relation per certified DP version in schema `gratia_records` (**≤32** typed user fields).  
2. **Nested blob:** at most one user field of type `jsonb` inside that budget — not a shadow EAV for “extra columns”.  
3. **Analytics (`kind=tabular` large scans):** optional later materialize to Parquet (**D**); does not replace A for transactional CRUD.

**JSONB-only shared table is explicitly out** as the system of record for high-volume filter/join workloads.

### 3.4 Physical table rules (A)

- Created **only** when CertifyGate passes and `records_enabled`.  
- Name: deterministic `dp_<sanitized_name>_v<major_minor>` (collision → suffix with short id).  
- Registry row: `data_products.records_relation` = `'gratia_records.dp_contrato_v1_0'`.  
- Always include system columns: `id uuid pk`, `external_key`, `document_id`, `source`, `created_at`, `updated_at`, `created_by`, `attrs_hash` (optional).  
- User fields from `attribute_schema` mapped 1:1 to PG types.  
- Indexes: PK/unique from schema + explicit `index` flags + default btree on `external_key`, `document_id`, `updated_at`.  
- Drop/rename only via version deprecate + GC job (never silent drop while agents bound).

### 3.5 Volume posture

| Concern | Mitigation |
|---------|------------|
| Millions of rows / DP | Partition large relations by time (`signed_at` / `created_at`) when schema declares a partition key |
| Many DPs | Schema `gratia_records` isolation; connection search_path unchanged for app (`gratia`) |
| Cross-DP joins | Explicit API/SQL via known relations + FKs in schema (`ref`); no JSON path joins |
| Write fan-in ingest | `COPY` / batched upsert on `(external_key)`; idempotent writers |
| Vacuum/bloat | Fillfactor + autovacuum tune per large relation; avoid wide Tobstombed JSONB |

---

## 4. Writers (how rows get in)

| Writer | Mechanism | Auth |
|--------|-----------|------|
| **API** | `GET/POST/PATCH/DELETE /api/v1/data-products/{id}/records` (+ list filters on typed cols) | JWT / `sl_*` + RBAC `data_products.records_*` |
| **Ingest** | After document sync/reindex: `MaterializeRecordsJob` — extract → upsert by `external_key` | Worker; uses DP schema + extractor binding |
| **Tool / SDK** | Agent tools `list_records`, `get_record`, `upsert_record`, `delete_record` (bound DPs only) | Agent tool policy + PII handling |
| **Function URL** | Optional expose upsert as `tk_*` for external systems | Existing tool HTTP keys |
| **Hooks** | Inbound webhook `action_type=record_upsert` | HMAC |

All writers **validate** against frozen `attribute_schema` (required, types, unique). PII fields respect `pii_handling` on read paths to LLM/tools.

---

## 5. Links to knowledge, agent, API

```
Knowledge (docs, vectors, graph)
    ↑ document_id / lineage
Data product (definition + attribute_schema + records_relation)
    ↓ bind data_product_ids
Agent (catalog tools + record tools + search_knowledge)
    ↓
HTTP API / SPA
```

- RAG stays on knowledge; records are structured truth for list/filter/update.  
- Record may point at `document_id` for “open source PDF”.  
- Lineage: ingest finding / document / API actor recorded in audit + optional `data_lineage`.

---

## 6. Schema evolution and data migration

1. Edit draft schema on new version (`2.0.0`) while `1.x` stays production.  
2. Certify `2.0.0` → **create a new physical table** (`…_v2_0`).  
3. Optionally run **`MigrateRecordsJob`** (see below).  
4. Rebind agents / cut traffic to `2.0.0`; deprecate `1.x` when lag is drained.  

Breaking changes never `ALTER` the live production relation in place.

### 6.1 Are rows migrated?

**Yes, when requested** — not automatic on certify. Certify only creates the empty `v2` table. Migration is an explicit job with a column mapping:

```json
{
  "from_version": "1.0.0",
  "to_version": "2.0.0",
  "mapping": {
    "party_name": "party_name",
    "amount_eur": "amount_cents",
    "signed_at": "signed_at"
  },
  "casts": { "amount_eur": "amount_eur * 100" },
  "drop_unmapped": true
}
```

- Unmapped source columns → dropped (or copied into the single `jsonb` extras field if present and configured).  
- New required columns without default → job fails until defaults/`COALESCE` provided.  
- Idempotent upsert into `v2` on `external_key` (or declared PK).

### 6.2 Many rows (high volume)

Do **not** run a single multi-hour transaction.

| Technique | Behavior |
|-----------|----------|
| **Batched job** | `MigrateRecordsJob` pages by `id` / `external_key` (e.g. 1k–10k rows), short txs, heartbeat, resumable |
| **Throttle** | Configurable sleep / max rows per tick so ingest/API keep working |
| **Online cutover** | Dual-write optional (writers fan-out to v1+v2) while backfill runs; then flip `live_version` |
| **Verify** | Count + checksum sample (`attrs_hash` / PK set diff) before deprecating v1 |
| **Huge tables** | Prefer `INSERT INTO v2 SELECT … FROM v1` in batches with key ranges; avoid one giant `CREATE TABLE AS`; consider partitioning v2 before backfill if time-keyed |
| **Failure** | DLQ batch offsets; v1 remains source of truth until verify passes |

SLA posture: migration of tens of millions of rows is an **ops job** (hours, resumable), not a certify HTTP request. UI/API expose progress (`moved`, `failed`, `eta` optional).

---

## 7. API sketch (target)

| Method | Path | Notes |
|--------|------|-------|
| GET/PATCH | `/api/v1/knowledge/catalog/products/{id}` | Include `attribute_schema`, `records_enabled`, `records_relation` |
| PUT | `/api/v1/knowledge/catalog/products/{id}/attribute-schema` | Only non-production |
| POST | `/api/v1/knowledge/catalog/products/{id}/certify` | Gate includes schema (+ DDL create) |
| GET | `/api/v1/data-products/{id}/records` | Filter/sort/pagination on typed columns |
| GET | `/api/v1/data-products/{id}/records/{rid}` | |
| POST | `/api/v1/data-products/{id}/records` | Upsert by `external_key` supported |
| PATCH/DELETE | `/api/v1/data-products/{id}/records/{rid}` | |

Query params use **real column names**, not `attrs.foo`.

---

## 8. Agent tools (target)

| Tool | Role |
|------|------|
| `lookup_definition` | Unchanged (glossary) |
| `list_certified_objects` | Unchanged (DP catalog) |
| `list_records` | Filter/limit on bound DP |
| `get_record` | By id or external_key |
| `upsert_record` | Validate schema; optional HITL |
| `delete_record` | Policy-gated |

---

## 9. Ingest materialization

1. DP `source_type=knowledge` + `records_enabled` + extractor config in `source_config` (e.g. `output_schema` mapping, or deterministic path).  
2. On `knowledge.reindex.finished` / sync complete → enqueue `MaterializeRecordsJob`.  
3. Per new/changed document: produce 0..N record payloads → validate → upsert.  
4. Failures → DLQ / findings; do not block RAG ingest.

Extractor v1 options (pick in grill): LLM structured extract vs rule/template vs “one document = one record” with metadata columns only.

---

## 10. Phased delivery (not a JSONB MVP)

| Phase | Scope | Outcome |
|-------|--------|---------|
| **P0 — Contract** | `attribute_schema` column + API edit + CertifyGate checks; no row store yet | Schema is real before storage |
| **P1 — DDL engine** | On certify: create `gratia_records.*` typed table; registry `records_relation`; drop/deprecate GC | Physical store ready |
| **P2 — Records API** | CRUD/list/filter + RBAC + audit | SPA can run without side DB |
| **P3 — Agent tools** | list/get/upsert/delete_record | Agents operate instances |
| **P4 — Ingest materialize** | Job + extractor binding | SFTP/docs → rows |
| **P5 — Scale** | Time partitioning, BRIN, optional Parquet export for tabular analytics | High volume / dual path |

Skipping P0–P1 and shipping JSONB “to learn” is **explicitly rejected** for the OLTP path.

---

## 11. Complexity / risk

`Data product records — XL / ~2–4k LOC / high / migrations+DDL engine+handlers+tools+jobs+UI schema editor / certify E2E + load test filters`

Risks: DDL in prod paths; schema evolution; PII leakage via tools; runaway table count; extractor quality. Mitigations: version freeze, gate, RBAC, table GC, extractor behind HITL for sensitive DPs.

---

## 12. Grill decisions (before code)

1. Extractor v1: document-as-record metadata only vs LLM structured extract?  
2. ~~Max fields?~~ **Locked: 32 user fields** (+ system cols; ≤1 user `jsonb`).  
3. Partition key: optional in schema vs always `created_at` for large DPs?  
4. Cross-DP FK (`ref` to another DP relation) in v1 or defer?  
5. RBAC: reuse `knowledge.*` vs new `data_products.records_read/write`?  
6. Multi-tenant later: table-per-DP still OK under `gratia_records`?  
7. Dual-write during migrate: default off vs opt-in per DP?  
8. Batch size / max runtime defaults for `MigrateRecordsJob`?

---

## 13. Doc / STATUS hooks

- Replace “I4+ Parquet/lookup only” narrative: **I4+ splits into (1) records OLTP (this plan) and (2) Parquet/DuckDB analytics**.  
- After P0 ships: update `STATUS.md`, `AGENT_CONTEXT_PRIMITIVES.md` (catalog tools), `TODO_DONE.md`.  
- Feature surface when implementing: audit, Prom counters, `gm_*` catalog tools, CLI `api` escape, usage attribution on record API.

---

## 14. Summary

| Question | Answer |
|----------|--------|
| JSONB attrs table? | **Not** the system of record for high-volume query/join. |
| Alternative? | **Typed physical table per certified DP version** (≤1 user `jsonb`); Parquet/DuckDB only for analytics kinds. |
| Field limit / types? | **32** user fields; `text\|boolean\|int4\|int8\|numeric\|timestamptz\|date\|uuid\|jsonb`. |
| When are fields declared? | Draft at promote; **required and frozen at certify**; evolve via new DP version. |
| New version migrate? | New table always; **optional** batched `MigrateRecordsJob` (resumable) — not inside certify. |
| Lazy MVP? | **No** — P0 schema contract → P1 DDL → P2 API → P3 tools → P4 ingest → P5 scale. |

*End of plan.*
