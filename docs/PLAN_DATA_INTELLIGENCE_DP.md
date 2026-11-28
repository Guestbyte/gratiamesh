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

| Phase | Scope | Complexity | ~LOC | Risk | Surface |
|-------|--------|------------|------|------|---------|
| **A** | DI On/Off + flags migration + embedded graph write path + Graph tab + probes | L | ~800–1.2k | **high** (graph ownership rewrite) | migrations, graphsvc, knowledge UI, probes |
| **B** | LLM DP propose + `product_key` cluster + auto-create + mat:on | L | ~800–1.2k | **medium** (LLM nondeterminism, cost) | discovery, jobs, promote |
| **C** | Data Products page + rich list/filter API | M | ~400–600 | low | frontend, handlers |
| **D** | Pending fields + drift toggle + rediscover + Accept→ALTER | M | ~500–700 | **medium** (DDL on production) | dataproducts, API, UI |
| **E** | CLI + `gm_*` + audit/KPIs/Prom/docs | M | ~400–600 | low | cli, platformassist, metrics |
| **F** | Legacy graph reapply runbook + optional migrate helper | S–M | ~150–400 | **high** if destructive without backup | ops docs, optional script |

**Epic overall:** **XL** · ~3–4.5k LOC · risk **high** (A+F graph model) / **medium** (B+D) · deps: DI LLM configured, Goose migration for flags, feature-surface pass on ship.

Order: **A → B → C → D → E**; **F** runbook before any prod cutover that deletes graph-only KBs.

---

## 7. Risks (what can bite)

| Risk | Why | Mitigation |
|------|-----|------------|
| **Graph model break** | Today extract targets linked `source_type=graph` KBs; DI embeds into files KB | Phase A: dual-read (legacy link OR self), then write-self; UI hides create graph-only; F for cleanup |
| **Token / LLM cost** | Every sync with DI On runs extract + DP propose | Drift-on-sync default off; probe on save; job budgets; metrics on DI runs |
| **product_key churn** | LLM renames keys → duplicate candidates | Stable key prompt + reject denylist; admin rename/merge later |
| **Pending field → ALTER** | Accept on production changes live table used by agents | Accept = additive only; audit; refuse drop/rename via pending path |
| **Reindex storms** | DI after every sync amplifies worker load | Incremental graph by chunk; dedupe jobs; schema_only mode |
| **Destructive reapply** | Backup→delete→recreate loses graph-only rows if backup skipped | Mandatory runbook checklist; dry-run list of graph KBs; no silent delete in migrate |
| **Profile migration** | `lite/standard/deep` → boolean DI | Goose: map `off`→off, else→on + warning in UI once; keep column or replace with `di_enabled` |
| **Agent bind surprise** | Auto-create + mat fills rows but not bindable until certify | UI copy; Q6 locked |

---

## 8. Test coverage (mandatory before “done”)

### 8.1 Automated

| Layer | What | How |
|-------|------|-----|
| **Unit** | profile/DI flag normalize; `product_key` upsert; pending accept merges schema; reject denylist; probe request shape | `*_test.go` next to discovery/dataproducts/handlers |
| **Integration (PG)** | Promote/auto-create DP + mat link; Accept pending → `ALTER` additive; records still CRUD; graph nodes land on **same** knowledge_id | `DATABASE_URL` + `make test` / targeted packages |
| **Boundary** | agents still no raw db imports | existing `TestBoundaryAgentsNoPersistence` |
| **Platform catalog** | new `gm_*` registered | `go test ./internal/platformassist/` |
| **CLI** | list/get DP, schema put, reject, di run (or api wrappers) | `make test-cli` + smoke against bare compose |
| **E2E** | Knowledge DI toggles + probes fail path; Data Products list/filter; pending Accept; Certify; Reject no-recreate | Playwright `e2e/console/` (extend `discover-knowledge` + new `data-products.spec.ts`) |

### 8.2 Manual / smoke (Cloud or VPS)

1. Four-KB fixture path: Clientes (XLSX/CSV), Contratos (PDF), Facturas (doc), General (mix) → expect multi-DP from General.  
2. DI Off → no graph extract / no new DP LLM.  
3. Drift off + sync → no pending fields; **Rediscover schema** → pending appears.  
4. Reject candidate → second DI run does not recreate same `product_key`.  
5. Agent bind: Candidate invisible/unusable; production tools work.  
6. Embed + DI LLM probe: bad id → save blocked.

### 8.3 Done gate

- [ ] Phase tests green for shipped phase  
- [ ] Feature-surface rows addressed (API/CLI/`gm_*`/audit/KPIs/Prom/Grafana/docs)  
- [ ] No merge of A without embedded-graph integration test  
- [ ] No merge of D without additive-ALTER test on production-status DP  

---

## 9. Reapply / migrate current knowledges

### 9.1 Soft migrate (default, non-destructive)

On deploy of phase A (Goose):

| Current row | Action |
|-------------|--------|
| `discovery_profile = 'off'` | `di_enabled = false` |
| `lite` / `standard` / `deep` | `di_enabled = true`; auto-create **false**; schema-drift-on-sync **false** |
| Files/S3/365/… KB with DI true | Next reindex uses **embedded** graph target = self (if extract LLM set) |
| Existing Gold DPs / records | **Untouched** |
| Findings / `in_review` DPs | Keep; new DI upserts by `product_key` |

Admin after upgrade: open each KB → confirm DI LLM (probe) → optional enable auto-create / drift → **Run DI** or wait for sync.

### 9.2 Graph-only knowledges (hard reapply — grill Q15)

**Do not** auto-delete. Ops/maintainer:

1. **Inventory:** list `source_type = 'graph'` + agent links.  
2. **Backup:** export documents/files that feed those graphs (and optional JSON dump of nodes/edges if needed for audit).  
3. **Map:** which files KB should own the embedded graph going forward.  
4. **Delete** graph-only knowledge (after backup).  
5. **Recreate / enable DI On** on the files KB; Run DI → graph tab fills; DPs re-proposed.  
6. **Re-link** agents to files KB / certified DPs (not old graph id).

Helper (phase F, optional): `make`/CLI `knowledge di-migrate-graph --dry-run` listing victims + suggested target KB; apply only with `--execute` after backup ack.

### 9.3 Re-run DI on existing corpora (“reapply”)

For KBs that already have docs and old lite findings:

1. Set DI On + DI LLM (probe OK).  
2. `POST …/discover?mode=full` or UI **Run DI**.  
3. Review Data Products; Certify as needed.  
4. Enable `mat:on` (auto-create already sets it) → reindex to fill rows.  
5. Optionally enable schema-drift-on-sync later.

Idempotent: same `product_key` upserts; rejected keys stay suppressed.

---

## 10. Mapping from old discovery profiles

| Old | New |
|-----|-----|
| `off` | DI Off |
| `lite` / `standard` / `deep` | DI On (full corpus); flags auto-create/drift default off |
| Separate graph knowledge | Embedded graph when DI On; hard reapply §9.2 |

---

## 11. Explicit deferrals

- P5 partitions / Parquet analytics.
- G2 fine-grained PII policy engine beyond schema hints.
- Auto-merge columns without Accept.
- Graph-only collections as first-class create path.
- Automatic silent delete of legacy graph KBs.
- Time estimates (complexity / LOC / risk only).
