// Package dataagent hosts the self-contained data agent runtime.
//
// V1 (FASE 0 of docs/DATA_AGENT_PLAN.md) provides:
//
//   - Boot: load a Parquet/CSV/Knowledge source into an in-process DuckDB,
//     detect schema, persist to data_agent_schemas.
//   - Answer: text question in -> generated SQL -> validated SQL -> rows out.
//   - SQL validator: whitelist (SELECT only) + max_rows + max_query_time_ms.
//
// FASE 0 ships the boot+answer skeleton plus the SQL validator. The actual
// DuckDB driver integration lands in F0.2/0.3 alongside the 5 hardening
// flags. Health probe (/healthz) is mounted by the api pod when
// GRATIA_ROLE=worker and at least one data agent is enabled.
package dataagent
