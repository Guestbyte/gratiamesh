---
name: gratiamesh-debug
description: This skill should be used when the user asks to "debug issue", "investigate error", "check logs", "diagnose failing endpoint", "find root cause", or mentions unexpected behavior in "gratiamesh".
---

# SofIA Light Debug

## Purpose

Diagnose issues in `gratiamesh` quickly with reproducible steps and evidence-based conclusions.
Prefer the project `Makefile` commands for logs, stack control, and focused validation.

## Debug Workflow

1. Reproduce the issue with minimal steps.
2. Capture recent logs and error signals.
3. Form one concrete hypothesis at a time.
4. Run the smallest verification step.
5. Apply fix and confirm with targeted tests.

## Useful Commands

- Start stack: `make dev`
- Stop stack: `make dev-down`
- Stream logs: `make logs`
- Inspect recent logs: `make logs-tail`
- Search error patterns: `make logs-errors`

## Root Cause Discipline

- Separate symptom from cause.
- Avoid broad refactors during active incident diagnosis.
- Confirm the hypothesis with a direct test before coding.
- Preserve a short timeline of findings and actions.

## Verification After Fix

- Run nearest test suite first (`make test-backend` or `make test-front`)
- Run `make test-e2e` when integration flow can be affected
- Re-check logs for residual errors

## Additional Resources

- `../../../../Makefile`
- `../../../../README.md`
