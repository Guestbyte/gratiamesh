# Plan — Close the data-product gap for agents

> **Status:** **implemented** (`v0.22.0`, P0–P4; Grafana panels, dashboard KPIs and units/`x-gm-*` deferred).  
> **Trigger:** Modern Data 101 — *Every AI Breakdown Begins with a Data Product Gap* (Tanusri Mishra, 2026-12-01): AI failures often sit on missing **contract / ownership / schema enforcement / honest specification** at the handoff; agents remove the human attention subsidy.  
> **Parent:** Gold catalog + quality (`migrations/00087_data_contracts.sql`) · [`PLAN_DATA_PRODUCT_RECORDS.md`](PLAN_DATA_PRODUCT_RECORDS.md) · [`PLAN_HARDEN_METRIC_DP.md`](PLAN_HARDEN_METRIC_DP.md) · [`OWL.md`](OWL.md) §10 · [`PRODUCT_MAP.md`](PRODUCT_MAP.md).  
> **Non-goals:** Cube/LookML/dbt semantic layer · warehouse medallion rewrite · SHACL/OWL reasoner · forcing every RAG chunk through typed rows · calendar estimates.

---

## 0. Problem (functional)

GratiaMesh already ships the **vocabulary** of data-as-product (DI → candidates → CertifyGate → Gold → agent bind → `lookup_definition` / records). What is still weak is **runtime promise-keeping** when an agent is the consumer:

| Article promise | Today (evidence) | Failure mode |
|-----------------|------------------|--------------|
| **Contract** enforced at handoff | `validation_status` set by `QualityCheckJob`; agent bind only **soft-warns** on `failed` (`handlers/agents.go` `validateDataProductBindings`). Catalog/record tools **do not refuse**. | Stale/broken DP still feeds answers. |
| **Ownership** with halt authority | `owner_function` is catalog metadata. Per-agent `enabled` + global `runtimeconfig` kill-switches exist but are not framed as DP/agent ownership ops. Dead tool bindings can linger. | Knight/Power-Peg class: something runs with no clear stopper. |
| **Schema enforcement** in transit | Records DDL after certify is strong. Agent path has `ValidateToolArguments` (JSON Schema) in `supervisor_leaf.go`. **Empty schema = no field checks.** Materialize **skips** soft failures and still marks job ok. Unstructured extract can coerce identifiers. | Excel/gene-name class on ingest; weak tool schemas look fine until wrong action. |
| **Honest specification** | Freshness rules + eval MVP + optional `eval_hard_gate` on **agent update** — **not** on DP certify/bind. No “claim vs measured” panel. Completeness/validity rules mostly placeholders in the job. | Builder.ai class: production badge without measured SLO. |

**Norte funcional:** if the contract or schema is broken, the agent **stops or declares the gap** — it does not improvise. Ops sees **who** can halt. Production shows **claim next to measured**.

---

## 1. Re-score (impact × complexity × risk)

Dimensions per `AGENTS.md` §14 (no calendar time).

| ID | Workstream | Impact (if shipped) | Complexity | ~LOC | Risk | Why this score (code evidence) |
|----|------------|---------------------|------------|------|------|--------------------------------|
| **W1** | Contract **consumption policy** (reject at boundary) | **High** — closes the article’s primary agent gap | **S–M** | ~150–250 | **Medium** | Status + warn path already exist; add policy + gate in catalog/record tools. Risk = sudden refusals if default=`fail`. **Default must stay `warn`.** |
| **W2** | **Ownership ops** surface (halt + dead bindings) | **Medium** — ops clarity; kill paths already work | **M** | ~200–350 | **Low–Medium** | Reuse `agents.enabled` + `runtimeconfig`. Mostly Console + list endpoints + audit. Low inference risk. |
| **W3** | **Honest SLO** (claim vs measured; optional bind gate) | **High** (trust) / **Medium** (code) | **M** (P0 freshness) → **L** (full) | ~250–500 | **Medium** | Reuse `quality_rules` + `validation_status`. Eval hard-gate pattern exists for agents — mirror carefully. Risk = over-blocking certify. Gate **opt-in**. |
| **W4** | **Materialize / ingest fail-closed** + anti-coercion | **High** for record-bearing DPs from docs | **L** | ~400–700 | **High** | Soft-skip today is intentional throughput; fail-closed drops recall. Needs per-field policy + metrics. |
| **W5** | **Tool schema completeness** (semantics beyond types) | **Medium–High** | **M** (tighten) → **L–XL** (units/x-gm) | ~300 / ~800+ | **High** | `ValidateToolArguments` already runs when a schema is registered. Gap = empty schemas, shallow HTTP `ValidateInvokeArgs`, no units. Requiring schemas breaks legacy tools. |

