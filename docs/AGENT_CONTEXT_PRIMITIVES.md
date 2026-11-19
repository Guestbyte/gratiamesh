# Tools, Skills, and Knowledge Bases — vocabulary and mapping in GratiaMesh

Internal product and architecture reference (not marketing). Summarizes the three-part framework often used when designing agents and how it maps — or does not — to what GratiaMesh implements today.

Extended skills/tools documentation may be kept in a local gitignored copy (`docs/private/`, maintainers only).

---

## 1. Reference definitions

| Element | Recommended use |
|----------|-----------------|
| **Tools** | Query systems, run actions, obtain real-time data. |
| **Skills** | Rules, procedures, domain expertise. |
| **Knowledge Bases** | Documentation, policies, specifications, and reference material. |

Intent of the mental model:

- **Tools** = **live** effects and reads (APIs, MCP, SQL at runtime, actions with side effects).
- **Skills** = **how** the agent should behave (policies, steps, tone, criteria), not a static PDF.
- **Knowledge Bases** = **indexed** corpus retrieved by similarity or search, without assuming the model already “knows” it.

---

## 2. Mapping in GratiaMesh (current implementation)

### 2.1 Tools — aligned, with nuances

| Reference concept | In GratiaMesh | Notes |
|------------------------|---------------|--------|
| Real-time actions and queries | `tools` with `tool_type` **`mcp`** and **`platform`** | Only these two types are mounted in the agent run (`internal/agentrun/tools.go`). `mcp` calls sandboxes/external servers; `platform` runs in-process `gm_*` actions against the same API/DB. |
| Document search in-turn | Implicit tool **`search_knowledge`** | Not a catalog row: added if the agent has RAG collections and a retriever. See [`FLOWS.md`](FLOWS.md) §Tools. |
| Graph over `graph` knowledge | Graph tools (`GraphTools`) | Scoped read/write per graph policy. |
| Governed data catalog | **`data_products`** / **`glossary`** tools | If the agent has `data_product_ids` or `glossary_ids`, catalog tools are injected (definitions, logical products). Mix of light KB + domain metadata. |
| Shared memory across sessions | Runtime **`memory_*`** tools (ai-memory sidecar) | Team pages and messages; **not** document RAG. See [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md). |
| Delegation to another agent | **`call_agent_*`** tool (supervisor) | Child runs with its own prompt, RAG, and tools. |

**Catalog types that are not agent tools today**

In `gratia.tools` there are also `api`, `sql`, and `rag` (migration `00050_tool_type_platform.sql`). They can be registered, exported, and invoked via **HTTP** (`POST` tool invoke / `tool_invoke` webhooks), but they **do not** enter the eino chat graph (`default` in `BuildToolset` → `continue`).

| Type | State in agent run |
|------|-------------------------|
| `api`, `sql`, `rag` | Catalog + HTTP invoke; **no** tool-calling in the leaf graph. |
| Data agent | Separate flow: `POST /api/v1/data-agents/{id}/ask` (generated and validated SQL), does not replace `tool_type=sql` on the agent. |

**Tools conclusion:** GratiaMesh matches the definition for **MCP**, **platform**, and **on-demand RAG** (`search_knowledge`). It extends the concept with **team memory**, **graph**, **catalog**, and **sub-agents**. Catalog types `api`/`sql`/`rag` are **legacy / HTTP integration**, not the primary path for the conversational agent.

---

### 2.2 Skills — no “Skill” entity; spread across layers

There is no table or console resource named **Skill**. What is closest to “rules and procedures” is split as follows:

