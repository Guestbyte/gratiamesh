# UC-11 — Workflow / Job Automation Agent

> **Status: DOCUMENTED · DEFERRED** — do not run UAT yet. Activate when a SOW needs **durable multi-step** processes, not chat Q&A.  
> **Role:** validate agents that **drive** `background_jobs` / webhooks / approvals with persistence, retries, and idempotency.

---

## 1. Problem (Problem First)

**One sentence:** Business or platform processes that span minutes–days (ingest → validate → notify → retry) cannot live only in an in-memory agent loop; they need durable state and recovery.

| Element | Answer |
|---------|--------|
| **Problem** | Chat times out; partial side effects; no resume after crash |
| **Person** | Platform / ops · process owner |
| **Task** | Start or continue a workflow; observe status; handle DLQ; optional HITL |

---

## 2. Gratia surfaces (already exist)

| Surface | Notes |
|---------|--------|
| **`background_jobs`** + worker | SKIP LOCKED, DLQ, reaper |
| Operate → Jobs | Ops UI |
| Knowledge reindex / SQL ingest / DI | Real long jobs |
| Webhooks | Event fan-out (advanced) |
| Platform assistant `gm_*` | Ops via tools (careful with writes) |
| Kill-switch / audit | Production controls |

---

## 3. What “agent” means here

Not “chat forever.” Prefer:

1. Agent **proposes** or **enqueues** a job with idempotent key.  
2. Worker **executes** with retries / backoff.  
3. Agent or UI **reports** status; HITL on failure thresholds.

Chat-only multi-tool loops without persistence are **out of scope** for UC-11 (they belong to tool-calling inside UC-08/09).

---

## 4. Suggested metrics (when activated)

| KPI | Measure |
|-----|---------|
| **Value** | Cycle time of the business process vs manual |
| **Quality** | Success rate; poison-message rate; correct resume after kill |
| **Cost** | Retries; token use of orchestrator; human interventions |

---

## 5. Out of scope for now

- No new UAT L-number until activated.  
- No requirement to pass UC-11 for UC-08/09 sign-off.  
- Not an AI coding / CI factory.

## 6. Activation checklist (later)

1. Pick one real process (e.g. “upload pack → reindex → eval suite → soft-gate notify”).  
2. Document state machine + idempotency keys.  
3. Prove crash mid-job → resume or clean DLQ.  
4. Only then bind an agent façade if it reduces operator load.