### Priority order (lazy + impact)

```
W1 → W2 → W3(P0) → W4 → W5
```

Ship **W1 first**: smallest diff, highest closure of the article thesis for Gold-bound agents.  
**W5 last**: most blast radius; half the battle is already won by existing JSON Schema validation.

### Impact × risk matrix (ship decision)

| | Low risk | Medium risk | High risk |
|--|----------|-------------|-----------|
| **High impact** | — | **W1**, **W3** (opt-in gates) | **W4** |
| **Medium impact** | **W2** | — | **W5** (if require-all) |

---

## 2. Vocabulary (this plan)

| Term | Meaning |
|------|---------|
| **Consumption policy** | Per-DP (optional agent override): what the **agent runtime** does when `validation_status` is `failed` / `degraded` / `unknown`. Values: `warn` \| `refuse`. |
| **Refuse** | Catalog/record tools return structured error (`code=data_contract_failed`); no side effects; model may declare gap. |
| **Ops owner** | `owner_function` (business) + optional `owner_user_id` (platform user who can halt). v1 can keep function-only + admin halt. |
| **Dead binding** | Tool/MCP/sandbox command still attached to an agent but `enabled=false`, missing, or deprecated. |
| **SLO panel** | UI/API: declared rules + last `validation_status` + `last_checked_at` + optional eval suite link. |
| **Fail-closed materialize** | Doc that cannot satisfy attribute schema → counted failure; job reports failure ratio; optional hard-fail job. |
| **Anti-coercion field** | Attribute flag (e.g. `coerce: false` / `format: identifier`) — extractors must not strip leading zeros or reinterpret type. |

---

## 3. Target behavior (acceptance)

### W1 — Contract consumption

1. DP gains `consumption_policy` (`warn` default, `refuse` optional) — column or nested under settings JSON; prefer **column** for queryability.  
2. On agent bind: if any bound DP is `failed` and policy=`refuse` → **hard 400** (not soft warn). If `warn` → keep today’s warning.  
3. At tool time (`list_certified_objects`, `lookup_definition` when linked DP failed, all record tools): if policy=`refuse` and status in `{failed}` (configurable: also `degraded`?) → return  
   `{"ok":false,"error":{"code":"data_contract_failed","validation_status":"…","detail":"…"}}`  
   and do **not** read/write records.  
4. Prometheus: `gratia_data_contract_refused_total{tool=,status=}`.  
5. Console: badge already shows status; add policy toggle on DP detail + agent bind chips show refuse/warn.

**Default for `degraded`:** still allow (warn) in v1 — only `failed` refuses when policy=`refuse`.

### W2 — Ownership ops

1. Agent edit / Operate: **Halt** control (existing `PATCH enabled=false`) promoted + copy “owner can stop this”.  
2. Optional: `GET /api/v1/agents/{id}/binding-health` → dead tools, failed DP contracts, disabled children.  
3. DP detail: show `owner_function` + link “agents bound” + last contract check.  
4. Audit already on enable/disable where present — ensure halt is audited.

### W3 — Honest SLO (P0)

1. Treat enabled `freshness` rule + `validation_status` as the production SLO strip on DP + agent bind UI (“claim: max_age 24h · measured: failed 3h ago”).  
2. Setting `data_product_bind_requires_passed` (app_settings, default **false**): when true, bind rejects `failed` and optionally `unknown`.  
3. Docs: certify still requires quality_rules present (already); measuring remains QualityCheckJob.  
4. **Defer:** completeness column ratios, eval suite as certify gate (reuse `eval_hard_gate` patterns only if product asks).

### W4 — Materialize / ingest

