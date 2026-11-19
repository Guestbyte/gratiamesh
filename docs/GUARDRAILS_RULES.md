# Guardrails rules — declarative schema (GratiaMesh v2)

> Status: **design** — P0 implementation in [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md); backlog [`TODO.md`](../PUBLIC_ROADMAP.md) § P0.  
> Framework: human-centered AI — AI is not neutral, participatory ethics (exportable policies), prudence in quotas and adoption.  
> Strategy: [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0 and §8; product detail in `docs/OPEN_SOURCE_STRATEGY.md` and `PUBLIC_ROADMAP.md`.

**Rules** are policies evaluated at runtime **before or after** critical paths: chat, agent run, tool call, ingest. They do not replace human responsibility; they make it **auditable and configurable** per deployment.

---

## 1. Principles

1. **Exportable:** versioned JSON/YAML in repo or imported via API (future Import/Export).
2. **Precedence:** the most restrictive applicable rule wins (see §3).
3. **Separation:** `rate_limit_per_minute` (HTTP abuse prevention) ≠ `token_quota` (period budget) ≠ `spend_cap` / `max_retries` (**per-run** ceiling / loop, ADP-style responsibility).
4. **Not a Tool:** quota is not “invoked”; it is **enforced** in middleware / agent runtime.

---

## 2. Rule model (v0)

```yaml
id: string                    # unique in the deployment
kind: string                  # see §4
attach_to: user | role | group | agent | global
attach_id: string             # e.g. "student", group UUID, agent UUID
enabled: true
priority: 100                 # higher = evaluate first (optional)
metadata:
  label: "Daily student quota"
  ethical_principle: prudence  # optional documentation traceability
spec: {}                      # fields per kind
```

Planned storage: `gratia.guardrail_rules` table (JSONB `spec`) or files in `presets/*/guardrails.*.yaml` until API exists.

---

## 3. Limit resolution (`token_quota`, `spend_cap`, `max_retries`)

Evaluation order (most specific first; within each level, the **lowest** effective limit):

| Order | Source | Field / rule |
|-------|--------|----------------|
| 1 | User | `users.daily_token_limit` (G0) or rule `attach_to: user` |
| 2 | Group / class | `groups.daily_token_limit` (G2) |
| 3 | Role | rule `attach_to: role`, e.g. `student` |
| 4 | Agent | rule `spend_cap` / `max_retries` (`attach_to: agent`) or agent config defaults |
| 5 | Global | `app_settings` default or rule `attach_to: global` |
| — | No value | No token limit (HTTP rate limit only) |

**Time window (`token_quota`):** `period: hour | day | week | month` + `window_timezone` (IANA, e.g. `Europe/Madrid`).

**Per-run ceiling (`spend_cap` / `max_retries`):** no calendar period; reset when each `agent run` starts (or completions session tied to a run id). Complements daily quota: a user may have daily budget while an agent still cannot burn it in one loop.

**Measured usage (`token_quota`):** sum `tokens_in + tokens_out` in `gratia.usage_log` for `user_id`, filtering configured `sources` (`session`, `agent`, `raw`).

**Measured usage (`spend_cap`):** token sum for the current run (accumulator in `agentrun` / chat agent path).

**Action on exceed:** `on_exceed: block | warn` — `block` → HTTP 403 (pre-check) or forced run end with auditable message (in-run); `warn` → header/log without cutting off.

---

## 4. Rule kinds (catalog)

| `kind` | Purpose | Phase | Main spec |
|--------|-----------|------|----------------|
| `token_quota` | Token limit per period | G0 user field → G1 engine | `limit_tokens`, `period`, `on_exceed`, `sources` |
| `spend_cap` | Token ceiling (opt. cost) **per run** | G1.6 | `max_tokens_per_run`, optional `max_estimated_usd`, `on_exceed` |
| `max_retries` | LLM/tool loop cap per run | G1.6 | `max_llm_calls`, `max_tool_rounds`, `on_exceed` |
| `doom_loop` | Repeated pattern detection (same tool+args consecutively) | G1.6+ ✅ UI 2026-11 | `doom_loop_threshold` in `agents.run_budget` (0=off); synthetic nudge, not hard stop; badge in Operate → Runs |
| `tool_allowlist` | Allowed tools only | G3 ✅ 2026-11 | Runtime: `agents.tool_policy.allow[]` (empty = no allowlist). Preset: [`presets/education/exam-mode/`](../presets/education/exam-mode/) |
| `tool_denylist` | Forbid tools (email, computer use…) | G3 ✅ 2026-11 | Runtime: `agents.tool_policy.deny[]` (deny wins over allow). Agent UI editor |
| `require_rag_citation` | Response requires cited chunks | G1 / G2 | `min_sources: 1`, optional `knowledge_ids` |
| `content_blocklist` | Block categories in input/output | G2 | `patterns`, `categories` |
| `session_max_duration` | Max session time (minors) | G2 | `max_minutes` |
| `pii_masking` | Mask before LLM | Enterprise+ | see OWL |

### Example: `token_quota` (education preset)

```yaml
id: edu-student-daily-tokens
kind: token_quota
attach_to: role
attach_id: student
spec:
  period: day
  limit_tokens: 15000
  window_timezone: Europe/Madrid
  on_exceed: block
  message: "You have reached your daily AI quota. Come back tomorrow or contact your teacher."
  sources: [session, agent, raw]
```

See [`presets/education/tutor-with-citations/guardrails.student-15k-day.yaml`](../presets/education/tutor-with-citations/guardrails.student-15k-day.yaml).

### Example: `spend_cap` + `max_retries` (enterprise agent)

```yaml
id: ent-internal-help-run-budget
kind: spend_cap
attach_to: agent
attach_id: internal-help   # slug or UUID
spec:
  max_tokens_per_run: 50000
  on_exceed: block
  message: "This agent reached the run token ceiling. Rephrase the question or contact platform."
---
id: ent-internal-help-max-retries
kind: max_retries
attach_to: agent
attach_id: internal-help
spec:
  max_llm_calls: 12
  max_tool_rounds: 8
  on_exceed: block
  message: "The agent used the maximum number of steps. Review tools/logs or reduce task complexity."
```

Product origin: ADP responsibility (Layer 3) — avoid expensive loops; see private `docs/OPEN_SOURCE_STRATEGY.md` §3.3 and [`PLAN_GUARDRAILS_IMPLEMENTATION.md`](PLAN_GUARDRAILS_IMPLEMENTATION.md) G1.6.

---

## 5. Enforcement points (native)

| Route | Pre-check |
|------|-----------|
| `POST /api/v1/playground/sessions/{id}/run` | `token_quota` with `used + EstimateInputTokens(message)` |
| `POST /api/v1/agents/{id}/run` | same + in-run counters (`llm_calls`, `tool_rounds`, tokens) |
| `POST /v1/chat/completions` | same (`EstimateInputTokens(body)`); API key → user; agent model → agent+llm |
| `POST /v1/responses` | same (`EstimateResponsesInputTokens(body)`); same subjects; see [`PLAN_RESPONSES_API.md`](PLAN_RESPONSES_API.md) §4.5 |
| Post-response | `require_rag_citation` (if no chunk metadata → 422 or re-prompt) |

Suggested metric: `gratiamesh_guardrail_blocks_total{kind,attach_to}` (`kind` includes `spend_cap`, `max_retries`).

---

## 6. Implementation roadmap

| Phase | Deliverable | Status |
|------|------------|--------|
| **G0** | Legacy `users.daily_token_limit` column (superseded by `token_quota` JSONB) | superseded by G1 |
| **G1** | `internal/guardrails/` package; UI-first `token_quota`; `spend_cap`/`max_retries` in `agents.run_budget` | ✅ |
| **G2** | Post-response `require_rag_citation` + doc presets | ✅ (minimum); groups/import pack ⬜ |
| **G3** | Per-agent `tool_policy` allow/deny + doom-loop UI + Operate invocations | ✅ 2026-11-17 |
| **G2+** | Tool `export_session_sources`; Skills loader | ⬜ |

---

## 7. Relationship with other mechanisms

| Mechanism | Role |
|-----------|-----|
| **Tool** | Agent actions (`search_knowledge`, `export_session_sources`) |
| **Skill** | Instructions and UI banners (disclaimer, tutor mode) |
| **Template / Preset** | Bundle agent + knowledge + rules + skills |
| **OWL / Enterprise** | ENS semantic rules; Core uses declarative subset |

Preset reference: [`presets/education/README.md`](../presets/education/README.md).