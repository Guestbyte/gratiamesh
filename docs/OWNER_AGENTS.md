# Ownership and incident response (agents)

Template for **ARS test 28** (organizational readiness). Fill in with real people for the environment where GratiaMesh runs.

**Product model (identity):** the accountable sponsor lives in the DB (`agents.sponsor_id`), not only in this table. See [`PLAN_AGENT_IDENTITY.md`](PLAN_AGENT_IDENTITY.md). This page remains the escalation / on-call runbook; populate it from real sponsors.

## Per agent or automated flow

| UI id / name | Owning area | Escalation contact | Technical on-call (first line) | Runbook / link |
|--------------|-------------|--------------------|--------------------------------|----------------|
| *e.g. `support-indicator`* | *Product / Support* | *…* | *…* | *`/docs/` or wiki* |

## Platform (mesh)

| Scope | Owner | Escalation | Notes |
|-------|-------|------------|-------|
| Knowledge / feedback requests (`POST …/knowledge/feedback`) | * | * | Define consumption from product/dashboard |
| Agent kill-switch (ARS test **21**) | *…* | *…* | `PATCH …/agents/{id}/enabled` with `enabled: false`; inference **`/raw`** and **`POST …/knowledge/chat/completions`** ⇒ **403**; `/metrics`: `gratiamesh_agent_kill_switch_blocks_total`. |
| Inference `/raw`/LLM timeouts and guardrails | * | * | Vars `SOFIA_APP_CHAT_*` |
| Vector indexes / ingest | * | * | Reindex on embedding model change |

## Recommended reviews

- **Quarterly:** review this table before major agentic releases.
- After any serious incident: update escalation and gaps found.

*When this document is complete,* link it from the team’s internal process if applicable; the file in the repo is minimal evidence that the process exists.