| Skill-like role | Where it lives in GratiaMesh |
|------------------|---------------------------|
| Behavior instructions | `agents.system_prompt` (+ draft / versions in `agent_versions`) |
| Orchestration (supervisor, chain, steps) | `agents.agent_type`, `orchestration_config` |
| Context and tools policy in the prompt | `context_policy` (pruning, tool retrieval, window) |
| Guardrails and HITL | `guardrails`, `tool_hitl`, quotas, PII |
| RAG citation rules | `require_rag_citation`, `rag_mode` |
| Platform admin “procedure” | **`gratia-assistant`** prompt + `gm_*` tool discovery ([`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md)); **no** attached knowledge on purpose |
| Quality / eval rules | Eval suites, judges, `eval_prompt_accept_history` |
| Business terms and definitions | **`glossary`** (and associated catalog tools) — more domain KB than procedural skill |
| IDE skills (Cursor, `.cursor/skills`, etc.) | Repo development only; **not** GratiaMesh runtime |

**Skills conclusion:** The product **implements** governed behavior, but does **not** model “Skills” as reusable packages independent of the agent (no Skill CRUD or agent↔skill binding). Today that is **prompt + policies + guardrails + eval**, optionally **glossary** for vocabulary.

**Product gap (if parity with the three-part framework were desired):** a first-class *Skill* resource (versioned text/procedure, assignable to N agents, no side effects), distinct from a monolithic `system_prompt` and from indexed knowledge.

---

### 2.3 Knowledge Bases — aligned; do not mix with “memory”

| Reference concept | In GratiaMesh |
|------------------------|---------------|
| Indexed documentation and policies | **`knowledge`** collections + `knowledge_documents` + chunks + vectors (and optional graph). Ingest: Tika, sync S3/Drive/Git/web/RSS/M365, reindex. See [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md), [`FLOWS.md`](FLOWS.md) §Knowledge. |
| Per-user reference material | Personal documents / ACL in retriever (alongside agent knowledge in the run). |
| Datasource vs collection | **Datasource** = credentials and probe; **Knowledge** = RAG collection with `source_type`. |

**Not a Knowledge Base in the table sense**

| Resource | What it actually is |
|---------|-------------------|
| **ai-memory** (shared memories) | Operational state and team pages across sessions → goes with **Tools** (`memory_*`), not RAG. |
| **Chat history** (`chat_messages`, session memory) | Episodic thread context; does not replace KB or Skill. |
| **`extracted_text` in Postgres** | Working replica for search; original usually in SeaweedFS (`knowledge/`). |

**Knowledge conclusion:** The RAG implementation fits **Knowledge Bases**. The common mistake is treating **agent memory** or the **system prompt** as if they were KB.

---

## 3. Quick view: one leaf agent turn

Conceptual order (simplified; see code in `internal/agentrun` and [`FLOWS.md`](FLOWS.md) §Agents):

1. Guardrails, quota, PII.
2. **Skill-like:** `system_prompt` + context policies.
3. **Knowledge-like:** optional RAG pre-injection + `search_knowledge` tool if collections exist.
4. **Tools:** `mcp`, `platform`, graph, catalog, ai-memory, sub-agents (supervisor).
5. Thread persistence in **session memory** (Postgres).

---

## 4. Practical guide for console design

| Business need | Where to configure in GratiaMesh |
|-----------------------|----------------------------------|
| “Query Salesforce / Jira / a custom MCP” | **`mcp`** tool + sandbox if needed; assign to agent. |
| “Administer the instance” | Agent with **`platform`** tools (`gm_*`), model `agent:gratia-assistant`. |
| “Cite manuals, PDFs, policies” | **Knowledge** collections + `knowledge_ids` on the agent; review `rag_mode` and citations. |
| “Follow support / compliance procedure” | **`system_prompt`** (+ versioning); eval suites for regression; glossary if fixed vocabulary is needed. |
| “Remember project decisions across chats” | **Memories** ai-memory + read/write binding on agents (do not upload that as a PDF to Knowledge). |
| “Natural language questions to a warehouse” | **Data agent** on SQL datasource (dedicated flow), not confused with catalog `sql` tool. |

---

## 5. References in the repo

| Topic | Document / code |
|------|---------------------|
| Flows | [`FLOWS.md`](FLOWS.md) |
| Assistant and `gm_*` | [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) |
| RAG sources | [`KNOWLEDGE_SOURCES_PLAN.md`](KNOWLEDGE_SOURCES_PLAN.md) |
| Shared memory | [`MEMORY_HAPPY_PATH.md`](MEMORY_HAPPY_PATH.md), [`MEMORY_ADMIN.md`](MEMORY_ADMIN.md) |
| Runtime tool assembly | `gratia-backend/internal/agentrun/tools.go` |
| `tool_type` types | `gratia-backend/migrations/00050_tool_type_platform.sql` |