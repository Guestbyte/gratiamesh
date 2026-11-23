# Plan — Harden metric data products (Gold)

> **Status:** **implemented** (P0–P2 on main).  
> **Parent:** Gold catalog (`gratia.data_products` / `gratia.glossary`, CertifyGate).  
> **Related:** [`OWL.md`](OWL.md) §10.1–10.3 · [`PLAN_DATA_PRODUCT_RECORDS.md`](PLAN_DATA_PRODUCT_RECORDS.md) (`kind=metric` definition-only) · Vu Trinh semantic-layer thesis (consumption ≠ modeling).  
> **Non-goals:** Cube/LookML/MetricFlow compiler · warehouse joins engine · OLAP materialization of metric values · new ontology store next to Gold.

---

## 0. Problem

`CertifyGate` **already** hard-fails `kind=metric` without `formula` + `grain`, and always requires `owner_function` (`internal/dataproducts/gate.go`). Promote/certify paths call the gate.

That is not enough for agents:

1. **Glossary link optional** — a production metric can exist with no `glossary.data_product_id`; `lookup_definition("GMV")` can miss the DP even when the metric row exists.
2. **Anchors not enforced** — OWL: *metrics anchored*; without anchors the agent cannot see which entities/events the formula sits on.
3. **Agent tools hide the contract** — `list_certified_objects` omits `formula` / `grain` / `anchors`; `lookup_definition` returns `data_product_id` but does not hydrate the metric contract.
4. **Console gap** — Certified catalog UI edits attribute schema / certify / records; no first-class edit of formula / grain / anchors / glossary link before certify.
5. **Bypass surface** — sqlc has `UpdateDataProductStatus`; keep certify as the only path to `production`/`published` for metrics (or re-run gate on any status write).

Without (1–4), “certified metric” is a badge; the LLM still invents SQL or guesses from chunks.

---

## 1. Vocabulary (this plan)

| Term | Meaning |
|------|---------|
| **Metric DP** | `data_products` row with `kind=metric`. Definition-only (no `records_enabled` table). |
| **Formula** | Human/agent-readable computation string (not executable Cube SQL in v1). |
| **Grain** | Declared aggregation unit (`one row per quarter`, `per customer·day`, …). |
| **Anchors** | JSON list of related Gold names / DP ids (entities/events the metric depends on). |
| **Glossary link** | `glossary.data_product_id` → this metric (canonical term + synonyms). |

---

## 2. Target behavior

When an admin certifies a metric DP to `production`:

| Check | Severity |
|-------|----------|
| `formula` non-empty | hard (exists) |
| `grain` non-empty | hard (exists) |
| `owner_function` non-empty | hard (exists) |
| ≥1 production glossary term with `data_product_id = this DP` | **new hard** |
| `anchors` non-empty (array length ≥ 1) | **new hard** |
| `records_enabled` must be false for metric | **new hard** (or auto-force false) |

When an agent bound to glossary/DPs asks about a term:

1. `lookup_definition(term)` → definition + owner + **embedded metric contract** if linked DP is `kind=metric` and production (`formula`, `grain`, `anchors`, `name`).
2. `list_certified_objects(kind=metric)` → same contract fields on each item.
3. If term not modeled → `found=false` / gap (unchanged).

Humans and agents share the same catalog rows (OWL principle 8).

---

## 3. Scope by phase

### P0 — Gate + agent surface (ship first)

**Complexity:** S–M · **~150–250 LOC** · **risk:** low · **surface:** `dataproducts/gate.go`, `handlers/knowledge_discovery.go`, `tools/catalog.go`, tests.

1. Extend `CertifyInput` with `HasGlossaryLink bool`, `AnchorCount int` (or pass anchors already present).
2. New gate items: `metric_glossary_link`, `metric_anchors`; for `kind=metric` also `metric_no_records` if `RecordsEnabled`.
3. `CertifyDataProduct` (+ promote path in `discovery/promote.go`): query glossary by `data_product_id`; feed gate.
4. `lookup_definition`: if `data_product_id` set, load DP; if production metric, attach `metric: { name, formula, grain, anchors, owner_function }`.
5. `list_certified_objects`: include `formula`, `grain`, `anchors` for DPs (esp. metrics).
6. Tests: gate failures; tool JSON shape; Acme-style GMV fixture expectation in unit test (no full E2E required in P0).

