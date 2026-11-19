# Spec Delta

## Purpose

Governed natural-language questions over a single tabular data-agent source: the system generates SQL, validates it as read-only, executes it, and returns rows with auditability.

## ADDED Requirements

### Requirement: Registry available for ask
On worker role startup the system MUST load enabled data agents into an in-memory registry used by ask. When the Console or API cannot execute DuckDB locally, ask MUST be forwarded to a worker-capable path and MUST NOT silently return success without running SQL.

#### Scenario: Ask succeeds when worker registry is ready
- **GIVEN** an enabled data agent with status `ready` and a loaded worker registry
- **WHEN** a permitted user calls `POST /api/v1/data-agents/{id}/ask` with a non-empty question
- **THEN** the response includes generated SQL, validity flags, columns, and rows (or a structured error from validation/engine)

#### Scenario: Ask unavailable without execution path
- **GIVEN** no worker registry and no configured ask handoff
- **WHEN** a user calls ask
- **THEN** the system returns a clear unavailable error (not empty rows)

### Requirement: Real schema at boot
On boot the system MUST detect the live schema of the materialised `data` table (column names and types) and row count, persist them in `data_agent_schemas`, and use that schema for SQL generation. Stub or hardcoded schemas MUST NOT be used when the backend can describe the table.

#### Scenario: Boot persists detected schema
- **GIVEN** a CSV/Parquet source that loads successfully
- **WHEN** the agent boots
- **THEN** `data_agent_schemas.schema_json` lists the real columns/types and `row_count` reflects a count query

### Requirement: LLM generates SELECT SQL
Ask MUST use the data agent’s configured LLM to produce a single SELECT (or WITH…SELECT) against table `data`, given the question, detected schema, and optional schema hints. The generated SQL MUST pass through the existing read-only validator before execution.

#### Scenario: Valid generated SQL is executed
- **GIVEN** a ready agent and a question answerable from `data`
- **WHEN** ask runs
- **THEN** the LLM-produced SQL is validated, executed, and returned in `generatedSql` with `sqlValid=true`

#### Scenario: Invalid SQL is rejected without engine mutate
- **GIVEN** the LLM emits a non-SELECT or forbidden statement
- **WHEN** validation runs
- **THEN** the engine does not execute it and the response reports `sqlValid=false` with an error message

### Requirement: Bounded SQL repair
When validation or engine execution fails with a recoverable SQL error, the system MUST retry SQL generation up to a fixed small budget (default ≤3 attempts), feeding the error text back to the model. After the budget is exhausted, ask MUST stop and return the last error without further LLM calls.

#### Scenario: Typo recovered from engine message
- **GIVEN** a first SQL attempt references a missing column and DuckDB suggests candidates
- **WHEN** repair is enabled
- **THEN** a subsequent attempt may succeed and the invocation records duration across attempts

### Requirement: Truncation signal
When applying `max_rows`, the system MUST detect whether more rows exist (N+1 pattern) and MUST set `truncated=true` in the ask response when the result was capped. Clients MUST be able to show that the answer set is incomplete.

#### Scenario: Result capped
- **GIVEN** `max_rows=100` and a query that matches more than 100 rows
- **WHEN** ask returns
- **THEN** at most 100 rows are returned and `truncated` is true

### Requirement: Query time bound
Ask execution MUST respect `sql_validator_config.max_query_time_ms` (clamped to a platform ceiling). Runaway queries MUST be cancelled via context deadline.

#### Scenario: Slow query cancelled
- **GIVEN** a configured `max_query_time_ms` of 2000
- **WHEN** the engine query exceeds that budget
- **THEN** ask returns an error indicating timeout/cancellation

### Requirement: Invocation audit
Every ask MUST persist an invocation row with question, final SQL, validity, errors, row/column counts, duration, and truncation when available. LLM token usage for generation/repair MUST be attributable in `usage_log` when the gateway records usage.

#### Scenario: Invocation list shows last ask
- **GIVEN** a successful ask
- **WHEN** the user lists invocations for that agent
- **THEN** the latest entry matches the question and generated SQL
