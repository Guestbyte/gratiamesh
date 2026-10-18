---
name: gratiamesh-backend
description: This skill should be used when the user asks to "change backend API", "add FastAPI endpoint", "modify knowledge routes", "update backend logic", "fix backend bug", or mentions "gratiamesh backend".
---

# SofIA Light Backend

## Purpose

Implement backend changes in `gratiamesh/backend` with predictable structure and safe validation.
Prefer existing project patterns and `Makefile`-driven checks.

## Backend Change Workflow

1. Locate impacted module in `backend/api`, `backend/services`, or related packages.
2. Update request/response models before route logic when schemas change.
3. Keep handlers small and move business logic to service layers when complexity grows.
4. Add or update tests near affected behavior.
5. Run `make test-backend` from project root.

## Endpoint Practices

- Validate input early and return clear HTTP errors.
- Preserve response shape compatibility unless change is explicit.
- Keep route functions focused on transport concerns.
- Centralize reusable logic in service/helper modules.

## Test Strategy

- Update nearest existing tests first.
- Add regression tests for bug fixes.
- Prefer deterministic fixtures over implicit environment assumptions.

## Additional Resources

- `../../../../backend/api/` for current route patterns
- `../../../../backend/tests/` for backend testing style
- `../../../../Makefile` for standard execution commands
