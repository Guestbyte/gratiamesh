---
name: gratiamesh-frontend
description: This skill should be used when the user asks to "change frontend", "update UI", "fix frontend bug", "add frontend feature", "run vitest", or mentions "gratiamesh frontend" and "playwright e2e".
---

# SofIA Light Frontend

## Purpose

Implement frontend updates in `gratiamesh/frontend` while preserving user flows and test coverage.
Use project scripts through `Makefile` whenever possible.

## Frontend Change Workflow

1. Identify affected components, state handlers, and API calls.
2. Apply the smallest UI/logic change that satisfies the requirement.
3. Keep component responsibilities narrow and reusable.
4. Add or adjust tests for behavior changes.
5. Run `make test-front`; run `make test-e2e` for flow-level impacts.

## UI and State Practices

- Keep side effects isolated and explicit.
- Avoid hidden coupling between unrelated views/components.
- Preserve existing UX patterns unless redesign is intentional.
- Handle loading, empty, and error states explicitly.

## Validation Sequence

1. `make test-front`
2. Fix failures
3. Re-run `make test-front`
4. Run `make test-e2e` when interaction flows changed

## Additional Resources

- `../../../../frontend/` for source files
- `../../../../README.md` for local run/test notes
- `../../../../Makefile` for canonical commands
