# Education quickstart — GratiaMesh Core

Guide for **schools, NGOs, and SMBs** deploying GratiaMesh with data sovereignty and pedagogical oversight.  
Rough time: **< 30 min** to first RAG chat (after `make dev`).

Related: [`ETHICAL_USE.md`](ETHICAL_USE.md) · [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md) · [`presets/education/`](../presets/education/) · [`STATUS.md`](../STATUS.md)

---

## 1. Requirements

- Docker + Compose
- API key for at least one LLM provider (OpenAI, Anthropic, Google…) for Bifrost
- ~4 GB free RAM for the full stack

---

## 2. Deployment (4 containers)

```bash
# repo root
cp .env.example .env
# Edit OPENAI_API_KEY (or other) in .env
make secrets-init
make dev
```

| URL | Use |
|-----|-----|
| http://localhost:8080 | API + UI (login `root` / `root` — **change in production**) |
| http://localhost:4321 | UI with hot reload (optional) |
| http://localhost:8080/docs | OpenAPI |

See [`README.md`](../README.md) for service details.

### `edu-minimal` profile (recommended)

Copy variables from [`presets/education/edu-minimal-compose/env.education.example`](../presets/education/edu-minimal-compose/env.education.example) into your `.env`:

- Conservative rate limit
- Suggested daily quota documentation for students (when `users.daily_token_limit` exists — G0)
- Langfuse disabled by default in classrooms

---

## 3. First class (90 min) — suggested script

| Min | Activity |
|-----|-----------|
| 0–15 | Context: AI is not a person; limits and bias ([`literacy-pack-es`](../presets/education/literacy-pack-es/) Skills) |
| 15–30 | Admin: create knowledge (upload PDF or bounded **git** / **web** sync) |
| 30–45 | Import **tutor-with-citations** preset (manual via API/UI per [`presets/education/README.md`](../presets/education/README.md)) |
| 45–70 | Students: chat with tutor agent; review cited chunks |
| 70–90 | Debrief: which sources the model used; when not to trust it |

---

## 4. Education presets

| Preset | Use |
|--------|-----|
| [`tutor-with-citations`](../presets/education/tutor-with-citations/) | Tutor with mandatory citations, student quota 15k/day (rule YAML) |
| [`exam-mode`](../presets/education/exam-mode/) | No external tools; course knowledge only |
| [`literacy-pack-es`](../presets/education/literacy-pack-es/) | 5 digital literacy Skills |
| [`ngo-transparency-pack`](../presets/education/ngo-transparency-pack/) | NGO: reports with source traceability |

In G0 import is **manual** (CRUD API/UI); G2 will add manifest Import/Export.

---

## 5. Roles and groups (RBAC fit)

Until G1 the product still has `admin`/`user`. The permissions plan maps the classroom as follows:

| Persona | RBAC role | Typical group | UI |
|---------|----------|--------------|-----|
| Coordinator / IT | `admin` | `coordinators` | full `/admin` |
| Teacher | `developer` (+ trim) or **custom** role | `teachers` | `/admin` knowledge + agents |
| Student | `operator` | `students` / `class-*` | `/app` only |

Detail: [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) **§1** (grill: no system `teacher` role in P0). Quotas by role/group: §6.

---

## 6. Token quotas (students)

Design: [`GUARDRAILS_RULES.md`](GUARDRAILS_RULES.md).

| Phase | How |
|------|------|
| **G0 (planned)** | `daily_token_limit` per user + 403 block |
| **G1** | `token_quota` rule for `student` role |
| **G2** | Quota per group/class |

Until then: limit use with global rate limit and teacher supervision.

**Difference:** `rate_limit_per_minute` = abuse prevention; **token_quota** = pedagogical daily budget.

---

## 7. AI and minors

- Do not replace adult supervision for minors.
- Avoid email, SMS, or autonomous browsing tools on `student` accounts (`exam-mode` preset).
- Age policy and session length: `session_max_duration` rules (G2).
- Sensitive content: block list in `content_blocklist` guardrail (G2).

---

## 8. Offline / local models (orientation)

GratiaMesh routes inference via **Bifrost**. For local models:

1. Deploy Ollama/vLLM on your network.
2. Register the provider in Bifrost (`/v1/providers`).
3. Select that LLM on the agent.

Reduces cloud dependency and cost; requires adequate hardware. Detail: [`docs/LLM_PROVIDERS_PLAN.md`](LLM_PROVIDERS_PLAN.md).

---

## 9. Admin checklist before opening the classroom

- [ ] `root` password changed
- [ ] [`ETHICAL_USE.md`](ETHICAL_USE.md) read and adapted to center policy
- [ ] Course knowledge indexed (`ready` or `degraded` understood)
- [ ] Tutor agent with **tutor mode** system prompt (no final exam answer)
- [ ] Quotas or rate limits configured
- [ ] Plan if the model hallucinates (teacher corrects in public)

---

## 10. NGO and SMB (variants)

| Profile | Focus |
|--------|---------|
| **NGO** | Knowledge web/git; `ngo-transparency-pack` preset; in-country data |
| **SMB** | One internal agent + S3/drive; FinOps quotas; no `student` role |

---

## 11. Bridge to Enterprise

Regulated public universities or ENS centers: SSO (Keycloak), OWL/SHACL reports, multi-tenant — **GratiaMesh Enterprise**. Core is enough for pedagogical pilot and first courses.

Commercial contact: maintainer channels (see `docs/OPEN_SOURCE_STRATEGY.md`).