1. `MaterializeRecordsJob`: track `upsert_ok` / `upsert_fail` / `skip`; if `fail_closed=true` on DP (or job arg) and fail ratio > threshold → job error (not ok).  
2. Attribute schema: `coerce` default true for numbers; `false` for identifier-like fields → pass-through string, no Normalize-style stripping in extract.  
3. Console: last materialize summary on DP.

### W5 — Tool schemas

1. **P0 tighten:** agent MCP path uses same depth as `ValidateToolArguments` when `input_schema` present (not only HTTP `ValidateInvokeArgs` required-keys).  
2. Soft metric: agents with tools whose schema is empty → Console warning “untyped tool”.  
3. **Defer XL:** `x-gm-unit` / currency annotations and unit conversion — only if a concrete UC demands it. Document that JSON Schema types ≠ units.

---

## 4. Phased delivery

### P0 — W1 Contract refuse (ship first)

**Complexity:** S–M · **~150–250 LOC** · **risk:** medium · **impact:** high  

| # | Task | Files (expected) |
|---|------|------------------|
| 0.1 | Migration: `data_products.consumption_policy TEXT NOT NULL DEFAULT 'warn' CHECK (IN ('warn','refuse'))` | `migrations/NNNNN_dp_consumption_policy.sql` |
| 0.2 | sqlc: get/update policy; expose in `dataProductToMap` | `queries/*.sql`, handlers |
| 0.3 | Shared helper `dataproducts.ConsumptionAllowed(status, policy) (allow bool, code string)` | `internal/dataproducts/consumption.go` + test |
| 0.4 | Gate catalog + record tools before work | `internal/tools/catalog.go`, `catalog_records.go` |
| 0.5 | Harden bind: refuse policy + failed → error | `handlers/agents.go` `validateDataProductBindings` |
| 0.6 | Prom counter + alert optional reuse | `internal/metrics/prometheus_data_products.go` |
| 0.7 | Console toggle + chip | `data-products.astro`, agent bind chips |
| 0.8 | Unit tests: allow/refuse matrix; tool feedback shape | `*_test.go` |
| 0.9 | `make frontend-embed` | — |

**Done when:** agent bound to `refuse` + `failed` DP cannot `list_records` / upsert; `warn` still works with warning.

### P1 — W2 Ownership ops

**Complexity:** M · **~200–350 LOC** · **risk:** low–medium · **impact:** medium  

| # | Task |
|---|------|
| 1.1 | `binding-health` endpoint (or embed in `GET agent`) |
| 1.2 | Console Halt + health strip on agent edit |
| 1.3 | DP → bound agents list (query reverse bind) |
| 1.4 | Audit + docs OPERATIONS one-liner |

**Done when:** admin can halt agent in one click from the same place that shows failed contracts / dead tools.

### P2 — W3 SLO strip + optional bind gate

**Complexity:** M · **~250–400 LOC** · **risk:** medium · **impact:** high  

| # | Task |
|---|------|
| 2.1 | API fields: `slo_summary` derived from quality_rules + validation_status + last_checked_at |
| 2.2 | UI claim vs measured on DP + agent bind |
| 2.3 | `app_settings.data_product_bind_requires_passed` (default false) |
| 2.4 | Tests for setting on/off |

**Done when:** production DP shows measured status next to freshness claim; optional global bind gate works.

### P3 — W4 Materialize fail-closed

**Complexity:** L · **~400–700 LOC** · **risk:** high · **impact:** high  

| # | Task |
|---|------|
| 3.1 | Job counters + `fail_closed` / threshold on DP or job payload |
| 3.2 | Attribute `coerce` flag; extract paths honor it |
| 3.3 | Prom + Console last run summary |
| 3.4 | Fixture test: leading-zero SKU preserved when coerce=false |

**Done when:** fail_closed job fails on systematic upsert errors; identifier fields not silently rewritten.

### P4 — W5 Tool schema tighten

**Complexity:** M then optional L · **risk:** high if mandatory  

| # | Task |
|---|------|
| 4.1 | Ensure MCP agent invokes validate via full JSON Schema when schema non-empty (align with `ValidateToolArguments`) |
| 4.2 | Console warning for empty-schema tools on agent |
| 4.3 | (Defer) units / `x-gm-*` vocabulary |

