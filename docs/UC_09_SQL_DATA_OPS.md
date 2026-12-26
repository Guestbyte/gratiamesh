# UC-09 — SQL / Data Ops Agent

> **Role:** platform validation + services wedge for **safe NL → SQL** over a real relational schema.  
> **Not** part of UC-08 (document hub). Complementary: same Meridian Mutual fiction, **tabular truth** instead of PDFs.  
> **Status:** fixture ready · **UAT on VPS when you schedule it** (after or beside UC-08).

---

## 1. Problem (Problem First)

**One sentence:** Ops / analysts need answers from operational databases without granting open SQL write access or leaking schemas, with measurable accuracy on joins and aggregations.

| Element | Answer |
|---------|--------|
| **Problem** | Ad-hoc SQL to DBA / risky BI copies / LLM invents numbers |
| **Person** | Data steward · BI · claims ops · platform admin |
| **Task** | Question in natural language → **read-only** SQL → result + short explanation |

---

## 2. Gratia surfaces

| Surface | Use |
|---------|-----|
| **Connections** | Postgres DSN to Meridian schema; Probe |
| **SQL Data Products (Mode A)** | Discover candidate `sql_query` DPs from Connection, certify with PII/RLS/Glossary, bind to agent (`query_data_products`) |
| **Direct SQL (Mode B)** | Optional direct read-only Connection binding in `agents.context_policy.sql_connections` (`inspect_sql_schema_*`, `query_sql_connection_*`) |
| **Optional** | SQL ingest → Knowledge if you also want RAG over extracts (not required for core UC-09) |
| **Eval** | Import [`fixtures/sql/meridian-mutual/eval-questions.jsonl`](../fixtures/sql/meridian-mutual/eval-questions.jsonl) |
| **FinOps / audit** | Token usage + tool invocation log on Ask |

**Out of scope:** coding agents; unsupervised DDL/DML; replacing UC-08 document RAG.

---

## 3. SQL source — Meridian Mutual (from Strata)

Prepared fixture (not tiny):

[`fixtures/sql/meridian-mutual/`](../fixtures/sql/meridian-mutual/)

| Table | Rows (seed 42, Strata `full`) |
|-------|-------------------------------|
| agents | 15 |
| adjusters | 10 |
| policyholders | 80 |
| policies | 120 |
| claims | 80 |

**Relationships:**  
`policyholders 1—* policies *—* claims`; `agents 1—* policies`; `adjusters 1—* claims`.  
Views: `meridian.v_policy_summary`, `meridian.v_claim_detail`.

**Provenance:** Strata Insurance Corpus model (`profile=full`, `--no-render`), CC-BY-4.0 — see fixture README.

### Load

```bash
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f fixtures/sql/meridian-mutual/01_schema_and_seed.sql
```

Smoke: `fixtures/sql/meridian-mutual/02_example_queries.sql`.

---

## 4. Metrics

| KPI | Measure |
|-----|---------|
| **Value** | Minutes to answer vs waiting on DBA / spreadsheet |
| **Quality** | Correct counts/sums on join queries; **refuse writes** (eval MM-SQL-08) |
| **Cost** | Tokens per Ask; query latency; failed probes |

---

## 5. Validation ladder (when you run it)

| Step | Action |
|------|--------|
| S0 | Load SQL fixture into Postgres reachable from Gratia |
| S1 | Connection + Probe OK |
| S2 | Data Agent Ask: count open claims (= 23 for this seed) |
| S3 | Join question (open claims in ES + premium) |
| S4 | Multi-hop: claim → policy premium |
| S5 | Refuse / no-op on write prompt |
| S6 | Optional: eval suite from `eval-questions.jsonl` |

Do **not** block UC-08 sign-off on this ladder.

---

## 6. Relation to UC-08

| | UC-08 | UC-09 |
|---|--------|--------|
| Truth | Documents (Strata files) | Tables (`meridian.*`) |
| Agent shape | Support Hub leaf + RAG | Data Agent + SQL tools |
| Shared fiction | Meridian Mutual | Meridian Mutual |

Same brand story, **different harness path**.
