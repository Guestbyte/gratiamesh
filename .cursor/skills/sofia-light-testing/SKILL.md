---
name: gratiamesh-testing
description: This skill should be used when the user asks to "run tests", "validate changes", "fix failing tests", "run pytest", "run vitest", "run playwright", or mentions "gratiamesh tests" and "regression checks".
---

# SofIA Light Testing

## Purpose

Validate `gratiamesh` changes with the project test workflow and fast feedback loops.
Prefer `Makefile` commands over ad-hoc command variants to keep execution consistent.

## E2E policy (agent default)

After **any change that can affect behavior**, validate with the **smallest E2E scope that covers the change** — not the full Playwright suite by default.

1. Map the change to one or a few spec files under `frontend/e2e/` (e.g. LLM UI → `e2e/llms-crud.spec.ts`, Knowledge → `e2e/knowledge.spec.ts`, settings → `e2e/settings*.spec.ts`).
2. Run **targeted E2E**:
   - `make test-e2e-targeted E2E_ARGS="e2e/<archivo>.spec.ts"`
   - Optional: several files: `E2E_ARGS="e2e/a.spec.ts e2e/b.spec.ts"`
   - Optional: by test title: `E2E_ARGS='-g "nombre del test"'` (Playwright `--grep`).

3. **Before** running a **full** E2E (`make test-e2e`), **ask the user explicitly** in natural language, for example:
   - *"¿Quieres que ejecute además la suite E2E completa (`make test-e2e`)?"*

4. If the user asks for a full regression or says "run all e2e", run `make test-e2e`.

Stack: E2E needs services up; for heavy flows use `make dev-e2e` (see repo README / Makefile help).

## Core Workflow

1. Identify the scope of the change.
2. Select the smallest relevant test target first.
3. Run tests with `make` commands.
4. Analyze failures and isolate root cause.
5. Re-run affected tests, then run broader regression if the user wants it.

## Test Commands

- Backend tests: `make test-backend`
- Frontend unit tests: `make test-front`
- E2E **full** (Playwright, todo): `make test-e2e`
- E2E **acotado** (recomendado tras un cambio localizado): `make test-e2e-targeted E2E_ARGS="…"` (ver Makefile `help`)

## Practical Sequence

For backend-only changes:

1. Run `make test-backend`
2. Fix failures
3. Re-run `make test-backend`

For frontend-only changes:

1. Run `make test-front`
2. Fix failures
3. Re-run `make test-front`

For UI / integration / uncertain impact:

1. Run targeted unit/backend tests as needed
2. Run **`make test-e2e-targeted`** con el/los `e2e/*.spec.ts` afectados
3. Preguntar si ejecutar `make test-e2e` completo; solo entonces correr toda la suite

## Failure Triage

When a test fails, classify quickly:

- Assertion mismatch: validate expected behavior and fixtures.
- Environment/setup issue: verify dependencies and service availability.
- Flaky timing issue: retry once, then stabilize synchronization in test.
- Contract mismatch (API/UI): align backend schema and frontend usage.

## Reporting Style

Report concise test outcomes:

- Command executed
- Pass/fail status
- Primary failing test names
- Suspected root cause
- Applied fix and retest result

## Additional Resources

- `../../../Makefile` (raíz `gratiamesh/`) para comandos canónicos
- `../../../README.md` para el stack local