### P1 — Admin edit path

**Complexity:** M · **~200–400 LOC** · **risk:** low–medium · **surface:** API + Knowledge catalog UI.

1. `PATCH /api/v1/knowledge/catalog/products/{pid}/metric-contract` (or generic draft patch): `formula`, `grain`, `anchors`, optional `owner_function`. Only while status certifiable (`draft` / `in_review` / … per `StatusIsCertifiable`).
2. Glossary publish/link UI: bind existing production/draft glossary term → DP (reuse publish flow; ensure `data_product_id` set before certify).
3. Console: on catalog card when `kind=metric`, show formula/grain/anchors editor + “link glossary term” instead of (or above) attribute-schema/records.
4. Gate checklist already returned by certify — surface missing `metric_glossary_link` / `metric_anchors` in UI (same `g2-gate` pattern).

### P2 — Hardening / hygiene (optional same PR or follow-up)

- Audit `certify` / metric-contract patch (`audit.Record`).
- Reject or gate-wrap any future use of `UpdateDataProductStatus` → `production` without CertifyGate.
- Docs: one paragraph in `STATUS.md` + pointer from `OWL.md` §10.1 (metric = Gold DP, not Cube).
- Feature surface checklist (shipped):
  - **API** done (`metric-contract`, certify gate fields, glossary `data_product_id` on publish)
  - **Audit** done (`data_product.certify`, `data_product.metric_contract`; glossary.publish already)
  - **Dashboard KPIs** N/A — no new inventory count worth a Home tile
  - **Prometheus / Grafana** N/A — no new ops traffic path
  - **Assistant `gm_*`** deferred — use Console / `gratiamesh api`; promote if admins edit metrics from chat
  - **CLI** escape: `gratiamesh api PATCH /api/v1/knowledge/catalog/products/{id}/metric-contract`
  - **Usage attribution** N/A
  - **Docs** STATUS + this plan

---

## 4. Explicitly out of scope

| Item | Why |
|------|-----|
| SQL generation from `formula` | Formula is certified **meaning**, not a query engine. Data agent / external SL can consume later. |
| Auto-sync graph nodes ↔ metric DP | Graph memory ≠ Gold; see §6. |
| Full glossary CRUD outside Knowledge | Exists via discovery validate + publish; P1 only needs **link to DP**. |
| Platform ontology changes | Agents/tools/knowledge stay platform; this plan only hardens **domain** metric objects. |

---

## 5. Verification

| Phase | Check |
|-------|--------|
| P0 | `go test ./internal/dataproducts/ ./internal/tools/ ./internal/handlers/ -count=1` (targeted) |
| P0 | Certify metric without glossary link → gate fail; with link + formula + grain + anchors → `production` |
| P0 | Agent tool JSON includes formula/grain for bound metric |
| P1 | Manual Console: edit metric contract → certify → bind agent → `lookup_definition("GMV")` returns formula |
| Docs | `STATUS.md` one-liner when shipped |

---

## 6. Product note — glossary + graph vs domain ontology

See companion answer in the implementing PR/commit message / chat: **glossary + knowledge graph CRUD are necessary but not sufficient** for domain ontology. Gold = glossary **+** certified `data_products` (all kinds) **+** agent bindings. Graph knowledge is a traversal/memory store, not the certification authority.

---

## 7. Decision log (ponytail)

| Decision | Choice | Rejected |
|----------|--------|----------|
| Where metrics live | Existing `data_products.kind=metric` | New `metrics` table / Cube model |
| Formula semantics v1 | Opaque certified string | Executable SQL AST |
| Glossary requirement | Hard gate on certify | Soft warning |
| Anchors | Hard gate, ≥1 | Optional forever |
| Agent API | Hydrate in existing tools | New `resolve_metric` tool (add only if lookup proves clumsy) |

---

## 8. Estimation (repo matrix)

| Item | Complexity | ~LOC | Risk | Surface | Verification |
|------|------------|------|------|---------|--------------|
| P0 gate + tools | S–M | ~200 | low | gate, handlers, catalog tools | unit tests |
| P1 API + Console | M | ~300 | low | routes_knowledge, knowledge.astro | certify smoke |
| P2 audit/docs | S | ~50 | low | audit, STATUS | checklist |
