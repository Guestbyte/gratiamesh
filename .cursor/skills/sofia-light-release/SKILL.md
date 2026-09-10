---
name: gratiamesh-release
description: This skill should be used when the user asks to "prepare release", "validate final changes", "build docker image", "check version", "run final regression", or mentions deployment readiness for "gratiamesh".
---

# SofIA Light Release

## Purpose

Prepare and validate release-ready changes for `gratiamesh` with consistent checks and packaging.
Use `Makefile` commands as the default execution interface.

## Release Readiness Workflow

1. Confirm scope and impacted layers (backend/frontend/e2e).
2. Run required tests.
3. Validate version metadata in `VERSION`.
4. Build production image.
5. Report release evidence clearly.

## Validation Commands

- Backend: `make test-backend`
- Frontend: `make test-front`
- E2E (if flow impacted): `make test-e2e`
- Build image: `make docker-build`

## Packaging Notes

- `make docker-build` tags image as `gratiamesh:<VERSION>` and `gratiamesh:latest`.
- Keep release notes aligned with behavior changes and migration needs.
- Avoid release confirmation without explicit test/build evidence.

## Release Report Checklist

- Commit range or change summary
- Tests executed and results
- Built artifact tags
- Known risks or follow-up actions

## Additional Resources

- `../../../../VERSION`
- `../../../../Makefile`
- `../../../../Dockerfile`
