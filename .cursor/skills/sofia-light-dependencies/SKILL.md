---
name: gratiamesh-dependencies
description: This skill should be used when the user asks to "upgrade dependencies", "update requirements", "update npm packages", "fix dependency vulnerabilities", "resolve dependency conflicts", or mentions package maintenance in "gratiamesh".
---

# SofIA Light Dependencies

## Purpose

Manage dependency updates in `gratiamesh` with low regression risk and clear verification evidence.
Prefer controlled updates through project commands and minimal change sets.

## Dependency Update Workflow

1. Define update scope (security fix, compatibility, maintenance).
2. Apply updates in the smallest viable batch.
3. Review lockfile and transitive impact.
4. Run relevant tests.
5. Report changes, risks, and rollback path.

## Standard Commands

- Update frontend deps: `make update-front`
- Frontend dependency audit: `make lint-front`
- Update backend deps: `make update-backend`
- Backend dependency audit: `make lint-backend`

## Validation Commands

- Backend regression: `make test-backend`
- Frontend regression: `make test-front`
- Flow regression when needed: `make test-e2e`

## Risk Controls

- Avoid mixing unrelated refactors in dependency update PRs.
- Upgrade critical runtime dependencies first, optional tooling second.
- Prefer pinning or constrained ranges when upstream instability is detected.
- Record notable breaking changes and required code migrations.

## Conflict Resolution Guidelines

- Resolve one ecosystem at a time (`backend` or `frontend`).
- Re-run lockfile generation after conflict fixes.
- Validate imports/APIs affected by major-version changes.
- Re-test only impacted surfaces first, then broader regression.

## Output Expectations

- Packages updated (direct + notable transitive)
- Why update was needed
- Test/audit commands executed
- Failures encountered and fixes applied
- Remaining risks and next maintenance step

## Additional Resources

- `../../../../Makefile`
- `../../../../backend/requirements.txt`
- `../../../../frontend/package.json`
- `../../../../README.md`
