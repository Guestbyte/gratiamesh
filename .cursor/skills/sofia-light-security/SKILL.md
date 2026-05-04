---
name: gratiamesh-security
description: This skill should be used when the user asks to "security review", "harden api", "check vulnerabilities", "review auth and validation", "prevent prompt injection", or mentions security risks in "gratiamesh".
---

# SofIA Light Security

## Purpose

Apply practical security checks and fixes for `gratiamesh` backend and frontend changes.
Prioritize high-impact risks and validate with project commands from `Makefile`.

## Security Review Workflow

1. Identify exposed entry points (API routes, file inputs, external model/provider calls).
2. Validate input handling and error exposure.
3. Review authentication/authorization assumptions for affected endpoints.
4. Check secret handling and configuration safety.
5. Run relevant verification commands and report residual risk.

## API Security Checklist

- Validate request payloads with strict schemas.
- Reject unexpected fields when route contract requires strictness.
- Return sanitized errors; avoid leaking stack traces or internal details.
- Enforce clear auth requirements on non-public endpoints.
- Apply rate-limit awareness on expensive endpoints.

## LLM and RAG Safety Checklist

- Validate and sanitize user-provided context before retrieval/use.
- Bound prompt and context size to avoid abuse and excessive cost.
- Avoid blindly trusting retrieved content or tool outputs.
- Add guardrails for prompt-injection patterns in knowledge flows.

## Dependency and Secret Hygiene

- Avoid hardcoded credentials or tokens in source files.
- Read secrets from environment/config paths only.
- Keep dependency updates controlled and verified with tests.

## Validation Commands

- Backend tests: `make test-backend`
- Frontend tests: `make test-front`
- Dependency checks (frontend): `make lint-front`
- Dependency checks (backend): `make lint-backend`

## Reporting Format

- Risk found
- Severity (high/medium/low)
- Evidence (file/surface)
- Fix applied
- Verification status
- Remaining risk

## Additional Resources

- `../../../../Makefile`
- `../../../../README.md`
- `../../../../backend/`
- `../../../../frontend/`
