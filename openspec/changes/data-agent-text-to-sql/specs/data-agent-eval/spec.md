# Spec Delta

## Purpose

Evaluate data-agent ask quality by comparing returned result values to expected answers, so operators can catch regressions without requiring exact SQL string matches.

## ADDED Requirements

### Requirement: Result-oriented cases
A data-agent eval case MUST define a natural-language question and expected values (cells or contains checks). The runner MUST invoke ask (or an equivalent internal Answer path) and pass when every expected value appears in the result rows/columns, ignoring extra columns the agent may add.

#### Scenario: Count question passes with alias variance
- **GIVEN** expected value `99441` for “how many orders”
- **WHEN** the agent returns a row with column `total_orders=99441`
- **THEN** the case passes even if the column name differs from the authoring query

### Requirement: Target binding
Eval suites MUST be able to target a data agent by id (new target kind or dedicated harness). Suites that target eino agents MUST remain unchanged.

#### Scenario: Suite runs against data agent
- **GIVEN** a suite with target kind data_agent and a ready agent id
- **WHEN** the suite run executes
- **THEN** each case calls that agent’s ask path and records pass/fail per case

### Requirement: Ambiguous-question case support
The harness MUST allow cases that require sample entity rows (not only aggregates), so incomplete answers that only summarize can fail.

#### Scenario: Repeat-customer list expected
- **GIVEN** a case that expects at least one `customer_unique_id` in the rows
- **WHEN** the agent returns only aggregate statistics with no id column
- **THEN** the case fails
