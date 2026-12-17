# Meridian Mutual — SQL lab source (UC-09)

Synthetic relational database for **UC-09 SQL / Data Ops Agent** validation on GratiaMesh
(Connections + Data Agents + read-only probe).

## Provenance (CC-BY-4.0)

Entity model generated from **[Strata Insurance Corpus](https://github.com/NikolaiSachok/strata-insurance-corpus)**  
`seed=42` · `profile=full` · `--no-render` (model only; no PDFs/images in this fixture).

```
@misc{strata_insurance_corpus,
  title  = {Strata Insurance Corpus: a synthetic multi-format document-RAG benchmark},
  author = {Sachok, Nikolai},
  year   = {2026},
  url    = {https://github.com/NikolaiSachok/strata-insurance-corpus}
}
```

All rows are **synthetic** (fictional Meridian Mutual Insurance SE). Realistic-looking PII is intentional
redaction-test material from upstream — treat as sensitive in shared demos.

## Size (join-friendly)

| Table | Rows |
|-------|------|
| `meridian.agents` | 15 |
| `meridian.adjusters` | 10 |
| `meridian.policyholders` | 80 |
| `meridian.policies` | 120 |
| `meridian.claims` | 80 |

Claims by status (seed 42): closed 46 · open 23 · denied 11.  
Policy lines: bop · homeowners · personal_auto. Holders across DE/FR/ES/IT/NL/IE.

## Load on Postgres (VPS / local)

```bash
# Example: port-forwarded or Compose Postgres (adjust DSN)
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f fixtures/sql/meridian-mutual/01_schema_and_seed.sql
```

Creates schema **`meridian`** + views `v_policy_summary`, `v_claim_detail`.

Then in Gratia Console: **Discover → Connections** → Postgres DSN pointing at this DB  
(search_path or qualify `meridian.*`) → Probe → bind a **Data Agent** (read-only).

## Files

| File | Role |
|------|------|
| `01_schema_and_seed.sql` | DDL + INSERTs + views |
| `02_example_queries.sql` | Manual join / aggregation checks |
| `eval-questions.jsonl` | Starter NL questions for a future UC-09 eval suite |

## Regenerate (maintainers)

```bash
git clone https://github.com/NikolaiSachok/strata-insurance-corpus.git
cd strata-insurance-corpus
pip install faker   # enough for --no-render
PYTHONHASHSEED=0 python3 -m generator.run --seed 42 --out /tmp/strata-full-model --profile full --no-render
# then re-run the conversion script used to emit 01_schema_and_seed.sql
```

Do **not** commit Strata PDFs/JPGs here — document corpus for UC-08 stays on the VPS download of Strata `sample/` / HF.