**Done when:** malformed MCP args fail closed in agent path same as leaf tools; empty schema is visible debt, not silent.

---

## 5. Explicitly out of scope

- Replacing Gold with an external catalog (DataHub, Collibra).  
- Executable metric SQL / Cube.  
- Blocking **all** RAG chunk retrieval on contract fail (too wide; refuse applies to **certified object tools** first).  
- HITL durable inbox (separate plans).  
- Completeness/validity job depth (Parquet/DuckDB — see discovery/records deferrals).  
- Forcing every legacy tool to have a schema in P0–P2.

---

## 6. Feature surface checklist (per phase)

Address on ship (done / N/A / deferred):

| Surface | P0 W1 | P1 W2 | P2 W3 | P3 W4 | P4 W5 |
|---------|-------|-------|-------|-------|-------|
| API | policy PATCH + maps | binding-health | slo_summary + setting | materialize summary | (existing invoke) |
| Audit | policy change | halt (ensure) | setting change | fail_closed toggle | N/A |
| Dashboard KPIs | N/A or refused count | N/A | N/A | materialize fail count | N/A |
| Prometheus | refused_total | kill already | N/A | materialize fail | invalid_tool already |
| Grafana | defer panel | defer | defer | defer | N/A |
| `gm_*` | optional get/set policy | optional halt | N/A | N/A | N/A |
| CLI | `api` escape OK; promote if hot | same | same | same | same |
| Usage attribution | N/A | N/A | N/A | N/A | N/A |
| Docs | STATUS + PRODUCT_MAP one line | OPERATIONS | STATUS | plan note | STATUS |

---

## 7. Test plan (implementation)

| Phase | Automated | Manual / smoke |
|-------|-----------|----------------|
| P0 | Matrix unit tests policy×status; tool refuse JSON | Bind refuse+failed → chat tool error; warn path unchanged |
| P1 | Handler test health payload | Halt → 403 on `/v1` agent path |
| P2 | Setting gate test | UI claim/measured strip |
| P3 | SKU coerce fixture; job fail_closed | Reindex materialize summary |
| P4 | MCP args invalid → feedback | Console empty-schema warning |

Always: `DATABASE_URL=… make test` for touched packages; `make frontend-embed` after UI.

---

## 8. Rollout / defaults (safety)

| Knob | Default | Rationale |
|------|---------|-----------|
| `consumption_policy` | `warn` | Zero behavior change for existing tenants |
| `data_product_bind_requires_passed` | `false` | Opt-in honesty gate |
| Materialize `fail_closed` | `false` | Opt-in; avoid mass job failures |
| Require tool schemas | **not** in P0–P2 | Debt visible first |

---

## 9. Implementation notes (for the coding agent)

1. **Reuse, don’t fork:** `validation_status`, soft warn, `ValidateToolArguments`, kill-switch, CertifyGate, QualityCheckJob.  
2. **One helper for allow/refuse** — all catalog/record tools and bind validation call it (ponytail: one guard, all callers).  
3. **Structured tool errors** mirror `invalid_tool_arguments` shape (`ok/error/code`) so the model can react.  
4. **No silent omit** of feature-surface rows when shipping a phase.  
5. **VERSION:** each shipped phase that changes product behavior → `fix:` patch bump + STATUS bullet (see `version-bump` / sofia-light-release). Docs-only commit for this plan file: no bump.  
6. Start coding at **§4 P0**; do not batch P3–P4 into the first PR/commit series.

---

## 10. References

- Article: [Every AI Breakdown Begins with a Data Product Gap](https://moderndata101.substack.com/p/ai-breakdown-begins-with-data)  
- Code anchors:  
  - `internal/jobs/worker_quality_check.go`  
  - `internal/handlers/agents.go` (`validateDataProductBindings`)  
  - `internal/tools/catalog.go` / `catalog_records.go`  
  - `internal/agents/tool_arguments.go` / `supervisor_leaf.go`  
  - `internal/jobs/worker_materialize_records.go`  
  - `internal/dataproducts/gate.go`  
- Related plans: `PLAN_DATA_PRODUCT_RECORDS.md`, `PLAN_HARDEN_METRIC_DP.md`, `PLAN_DATA_INTELLIGENCE_DP.md`
