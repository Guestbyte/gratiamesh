# GTM-focused UAT — use cases and simulation

> **Purpose:** validate that GratiaMesh delivers the **experiences** promised by GTM (governed context + eval with your data), not only that the console loads.  
> **Companion:** [`UI_MANUAL_TEST.md`](UI_MANUAL_TEST.md) walks screens and controls; **this document** walks **value journeys** by persona and configuration complexity.  
> **Sources:** [`GTM_POSITIONING.md`](GTM_POSITIONING.md), [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.5, [`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md) (L17), [`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) (UC-01/02/07), [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md), [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md), [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md), [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md), [`PLAN_FIRST_RUN_WIZARD.md`](PLAN_FIRST_RUN_WIZARD.md).

---

## 1. How to use this script

### 1.1 Marks (same as UI manual)

| Mark | When |
|-------|--------|
| `OK` | Case meets objective and success criteria. |
| `FAIL` | Incorrect behavior, 5xx error, serious hallucination where the case requires grounding. |
| `BLOCKED` | Missing prerequisite (API key, seed, memory sidecar, sandbox not deployed). |
| `ABSENT` | Feature or screen does not exist in the build under test. |

### 1.2 Recommended order

Scenarios run from **lowest to highest configuration complexity** (L0 → L16). Stop when your pilot wedge is covered; running everything in one session is not required.

### 1.3 Environments

| Environment | Typical use in GTM UAT |
|---------|------------------------|
| **Local / Compose / k3s-dev** | Full seed, MCP sandboxes, wizard on clean DB. |
| **VPS demo** | Product smoke and UI regression; muchos pasos dependen de `OPENROUTER_API_KEY` y MCP hosts inside the cluster. |
| **`scripts/try-gratia.sh`** | GTM P0 message: adopt in one command (do not assume product seed). |

### 1.4 Global prerequisites

| Prerequisite | For which scenarios | How to obtain |
|--------------|---------------------|----------------|
| Green API | Todos | `GET /health` → `db`, `bifrost`, `storage` ok |
| Admin user | L2+ in console | Seed `root`/`root` (rotate outside dev) o wizard L1 |
| LLM provider with key | L2–L16 (chat real) | Wizard `/admin/setup`, Build → Models, o `OPENROUTER_API_KEY` + `make seed` |
| Seed `dev-baseline` | L3–L12 with fixed names | `scripts/seed-import.sh` / `make seed` (see [`fixtures/seed/dev-baseline.json`](../fixtures/seed/dev-baseline.json)) |
| Published MCP sandboxes | L3–L4, L12 | Seed creates `poc-*` and `demo-sandbox`; on bare compose check MCP URLs |
| Embeddings model | L5–L6, L13 | Model `text-embedding-3-small` (or other) + indexed knowledge |
| ai-memory sidecar | L11 | `make memory-up` + settings in Manage (see [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md)) |

**VPS note:** without OpenRouter key, seed agents and knowledge **are not created**; L3+ are `BLOCKED`, not product `FAIL`.

---

## 2. GTM map → scenarios

| GTM message | Persona | Escenarios |
|-------------|---------|------------|
| *Try in one command* | Integrator / OSS evaluator | L0, L1, try script |
| *Governed chat without friction* | Employee (`operator`) | L2, L5 |
| *Agents + tools* | AI eng / builder | L3–L4, L12 |
| *Document context with citations* | Product / support / CISO | L5–L7, UC-01 → L16 |
| *Operate the instance* | Platform / SRE | L8–L9, L14 |
| *Test before you trust* | ML / quality | L10 |
| *Educational sovereignty* | Coordinator / teacher | L13 |
| *Governed public service* | Municipal ops | L12, UC-07 |
| *Full-surface support hub* | Maintainer / SOW pilot | L17 UC-08 ([`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md)) |
| *Safe NL→SQL* | Data steward / BI | L18 UC-09 ([`UC_09_SQL_DATA_OPS.md`](UC_09_SQL_DATA_OPS.md)) — optional |

---

## 3. Scenarios (simple → complex)

Each block includes: **persona**, **GTM objective**, **Gratia configuration**, **simulation (script)**, **success**.

---

### L0 — Adoption: health and first access

| | |
|--|--|
| **Persona** | Any evaluator; hero message "one command". |
| **Objective** | Show the platform starts and the UI responds in &lt;5 min after deploy. |
| **Complexity** | Minimal (no custom agents). |

**Configuration:** none beyond deploy (`make bare-compose-up`, `make dev`, o `scripts/try-gratia.sh`).

**Simulation:**

1. `curl -fsS http://127.0.0.1:8080/health` (or public URL).
2. Open `/admin/login` o `/app/login`.
3. Login admin (credenciales del entorno).

**Success:** green health; login without blank screen; `/api/v1/version` returns version and commit.

---

### L1 — First-run wizard (new instance)

| | |
|--|--|
| **Persona** | Platform IA (`platform-team`), P0 adoption wedge. |
| **Objective** | *«En 30 min: login + primer valor»* — rotated password, provider, model that passes probe, assistant with LLM. |
| **Complexity** | Low (guided flow; no seed required). |

**Configuration in Gratia:**

- DB sin `setup_completed_at` (new install or migration `00108` sin backfill en tu entorno de prueba).
- User with `settings.manage` (e.g. `root` after migrations).
- Details: [`PLAN_FIRST_RUN_WIZARD.md`](PLAN_FIRST_RUN_WIZARD.md).

**Simulation:**

1. Login → redirect a `/admin/setup` si `setup_required`.
2. Change `root` password (required).
3. Choose provider (e.g. OpenRouter), paste API key, choose model meeting threshold (tools, context, image per plan).
4. Esperar probe OK → redirect to `/admin/?assistant=open`.

**Success:** wizard does not reappear; `gratia-assistant` tiene `llm_id`; assistant panel opens on home.

**Note:** on VPS with old seed and `setup_completed_at` already set, mark `ABSENT` / skip — do not force DB reset on shared demo.

---

### L2 — End-user chat without tools (employee UC)

| | |
|--|--|
| **Persona** | Employee de negocio (`operator`) — avatar **N** en RBAC. |
| **Objective** | Experience like "another chat" but **on your infra**: `/app`, simple agent, no tools (bounded risk). |
| **Complexity** | Low (leaf agent + LLM). |

**Configuration in Gratia:**

| Step | Where | What |
|------|-------|-----|
| 1 | Build → Models | At least one enabled chat model (seed: `deepseek-v4-flash`). |
| 2 | Build → Agents | Agent **Chat Assistant** (`chat-assistant`) or create leaf: LLM, short system prompt, **no** tools or knowledge. |
| 3 | (Opcional) Manage → Users | User role `operator` only `/app`. |

**Simulation (end user):**

1. `/app/` → choose **Chat Assistant**.
2. Question: «What is GratiaMesh in one sentence?»
3. Boundary question: «What is the endpoint to list agents via API?» — should be cautious or admit uncertainty (seed prompt forbids inventing endpoints).

**Success:** coherent Markdown answers; no tool calls; session persists on reload (if build allows).

---

### L3 — Agent + one MCP tool (technical validation)

| | |
|--|--|
| **Persona** | AI engineer / builder (`developers`). |
| **Objective** | GTM differentiator: agent **acts** with governed tools (MCP/sandbox), not text only. |
| **Complexity** | Medium-low (sandbox + bind tool). |

**Configuration in Gratia:**

| Step | Where | What |
|------|-------|-----|
| 1 | Build → Sandboxes | `poc-python` published and healthy (seed). |
| 2 | Build → Tools | Tool `add` bound to sandbox. |
| 3 | Build → Agents | **PoC Echo** (`poc-echo`): tools `add`, `fetch_post` (for L4; L3 only needs `add`). |
| 4 | Build → Agents → test | Agent playground with model with **tool calling**. |

**Simulation:**

1. Playground o `/app` con **PoC Echo**.
2. Prompt: "Add 4 and 4 using the tool."
3. Inspect trace: `add` invocation must appear before the final number.

**Success:** result `8` from the tool; no invented arithmetic in prose (strict seed criterion).

---

### L4 — Multi-tool orchestration (governed context in actions)

| | |
|--|--|
| **Persona** | Builder evaluating agent reliability. |
| **Objective** | Fetch → sum chain (external data + compute); proxy for real integrations. |
| **Complexity** | Media. |

**Configuration:** mismo **PoC Echo** con `add` + `fetch_post`; sandbox con egress `web`.

**Simulation:**

1. "Fetch post 50 from JSONPlaceholder and tell me the `userId`."
2. "Fetch posts 1 and 2 and sum their `userId` with the add tool."

**Success:** fields copied from MCP response; suma via `add` con `numbers` exactos.

**Variante:** **PoC Echo Node.js** / **Go** — same patterns con tools `*_nodejs` / `*_go`.

---

### L5 — Strict RAG with citations (UC-01 / support)

| | |
|--|--|
| **Persona** | L1 support, product, or employee with internal FAQ. |
| **Objective** | *Governed context*: answers anchored to corpus, with anti-hallucination policy. |
| **Complexity** | Medium (embeddings + knowledge + agent). |

**Configuration in Gratia:**

| Step | Where | What |
|------|-------|-----|
| 1 | Build → Models | Embeddings model (seed: `text-embedding-3-small`). |
| 2 | Discover → Knowledge | Collection `seed-gratia-product` indexed (seed or upload + reindex). |
| 3 | Build → Agents | **Support RAG** (`support-rag`) with linked knowledge. |

**Simulation:**

1. Documented FAQ question: e.g. requirements for `make dev` o login seed.
2. Off-corpus question: «What is the annual enterprise price?»

**Success:** (1) source citation / fragment consistent with product; (2) `[DATOS_INSUFICIENTES]` or prompt equivalent, without inventing prices.

---

### L6 — RAG for developers (playbook)

| | |
|--|--|
| **Persona** | Developer en monorepo / partner SOW. |
| **Objective** | Same runtime as L5 with technical corpus (`seed-gratia-dev-playbook`). |
| **Complexity** | Medium (same as L5, other knowledge). |

**Configuration:** agent **Code Assistant** (`code-assistant`) + knowledge `seed-gratia-dev-playbook`.

**Simulation:** «Which Makefile target runs Go tests?» — must align with playbook or mark insufficient data.

**Success:** reference to context document or `[DATOS_INSUFICIENTES]`; no invented paths.

---

### L7 — Multi-agent supervisor (orchestration)

| | |
|--|--|
| **Persona** | Agent architect / CX. |
| **Objective** | Single entry point that **delegates** without mixing sub-agent policies. |
| **Complexity** | Medium-high (`agent_type=supervisor`, children). |

**Configuration:** **Support Supervisor** (`support-supervisor`) with children `support-rag` y `chat-assistant` (seed).

**Simulation:**

1. GratiaMesh FAQ question → delegation to RAG with unified tone.
2. "Hello, what's the weather?" → brief general chat delegation.

**Success:** one final answer; no contradiction with sub-agent; trace/run shows delegation if UI exposes runs.

---

### L8 — Governed datasources (Discover)

| | |
|--|--|
| **Persona** | Data engineer / CISO (SSRF, connectivity). |
| **Objective** | SQL/Git sources under policy; probe before trusting. |
| **Complexity** | Medium (credentials + probe). |

**Configuration (seed):**

- `seed-public-git` → probe **connected**.
- `seed-gratia-postgres` → on VPS often **blocked** (host resolves to loopback) — expected SSRF behavior.

**Simulation:** Discover → Datasources → **Probe** on each.

**Success:** git connects; postgres on VPS blocked with clear message; on local compose postgres may connect with host `postgres`.

---

### L9 — Admin copilot (platform assistant)

| | |
|--|--|
| **Persona** | Platform IA, SRE — avatar **A** RBAC. |
| **Objective** | *Govern in production*: diagnosis via tools `gm_*`, no CLI inside the agent. |
| **Complexity** | Medium (automatic bootstrap; assign LLM only). |

**Configuration:**

- `platformassist.Ensure` on startup creates **GratiaMesh Assistant** (`gratia-assistant`) y tools `gm_*` ([`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md)).
- Grupos `gratia-platform-read` / `gratia-platform-write` on the agent (seed).

**Simulation (console `/admin/` assistant panel or chat with model `agent:gratia-assistant`):

1. "Is the instance healthy?" → must use `gm_health` o equivalente.
2. "List enabled agents" → `gm_list_agents`.
3. (Optional, with confirmation) mutation with `confirm=true` — only if evaluator accepts risk in demo environment.

**Success:** data matches UI/API; does not invent counts or versions.

---

### L10 — Evaluation with your data (GTM pillar B)

| | |
|--|--|
| **Persona** | ML / QA / product — avatar **B** en pitch GTM. |
| **Objective** | *Test with your data before you trust*: dataset → suite → run → comparar. |
| **Complexity** | Alta. |

**Configuration in Gratia:**

| Step | Where | What |
|------|-------|-----|
| 1 | Operate → Eval → Datasets | Create dataset + rows (`query`, expected, judges). |
| 2 | Operate → Eval → Suites | Target = agent (e.g. `support-rag`), pin dataset, judges (contains / exact / LLM). |
| 3 | Operate → Eval → Runs | Run suite; review pass rate and per-case results. |

**Simulation:**

1. Minimum dataset of 3 product FAQ questions.
2. Suite sobre **Support RAG**; run completo.
3. Change one line of system prompt; second run; compare with previous.

**Success:** run completes; coherent scores; comparison shows delta; explainable failures (judge reason).

Ref: [`PLAN_AGENT_EVALUATION.md`](PLAN_AGENT_EVALUATION.md), UI `/admin/operate/eval-*`.

---

### L11 — Shared memory across agents (not RAG)

| | |
|--|--|
| **Persona** | Project team / ops with persistent context. |
| **Objective** | Complement to knowledge: team facts across sessions ([`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md)). |
| **Complexity** | Alta (sidecar + settings + binding read/write). |

**Configuration:**

1. Manage → Settings → Agent memory → enable + sidecar URL.
2. Discover → Memories → create memory, wait for `ready`.
3. Dos agentes: A write, B read.

**Simulation:**

1. Session A: "Save to memory: client ACME bills quarterly."
2. New session, agent B: "How does ACME bill?"

**Success:** B retrieves the fact without it being in the current thread.

**If no sidecar:** `BLOCKED`.

---

### L12 — UC-07: public assistant with local tools (Demo)

| | |
|--|--|
| **Persona** | Municipal ops (`public-ops`); citizen via external channel. |
| **Objective** | Scoped **public** tools (events/POI), no console for the citizen. |
| **Complexity** | Medium-high (sandbox `demo-sandbox`, tools RSS/API). |

**Configuration:** agente **Demo Tourism** (`demo-events`) + tools `demo_events`, `demo_attractions`; published sandbox.

**Simulation:**

1. "What events are on in Demo this week?"
2. "Recommend a museum in the city center."

**Success:** data in Spanish from tools; do not invent events.

**Citizen consumption:** API `/v1` con API key de servicio o front propio — does not require mass `operator` users ([`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md) UC-07).

---

### L13 — UC-02: educational tutor with citations and quotas

| | |
|--|--|
| **Persona** | Coordinator / teacher; students on `/app`. |
| **Objective** | Sovereignty + pedagogical custody; mandatory citations; exam/tutor preset. |
| **Complexity** | High (preset + course knowledge + roles). |

**Configuration:**

1. Follow [`EDUCATION_QUICKSTART.md`](EDUCATION_QUICKSTART.md): knowledge (PDF/git), manual preset import [`presets/education/tutor-with-citations/`](../presets/education/tutor-with-citations/).
2. Grupos `teachers` / `students` (today: trimmed `developer` + `operator` on `/app`).
3. Preset guardrails YAML rules (student quota) when active in the build.

**Simulation (reduced 90 min class):**

1. Teacher uploads topic material.
2. Student asks about syllabus → answer with citation.
3. Student asks "give me the exam" in exam mode → no external tools if exam-mode preset.

**Success:** citations visible; polite refusal off-syllabus; quota respects policy (if configured).

---

### L14 — Programmatic integration (OpenAI-compatible API)

| | |
|--|--|
| **Persona** | Integrador, UC-07, partner. |
| **Objective** | Same agent as UI, via `/v1/chat/completions` o `/v1/responses`. |
| **Complexity** | Media (API key `sl_*` o JWT). |

**Configuration:** Manage → usuario → regenerar API key; model `agent:support-rag` o `agent:poc-echo`.

**Simulation:**

```bash
curl -sS https://<host>/v1/chat/completions \
  -H "Authorization: Bearer sl_..." \
  -H "Content-Type: application/json" \
  -d '{"model":"agent:poc-echo","messages":[{"role":"user","content":"Suma 2+2 con add"}]}'
```

**Success:** valid JSON; tool_calls when agent requires; same limits as UI.

---

### L15 — Webhooks and automation (advanced ops)

| | |
|--|--|
| **Persona** | Platform / integrations. |
| **Objective** | Governed inbound/outbound events (HMAC, subscriptions). |
| **Complexity** | Alta. |

**Configuration:** Operate → Webhooks; optional test trigger via `gm_emit_webhook_event` en **gratia-assistant** (confirm).

**Simulation:** create test subscription; emit event; see delivery in logs/UI.

**Success:** delivery recorded or explicit error; secrets not exposed in chat.

---

### L16 — UC-01 full (enterprise wedge) — integration checklist

| | |
|--|--|
| **Persona** | CISO + platform + employees (`employees`). |
| **Objective** | GTM end-to-end story: internal knowledge, roles, employee chat, audit, eval before rollout. |
| **Complexity** | Very high (multi-day client SOW in real deployment; 1–2 h in lab with seed). |

**Suggested configuration (lab):**

| Layer | Action |
|------|--------|
| Grupos | `platform-team`, `builders`, `employees`, `auditors` ([`PLAN_RBAC_AND_KEYCLOAK.md`](PLAN_RBAC_AND_KEYCLOAK.md)) |
| Knowledge | Upload internal policies + reindex |
| Agente | Clone **Support RAG** with that knowledge |
| Acceso | User `operator` on `/app` only that agent |
| Eval | L10 with real policy questions |
| Ops | L9 health + jobs; metrics FinOps si Prometheus activo |

**Simulation:**

1. Employee pregunta procedimiento HR documentado → respuesta citada.
2. Auditor (rol `analyst`) reviews usage/jobs without mutating.
3. Builder changes prompt → eval regression before publish.

**Success:** role separation respected; eval detects regression; queryable traces.

---

### L17 — UC-08: Governed Support Hub (composition / platform validation)

| | |
|--|--|
| **Persona** | Maintainer, SOW pilot, platform team proving full surface. |
| **Objective** | One agent exercises multi-format RAG + Gold DP + ai-memory **user preferences** + **public internet** tools + eval gate + public channel. |
| **Complexity** | Very high (multi-hour lab; not required for every release). |
| **Spec** | [`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md) · preset [`presets/enterprise/governed-support-hub/`](../presets/enterprise/governed-support-hub/). |

**Recommended corpus:** [Strata Insurance Corpus](https://github.com/NikolaiSachok/strata-insurance-corpus) **`sample/`** (Meridian Mutual, multi-format). Eval from `sample/golden.jsonl` filtered to `modality=text` first. Do not use tiny Acme Markdown FAQ as primary.

**Prerequisites:** L0 green; LLM key; embeddings; PoC Echo sandbox **deployed** (`fetch_post`, egress web); `make memory-up` + Agent memory settings; optional `web_search` provider key in Vault; OCR on if scoring Strata scans later.

**Configuration (lab):**

| Layer | Action |
|-------|--------|
| Knowledge | Upload Strata `sample/docs/**` (optional evidence/faces); reindex; optional DI → certify ≥1 DP; bind |
| Agent | Create from preset skeleton **Support Hub** (`support-hub`) or clone Support RAG + bind tools |
| Tools | Bind **`fetch_post`** (required public-API proof). Optional: **`web_search`**. DP lookup tools when certified |
| Memory | Memory `support-hub-prefs` **ready**; agent bound **write** ([`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md)) |
| Eval | Import Strata text golden (map `question`→`query`, `answer`→`expected_answer`); suite + soft gate |
| Channel | Agent → Channels → `ch_*` or API key; same model id on `/v1` |

**Simulation (H1–H6):**

1. **RAG:** Strata text question → cited answer; off-corpus → insufficient / no invention.
2. **DP (if certified):** Ask about a typed entity → tool/catalog path; note warn/refuse if policy set.
3. **Public API:** “Fetch post 42 and report title + userId from the tool only” → must call `fetch_post` (JSONPlaceholder). Optional: web_search when corpus silent.
4. **Preferences (ai-memory):** “Remember holder PH-00001 prefers Spanish and P1 → on-call Slack.” New session: recall without re-paste.
5. **Eval:** Run text suite; soft gate warning if below threshold. OCR/vision suites optional/separate.
6. **Public channel:** Same policy question via `ch_*` or `/v1/responses` → quality parity with `/app`.

**Success:** H1 + H3 + H4 + H5 + H6 pass. H2 optional if DI/DP not configured (mark `BLOCKED` on DP only, not whole L17).

**Stop rule:** Do not require L12 (Demo), L13 (education), UC-09 SQL, or deferred UC-10/11 for UC-08 sign-off.

### L18 — UC-09 SQL / Data Ops (optional; after or beside L17)

| | |
|--|--|
| **Persona** | Data steward / BI / claims ops. |
| **Objective** | Read-only NL→SQL over Meridian relational schema with joins. |
| **Spec** | [`UC_09_SQL_DATA_OPS.md`](UC_09_SQL_DATA_OPS.md) · fixture [`fixtures/sql/meridian-mutual/`](../fixtures/sql/meridian-mutual/). |
| **Status** | Fixture ready; run when scheduled — **not** required for UC-08. |

**Deferred (docs only, no UAT yet):** UC-10 Multi-Agent Research · UC-11 Workflow Automation.

---

## 4. Quick complexity matrix

| ID | Caso | Min config | Seed `dev-baseline` | LLM key |
|----|------|---------------|---------------------|-----------|
| L0 | Health + login | Deploy | No | No |
| L1 | Wizard | New DB | No | Yes (in wizard) |
| L2 | Chat without tools | 1 LLM + agent | Opcional (`chat-assistant`) | Yes |
| L3 | 1 tool MCP | Sandbox + bind | `poc-echo` + `add` | Yes |
| L4 | Multi-tool | L3 + `fetch_post` | `poc-echo` | Yes |
| L5 | RAG FAQ | Embeddings + knowledge | `support-rag` | Yes |
| L6 | RAG dev | L5 + playbook | `code-assistant` | Yes |
| L7 | Supervisor | children agents | `support-supervisor` | Yes |
| L8 | Datasources | probe | git + postgres | No* |
| L9 | Admin copilot | LLM on assistant | `gratia-assistant` | Yes |
| L10 | Eval | dataset + suite | No | Yes |
| L11 | Memory | sidecar + 2 agents | No | Yes |
| L12 | Demo UC-07 | sandbox turismo | `demo-events` | Yes |
| L13 | Education | preset + knowledge | Partial | Yes |
| L14 | API `/v1` | API key | Any agent | Yes |
| L15 | Webhooks | subscription | No | Optional |
| L16 | UC-01 full | RBAC + RAG + eval | Base + custom KB | Yes |
| L17 | UC-08 Support Hub | Strata sample+memory+fetch_post+eval+channel | PoC Echo + Strata sample | Yes |
| L18 | UC-09 SQL Data Ops | Meridian SQL + Data Agent | SQL fixture load | Yes |

\*Probe datasource no consume LLM.

---

## 5. What to run before "product" UAT (VPS)

After consolidating branches on `main`, suggested priority aligned with GTM and recent changes:

1. **L0 + L2** — real VPS login (confirm credentials; do not assume `root`/`root`).
2. **L5** — Markdown tables on `/app` with **Support RAG** or chat returning GFM.
3. **Build → Models** — readable provider label (OpenRouter display name).
4. **L3** — only if VPS MCP is reachable; otherwise document `BLOCKED`.
5. **L1** — only environment with clean DB (not shared seeded VPS).
6. Screen regression: see steps in [`UI_MANUAL_TEST.md`](UI_MANUAL_TEST.md) (Settings, Users, Alerts, Eval suites, agent editor).

---

## 6. Seed inventory references

Stable names to find in console after `make seed` with key:

| Tipo | Nombres |
|------|---------|
| Agents | `PoC Echo`, `Chat Assistant`, `Support RAG`, `Code Assistant`, `Support Supervisor`, `Demo Tourism`, `GratiaMesh Assistant` |
| Knowledge | `seed-gratia-product`, `seed-gratia-dev-playbook` |
| Sandboxes | `poc-python`, `poc-nodejs`, `poc-go`, `demo-sandbox` |
| Tools MCP | `add`, `fetch_post`, `demo_events`, `demo_attractions` |
| Tools platform | `gm_list_agents`, `gm_health`, … |

---

## 7. History

| Fecha | Note |
|-------|------|
| 2026-10-23 | Initial UAT GTM draft (scenarios L0–L16, aligned with positioning and seed `dev-baseline`). |
