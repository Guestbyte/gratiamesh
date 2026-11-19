# Spec Delta

## Purpose

Admin Console flows for configuring data agents, inspecting detected schema and hints, running Ask playground queries, and reviewing recent invocations without leaving Build → Data Agents.

## ADDED Requirements

### Requirement: Create and edit with schema hints
The Create/Edit form MUST capture name, source (parquet/csv/knowledge), LLM, validator JSON, enabled flag, and an optional free-text `schema_hints` field for domain traps. Hints MUST be stored with the agent and injected into SQL generation.

#### Scenario: Admin saves hints
- **GIVEN** an admin with `data_agents.create` or `data_agents.update`
- **WHEN** they save an agent with schema hints describing ID semantics
- **THEN** a later ask includes those hints in the generation context

### Requirement: Schema preview on detail
For a ready agent the UI MUST show the detected schema (columns/types) and row count from the API, or an explicit empty/failed state with `last_error`.

#### Scenario: Ready agent shows columns
- **GIVEN** an agent with status `ready` and a persisted schema
- **WHEN** the admin opens detail or the Ask dialog
- **THEN** column names and types are visible without calling ask

### Requirement: Ask playground result layout
The Ask dialog MUST accept a natural-language question and, after run, display: generated SQL (monospace), a tabular preview of rows, `truncated` badge when set, validation/engine errors, and duration. Raw JSON-only dumps MUST NOT be the primary presentation.

#### Scenario: Truncated result is obvious
- **GIVEN** an ask response with `truncated=true`
- **WHEN** the dialog renders
- **THEN** a truncated indicator is shown next to the row count

### Requirement: Invocation history in Console
From the data-agent list or detail, the admin MUST be able to view recent invocations (question, SQL validity, duration, error) using the existing invocations API.

#### Scenario: View last failures
- **GIVEN** prior ask calls including a failed validation
- **WHEN** the admin opens invocation history
- **THEN** failed entries show `sqlValid=false` or the error field

### Requirement: Confirm destructive delete
Deleting a data agent MUST use the global confirm dialog (`gmConfirm`), not `window.confirm`.

#### Scenario: Delete cancelled
- **GIVEN** the delete confirm dialog is shown
- **WHEN** the admin cancels
- **THEN** the agent remains and no DELETE request is sent
