---
name: gratiamesh-observability
description: This skill should be used when the user asks to "inspect logs", "improve observability", "trace a request", "add diagnostics", "investigate production-like issue", or mentions monitoring and telemetry in "gratiamesh".
---

# SofIA Light Observability

## Purpose

Improve troubleshooting and operational visibility in `gratiamesh` using logs, traces, and reproducible diagnostics.
Use `Makefile` commands as the default operational interface.

## Observability Workflow

1. Reproduce the symptom with minimal deterministic steps.
2. Collect logs from relevant services.
3. Correlate events across backend/frontend boundaries.
4. Identify missing signals (fields, context, error metadata).
5. Add minimal instrumentation and re-validate.

## Log-First Commands

- Follow logs live: `make logs`
- Read recent logs: `make logs-tail`
- Search common failure patterns: `make logs-errors`
- Start local stack: `make dev`
- Stop local stack: `make dev-down`

## Instrumentation Guidelines

- Log structured key-value context for critical operations.
- Include correlation identifiers where available.
- Log external provider failures with sanitized cause and retry context.
- Avoid logging secrets, tokens, or full sensitive payloads.

## Error Diagnosis Checklist

- What request/action triggered the issue?
- Which component emitted first failure signal?
- Is failure deterministic or intermittent?
- Is fallback/retry behavior visible in logs?
- Is there enough context to reproduce from logs alone?

## Validation Sequence

1. Reproduce issue
2. Capture logs before fix
3. Implement instrumentation/fix
4. Reproduce again and compare signals
5. Run impacted tests (`make test-backend` or `make test-front`)

## Additional Resources

- `../../../../Makefile`
- `../../../../README.md`
- `../../../../backend/`
- `../../../../frontend/`
