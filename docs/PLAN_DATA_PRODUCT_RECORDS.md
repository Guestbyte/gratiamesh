# Plan — Data Product Records (certified entities with typed rows)

> **Status:** **implemented** (P0–P4 on main; prose/PDF **materialize** LLM extract shipped; P5 scale ladder deferred). **D1 discovery** superseded by [`PLAN_DATA_INTELLIGENCE_DP.md`](PLAN_DATA_INTELLIGENCE_DP.md) (grill 2026-11-28). Records grill closed 2026-11-23.  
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
| **Physical relation** | PostgreSQL table (or partitioned child) that stores records for one DP lineage (grows via additive `ALTER`). |
| **Knowledge link** | Optional `document_id` / chunk anchors tying a record to RAG corpus. |

**DP ≠ record.** DP `contrato` (definition) vs record `ACME-2024-017` (instance).

---

## 2. When and how attributes are declared

Attributes are a **first-class contract artifact**, not inferred ad hoc at write time.

### 2.1 Lifecycle

| Phase | Status | Attribute schema |
|-------|--------|------------------|
| Discover | finding `data_product_candidate` | Optional **suggested** fields from scanner (CSV columns, JSON keys, graph props, or **LLM/NER on PDF/prose** when profile `standard|deep` — grill D1=C). Stored on finding payload/evidence only. |
| Promote | DP `in_review` / `draft` | **D3=A:** suggested fields from finding evidence/payload are **copied** into DP draft `attribute_schema` (types best-effort / default `text`). Admin editable before certify. |
| Edit (Console/API) | `in_review` | Admin declares/edits fields: name, type, required, unique, index, pii_handling, description. |
| **Certify** | gate → `production` | Schema **required** for record-bearing kinds. Creates physical table. Existing field types/names are locked. |
| Evolve | minor/major semver | **In place on same table:** `ADD` always; **`DROP` allowed** with destructive confirm (data loss). Rename/type-change still → new DP or explicit cast path (not v1). |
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
  "natural_key": ["party_name", "signed_at"],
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
      "index": "btree",
      "description": "Legal name of the counterparty as stated in the contract header.",
      "extract_hint": "Look near 'Partes', 'Cliente', 'Contractor'; prefer the non-Gratia party."
    },
    {
      "name": "amount_eur",
      "type": "numeric",
      "required": false,
      "index": "btree",
      "description": "Total contract value in EUR (numeric, no currency symbol).",
      "extract_hint": "Prefer 'Importe total' / 'Total value'; convert thousands separators."
    },
    {
      "name": "signed_at",
      "type": "timestamptz",
      "required": false,
      "index": "btree",
      "description": "Signature or effective date of the agreement."
    },
    {
      "name": "document_id",
      "type": "uuid",
      "required": false,
      "ref": "knowledge_documents",
      "description": "Platform link to the source document (usually set by the materialize job, not the LLM)."
    }
  ]
}
```

**Field semantics for extraction**

| Source | Role |
|--------|------|
| `fields[].description` | **Required** for record-bearing DPs at certify when auto-extract is on — human/glossary meaning of the column |
| `fields[].extract_hint` | Optional — where/how to find the value in documents (prompt only; not a DB constraint) |
| Discovery suggest | May pre-fill description from column/entity labels; admin edits before certify |
| Glossary | Optional link `glossary_term` on a field for governed vocabulary; does not replace `description` |
| Graph | Evidence / related entities at query time — **not** the schema of the record table |
| Ingest/OCR text | Raw corpus the extractor reads; does not declare fields |

Extractor prompt = system instructions + **full attribute_schema (names, types, descriptions, hints)** + document text/chunks → JSON object(s) validated against types before upsert.

**Upsert key (grill locked C):** if `natural_key` is non-empty, `external_key` = stable hash/canonical join of those field values (plus `data_product_id` scope); if empty, `external_key` = `{document_id}:{index}` for that extract batch.

**Hard limit:** **32 user fields** per DP version (excluding system columns). CertifyGate rejects schemas with more. Overflow beyond 32 is not supported via more columns — use another DP, normalize, or (sparingly) one `jsonb` field inside the 32.

**Allowed field types (v1) → PostgreSQL:**

| Schema `type` | PG column | Notes |
|---------------|-----------|--------|
| `text` | `TEXT` | Default for names, keys, free text |
| `boolean` | `BOOLEAN` | |
| `int` | `INTEGER` (`int4`) | Counts, small enums-as-int, flags numeric |
| `bigint` | `BIGINT` (`int8`) | Large counters, external numeric ids that exceed 2³¹−1 |
| `numeric` | `NUMERIC` | **Money / exact quantities** (preferred over float) |
| `float` | `DOUBLE PRECISION` (`float8`) | Allowed when approximate is OK (scores, sensors). **Not** for money |
| `timestamptz` | `TIMESTAMPTZ` | Always with time zone |
| `date` | `DATE` | Calendar day without time |
| `uuid` | `UUID` | FKs / ids |
| `jsonb` | `JSONB` | At most **one** user `jsonb` field per DP; not for filter/join of declared attrs |

**Why both `int` and `bigint`:** PostgreSQL storage/index width and range. Use `int` unless values may exceed ~2.1e9 or you ingest foreign 64-bit ids — then `bigint`. (Aliases `int4`/`int8` accepted = same types.)

**Float:** yes, as `float` → `float8` only (no `float4` in the public schema). **Console (locked A):** when admin picks `float`, show help/toast — prefer `numeric` for money. Certify does **not** block float.

**Not in v1:** arrays, `bytea`, PG ENUM types (use `text` + validity rule), nested structs as columns, `float4`.

**System columns (always present, do not count toward 32):** `id`, `external_key` (may also appear in `fields` as PK), `document_id`, `source`, `source_missing`, `override_fields`, `deleted_at`, `created_at`, `updated_at`, `created_by`. If `external_key` / `document_id` are listed in `fields`, they map to those system columns (no duplicate).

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
| **A. Physical table per DP** | On certify: `CREATE TABLE gratia_records.dp_<slug> (…typed cols…)`; later `ALTER ADD` | Best: btree/brin, native joins | Additive DDL only | **Primary recommendation for entity/event** |
| **B. Partitioned parent** | One parent `data_product_records` **typed wide** or per-kind; `PARTITION BY LIST (data_product_id)` with typed child tables | Very good if children are typed | Partition mgmt | Good multi-tenant ops story |
| **C. Shared JSONB + expression/generated columns** | Hot fields → generated stored cols + indexes; rest JSONB | Good for few hot keys; collapses when many filterable fields | Low DDL | Interim / low-field DPs only |
| **D. Parquet + DuckDB** | Materialize columnar files for `tabular`/`metric` analytics | Excellent aggregations; poor chatty CRUD | Separate engine | **Analytics path only** (see DuckDB plan) — not SPA CRUD |

### 3.3 Decision (platform default)

**Hybrid by kind:**

1. **OLTP records (SPA/API/agent CRUD):** **Alternative A** — one physical typed relation per certified DP in schema `gratia_records` (**≤32** typed user fields; grows with `ALTER ADD`).  
2. **Nested blob:** at most one user field of type `jsonb` inside that budget — not a shadow EAV for “extra columns”.  
3. **Analytics (`kind=tabular` large scans):** optional later materialize to Parquet (**D**); does not replace A for transactional CRUD.

**JSONB-only shared table is explicitly out** as the system of record for high-volume filter/join workloads.

### 3.4 Physical table rules (A)

- Created **only** when CertifyGate passes and `records_enabled`.  
- Name: deterministic `dp_<sanitized_name>` (collision → suffix with short id).  
- Registry row: `data_products.records_relation` = `'gratia_records.dp_contrato'`.  
- Always include system columns: `id uuid pk`, `external_key`, `document_id`, `source`, `source_missing boolean default false`, `override_fields text[] default '{}'`, `deleted_at timestamptz null`, `created_at`, `updated_at`, `created_by`.  
- On knowledge document delete: set `source_missing=true` for rows pointing at that doc (soft orphan); no cascade DELETE of records.  
- Record delete (API/agent): **soft** — set `deleted_at=now()`; list/get exclude soft-deleted by default (`include_deleted=true` to see them). Hard purge = admin-only later (not v1).  
- User fields from `attribute_schema` mapped 1:1 to PG types.  
- Indexes: PK/unique from schema + explicit `index` flags + default btree on `external_key`, `document_id`, `updated_at`.  
- Later fields: `ALTER ADD` / `ALTER DROP` (DROP only with destructive confirm). Rename/type-change → add+drop or new DP. GC when DP unbound.

### 3.5 Volume posture (scale ladder — no premature partition)

**v1:** one **flat** heap table per DP. No `PARTITION BY` at certify.

| Concern | Mitigation |
|---------|------------|
| Millions of rows / DP | Climb the ladder below when metrics say so — not at first certify |
| Many DPs | Schema `gratia_records` isolation; connection search_path unchanged for app (`gratia`) |
| Cross-DP joins | **Deferred (v1):** no FK/`ref` between DPs; SPA joins client-side or via two API calls. Later: typed `ref` + enforce |
| Write fan-in ingest | `COPY` / batched upsert on `(external_key)`; idempotent writers |
| Vacuum/bloat | Fillfactor + autovacuum tune per large relation; soft-delete + `source_missing` leave dead tuples — partial index `WHERE deleted_at IS NULL` |

**P5 scale ladder (ops triggers, not design-time guess):**

1. **Indexes first** — btree on filter cols; **partial** indexes excluding soft-deleted.  
2. **BRIN** on `created_at` / business date when table is append-heavy and >~few M rows (cheap, no rewrite).  
3. **Optional RANGE partition** — only if schema later declares `partition_key` (must be a date/`timestamptz` field) *and* ops sees prune benefit; convert flat → partitioned via controlled `CREATE TABLE … PARTITION` + attach (ops playbook, not auto-certify).  
4. **Detach / archive** old partitions → Parquet/DuckDB path for analytics; OLTP keeps hot window.

Trigger examples (heuristic, not hard gates): list p95 latency, vacuum lag, table size vs RAM. Until then: flat.

---

## 4. Writers (how rows get in)

| Writer | Mechanism | Auth |
|--------|-----------|------|
| **API** | `GET/POST/PATCH/DELETE /api/v1/data-products/{id}/records` (+ list filters on typed cols) | JWT / `sl_*` + RBAC `data_products.records_*` |
| **Ingest** | After document sync/reindex: `MaterializeRecordsJob` — extract → upsert by `external_key` | Worker; uses DP schema + extractor binding |
| **Tool / SDK** | Agent tools `list_records`, `get_record`, `upsert_record`, `delete_record` (bound DPs only; delete = soft) | Bound DP + `records_write`; no extra HITL in v1 |
| **Function URL** | Optional expose upsert as `tk_*` for external systems | Existing tool HTTP keys |
| **Hooks** | Inbound webhook `action_type=record_upsert` | HMAC |

All writers **validate** against current `attribute_schema` (required, types, unique). New columns may be null on old rows until populated. PII fields respect `pii_handling` on read paths to LLM/tools.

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

## 6. Schema evolution (same table: `ADD` + optional `DROP` — no migrate job)

**Product default:** evolve the **same** physical relation. No backfill/migrate job.

### 6.1 Allowed changes on a live DP (same physical table)

| Change | How | Data |
|--------|-----|------|
| **Add field** | `ALTER TABLE … ADD COLUMN` (nullable, or `NOT NULL DEFAULT …`) | Existing rows get `NULL` / default — no migrate job |
| **Drop field** | `ALTER TABLE … DROP COLUMN` | **Irreversible loss** of that column’s values on all rows |
| **Add index** | `CREATE INDEX` (prefer `CONCURRENTLY` via worker) | No data copy |
| Mark field PII / description | Catalog metadata only | No DDL |

- ADD → bump **minor** semver (`1.0.0` → `1.1.0`).  
- DROP → bump **major** semver (`1.1.0` → `2.0.0`); `records_relation` **unchanged**.

**DROP UX (mandatory):** Console uses `window.gmConfirm` with `danger: true` — copy must state that **all values of this field will be permanently deleted** across existing records (show approx row count if cheap). No `window.confirm`. API requires an explicit confirm flag (`confirm_destructive: true`) so CLI/scripts cannot drop by accident.

**System columns** (`id`, `external_key`, `document_id`, `source`, `source_missing`, `deleted_at`, timestamps, `created_by`) are **never** droppable.

**Forbidden in-place (v1):** rename column, change type, shrink nullability without default. Wrong type → new field + drop old (with confirm), or new DP.

### 6.2 Options without a migrate job

| Option | Behavior | When to use |
|--------|----------|-------------|
| **A. ADD + DROP in place (default)** | `ALTER` on same table; DROP with UI/API confirm | Normal evolution including removing fields |
| **B. New DP name** | New product + empty table; old DP read-only | Full redesign / isolate old corpus |
| **C. Manual/ops SQL** | Escape hatch | Emergencies |
| **D. Batched table-copy migrate** | New relation + backfill | **Not in v1** |

**Locked stance:** ship **A** (including DROP with warn). No **D**.

### 6.3 PG notes on DROP at volume

`DROP COLUMN` is metadata-fast in modern PostgreSQL (column marked dropped; heap rewrite deferred). Still treat it as **destructive for the product**: values are unrecoverable via API. Soft-deprecate (hide in UI, keep column) is **post-v1** — v1 is hard DROP after confirm only.

### 6.4 Type mistakes

Prefer: add correctly typed column → backfill via API/ingest/agent → DROP old column (confirm). Console warns on `float` for money and `int` overflow risk at first certify.

---

## 7. API sketch (target)

| Method | Path | Notes |
|--------|------|-------|
| GET/PATCH | `/api/v1/knowledge/catalog/products/{id}` | Include `attribute_schema`, `records_enabled`, `records_relation` |
| PUT | `/api/v1/knowledge/catalog/products/{id}/attribute-schema` | Only non-production |
| POST | `/api/v1/knowledge/catalog/products/{id}/certify` | Gate includes schema (+ DDL create) |
| GET | `/api/v1/data-products/{id}/records` | Filter/sort/pagination on typed columns; `production`/`published` only (otherwise `409`) |
| GET | `/api/v1/data-products/{id}/records/{rid}` | |
| POST | `/api/v1/data-products/{id}/records` | Upsert by `external_key` supported |
| PATCH/DELETE | `/api/v1/data-products/{id}/records/{rid}` | DELETE = soft (`deleted_at`); list hides deleted unless `include_deleted=true` |

Query params use **real column names**, not `attrs.foo`.

---

## 8. Agent tools (target)

| Tool | Role |
|------|------|
| `lookup_definition` | Unchanged (glossary) |
| `list_certified_objects` | Unchanged (DP catalog) |
| `list_records` | Filter/limit on bound DP |
| `get_record` | By id or external_key |
| `upsert_record` | Validate schema; allowed when DP bound (no HITL in v1) |
| `delete_record` | Soft delete (`deleted_at`); same bound-DP write policy, no HITL |

---

## 9. Ingest materialization

### 9.1 Binding model (locked)

| Side | Rule |
|------|------|
| **Knowledge → N DPs** | A knowledge base may link **0..N** certified record-bearing DPs (binding table / `knowledge.data_product_ids` + per-link flags). |
| **DP alone** | A DP may have **zero** knowledge links — “isolated” product: rows only via API / agent / hooks. Still gets physical table on certify. |
| **Upsert trigger** | Lives on the **knowledge↔DP link** (and/or knowledge cron settings): flag `materialize_on_reindex` per link. Not a global surprise at certify. |
| **Cron** | Knowledge’s **own** sync/reindex cron (existing ingest schedule). When that run finishes RAG work, for each linked DP with `materialize_on_reindex=true` → enqueue `MaterializeRecordsJob` for that DP×knowledge. Does **not** block vectors. |
| **Manual** | “Materialize now” on knowledge (all linked DPs with records) or on DP (all linked knowledges / selected). |

Default for new links: **`materialize_on_reindex=false`** (opt-in). Isolated DPs: no ingest job unless linked later.

### 9.2 Job behavior

1. Scope = documents of that knowledge × target DP schema.  
2. Per new/changed document: extract → validate → **upsert** by `external_key`. **No** full-table truncate.  
3. Failures → DLQ / findings; RAG stays successful if extract fails.

### 9.3 Rematerialize vs API edits (locked B)

If a row was corrected via API (or agent write counted as manual), a later materialize **must not overwrite** those fields.

| Rule | Behavior |
|------|----------|
| **Provenance** | System col or side map: per-field (or whole-row) mark when last writer was `api` / `agent` / `ingest`. Minimal v1: `manual_override boolean` on row **or** `override_fields text[]` of column names touched by non-ingest writers. |
| **Upsert merge** | Ingest sets a column only if it is **not** in override set (and optionally only if current value is null). New `external_key` → full insert from extract. |
| **Clear override** | Explicit API (`PATCH … clear_overrides` / unset flag) or admin “Allow rematerialize to refill” — then next job may write those fields again. |
| **Reindex alone** | Never truncates; with B, corrected values survive repeated reindex+materialize. |

**Extractor v1 (grill locked):** LLM / structured extract → **0..N records per document** (always; no per-DP cardinality flag). Hard cap **50 records/doc** (truncate + warn in job log).  
The model does **not** invent the field list: it receives the frozen `attribute_schema` (name, type, **description**, optional `extract_hint`) and must fill only those keys.  
Field semantics are **declared on the DP** (admin / promote from discovery suggestions), not inferred ad hoc from each PDF. Graph/RAG may supply *evidence* for values; they do not define the column contract.

---

## 10. Phased delivery (not a JSONB MVP)

| Phase | Scope | Outcome |
|-------|--------|---------|
| **P0 — Contract** | `attribute_schema` column + API edit + CertifyGate checks; no row store yet | Schema is real before storage |
| **P1 — DDL engine** | On certify: `CREATE TABLE`; schema publish: `ALTER ADD` / `ALTER DROP` (confirm) + indexes; GC unbound DPs | Physical store ready |
| **P2 — Records API** | CRUD/list/filter + RBAC + audit | SPA can run without side DB |
| **P3 — Agent tools** | list/get/upsert/delete_record | Agents operate instances |
| **P4 — Ingest materialize** | Job + extractor binding | SFTP/docs → rows |
| **P5 — Scale** | Time partitioning, BRIN, optional Parquet export for tabular analytics | High volume / dual path |

Skipping P0–P1 and shipping JSONB “to learn” is **explicitly rejected** for the OLTP path.

---

## 11. Complexity / risk

`Data product records — XL / ~2–4k LOC / high / migrations+DDL engine+handlers+tools+jobs+UI schema editor / certify E2E + load test filters`

Risks: DDL in prod paths; wrong first-certify types (no in-place type change); PII leakage via tools; runaway table count; extractor quality. Mitigations: additive-only gate, Console warnings (`float`/money, `int` overflow), RBAC, table GC, extractor behind HITL for sensitive DPs.

---

## 12. Grill decisions (before code)

1. ~~Extractor v1?~~ **Locked:** LLM/structured extract; fields via `description` + optional `extract_hint`.  
2. ~~Max fields?~~ **Locked: 32 user fields** (+ system cols; ≤1 user `jsonb`).  
2b. ~~Cardinality/doc?~~ **Locked: B** — always 0..N per doc, hard cap 50 (simpler than a per-DP many/one flag).  
2c. ~~Record identity / external_key?~~ **Locked: C** — if schema declares `natural_key` (business fields), upsert key = those values; else `{document_id}:{index}`.  
2d. ~~RBAC?~~ **Locked: B** — `data_products.records_read` / `data_products.records_write` (not reuse knowledge.*).  
2e. **Reindex vs records:** reindex = RAG only; materialize = separate upsert job (no table truncate).  
2f. ~~Doc delete / orphans?~~ **Locked: C** — soft: set `source_missing=true` (and null `document_id` if needed); do not cascade-delete records; GC/manual later.  
2g. ~~Agent write / delete?~~ **Locked: C + soft delete** — bound DP → upsert + soft-delete free (no HITL); `deleted_at`; hard purge not v1.  
2h. ~~Cross-DP FK?~~ **Locked: C** — defer; v1 no `ref` to other DPs; only knowledge `document_id`.  
2i. ~~Partition?~~ **Locked: C + ladder** — v1 flat table; P5 scale ladder (see §3.5): BRIN → optional `partition_key` RANGE → detach/archive. Never auto-partition on certify.  
2j. ~~Multi-tenant layout?~~ **Locked: A** — one `gratia_records` schema + `dp_<slug>` per DP; tenant via app filter / RLS later (no table/schema-per-tenant in v1).  
3. ~~Partition key~~ see 2i.  
4. ~~Cross-DP FK~~ see 2h.  
5. ~~RBAC?~~ see 2d.  
6. ~~Multi-tenant~~ see 2j.  
7. ~~Migrate job?~~ **Locked: no migrate job.** Same table; **ADD + DROP** (DROP with `gmConfirm` danger + API `confirm_destructive`).  
8. ~~Float UI warning?~~ **Locked: A** — Console help/toast when selecting `float`: prefer `numeric` for money; certify still allows float.  
9. ~~Field soft-hide?~~ **Locked: A** — v1 hard DROP only (with confirm); column deprecate/hide = post-v1 if needed.  
10. ~~Materialize trigger?~~ **Locked:** knowledge↔DP link flag `materialize_on_reindex` (default off); runs on **knowledge cron/reindex**, not certify. Knowledge → N DPs; DP may be **isolated** (no knowledge; API/agent only).  
11. ~~Rematerialize vs API?~~ **Locked: B** — API/agent edits win; ingest upsert skips overridden fields until clear_overrides.  
12. ~~Discovery D1 (PDF/prose DP candidates)?~~ **Locked: C** — L2/L3 (LLM/NER) under profile `standard|deep` proposes `data_product_candidate` (+ suggested fields in evidence); admin Validate/Reject. Prefer **manual** `POST …/discover`; `lite` unchanged (CSV/JSON/graph/PII only). No auto-certify.  
13. ~~Discovery D3 (schema on Validate)?~~ **Locked: A** — promote copies suggested fields → draft `attribute_schema` (admin edits; certify still gates).  
14. ~~Glossary promote quality (G1)?~~ **Locked:** Validate does **not** auto-`production`. Glossary lands **`in_review`**; admin edits definition/owner/synonyms and **publishes** to production (quality gate). Agent `lookup_definition` / bind = production only.  
15. ~~PII handling on Validate (G2)?~~ **Deferred** — future data-rules / handling analysis; not blocking records P0–P4.  
16. ~~Grill closed?~~ **Yes** (2026-11-23). Ready to implement from **P0** (attribute_schema + CertifyGate). D1 L2/L3 and G2 are parallel/later tracks.

---

## 13. Doc / STATUS hooks

- Replace “I4+ Parquet/lookup only” narrative: **I4+ splits into (1) records OLTP (this plan) and (2) Parquet/DuckDB analytics**.  
- After P0 ships: update `AGENT_CONTEXT_PRIMITIVES.md` (catalog tools), `TODO_DONE.md`.  
- Feature surface when implementing: audit, Prom counters, `gm_*` catalog tools, CLI `api` escape, usage attribution on record API.

---

## 14. Summary

| Question | Answer |
|----------|--------|
| JSONB attrs table? | **Not** the system of record for high-volume query/join. |
| Alternative? | **One typed physical table per certified DP** (≤1 user `jsonb`); Parquet/DuckDB only for analytics kinds. |
| Field limit / types? | **32** user fields; `text\|boolean\|int\|bigint\|numeric\|float\|timestamptz\|date\|uuid\|jsonb` (≤1). |
| When are fields declared? | Draft at promote; **required at first certify**; then `ALTER ADD` / `ALTER DROP`. |
| Drop field? | **Yes**, with UI danger confirm + API flag — deletes column data; no migrate job. |
| Migrate job / new table? | **No** by default. Redesign → optional new DP. |
| Agent writes? | Bound DP: upsert + **soft** delete (`deleted_at`); no HITL; hard purge later. |
| Materialize? | Per knowledge↔DP link on knowledge reindex/cron; DP may exist with no knowledge. |
| Rematerialize vs API? | API/agent overrides win (`override_fields`); ingest skips until clear. |
| PDF DP candidates? | L2/L3 under `standard\|deep` (manual scan preferred); lite = CSV/JSON/graph. |
| Schema on Validate? | Copy suggested fields → draft `attribute_schema`. |
| Glossary quality? | Promote → `in_review`; admin publishes to production (not auto). |
| PII handling G2? | Deferred (data rules later). |
| Lazy MVP? | **No** — P0 schema → P1 DDL → P2 API → P3 tools → P4 ingest → P5 scale. |

*End of plan.*
