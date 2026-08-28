# Model catalog (OpenRouter) — GratiaMesh use cases

> **Purpose:** validated / recommended models per GratiaMesh workload.  
> **Provider default:** OpenRouter via `gratia.llms` → Bifrost.  
> **Seed:** `fixtures/seed/dev-baseline.json` · apply with `cd deploy/k3s-dev && make seed`  
> **Last review:** 2026-08-27

Status legend:

| Tag | Meaning |
|-----|---------|
| **validated** | Used successfully in GratiaMesh (seed / smoke / agent run) |
| **recommended** | Fits the use case on OpenRouter rankings + Gratia requirements; confirm with harness |
| **lab** | Free / experimental — not for production SLA |

---

## 1. Use-case → model matrix

| Use case | Primary | Alternate | Effort / notes |
|----------|---------|-----------|----------------|
| **Embeddings RAG** | `openai/text-embedding-3-small` (**validated**, 1536 dims) | `qwen/qwen3-embedding-8b` (**validated** seed collections) | Changing model ⇒ full reindex |
| **Chat fast / low cost** | `deepseek/deepseek-v4-flash` (**validated**) | `google/gemini-3.7-flash` (**recommended**) | Prefer `reasoning_effort: low` or `none` |
| **Tool-calling leaf** | `deepseek/deepseek-v4-flash` (**validated**) | `tencent/hy3` / `z-ai/glm-5.2` (**recommended**) | Needs reliable OpenAI tools + streaming |
| **Supervisor / router** | `deepseek/deepseek-v4-flash` (**validated**) | `anthropic/claude-sonnet-5` (**recommended**) | Avoid `gemini-2.5-flash-lite` (empty tool_calls — see `agentrun/modes.go`) |
| **Platform assistant** | `moonshotai/kimi-k2.6` (**validated**) | `moonshotai/kimi-k3` (**recommended**) | Multimodal + many `gm_*` tools |
| **Reasoning effort** | `deepseek/deepseek-v4-flash` (**validated**) | `deepseek/deepseek-v4-pro` / Claude Sonnet 5 | `none`·`low`·`medium`·`high`·`xhigh` |
| **Code** | `qwen/qwen3-coder-next` (**validated**) | `z-ai/glm-5.2` (**recommended**) | Seed `code-assistant` temp `0.2` |
| **RAG answer** | `deepseek/deepseek-v4-flash` (**validated**) | Gemini 3.7 Flash | Grounding; low temp |
| **Vision / OCR** | `google/gemini-2.5-flash-image` (**validated** seed) | `minimax/minimax-m3` / Gemini 3.7 Flash | `app_settings.extraction_ocr_llm_id` |
| **Entity extraction (graph)** | `deepseek/deepseek-v4-flash` (**recommended**) | Luna / Sonnet | `app_settings.entity_extraction_llm_id` · JSON mode |
| **Summarize / prune** | `deepseek/deepseek-v4-flash` | Gemini Flash | Force `reasoning_effort: none` |
| **Free lab** | `openai/gpt-oss-120b:free` / LFM free | Nemotron Ultra free | **lab** only |

OpenRouter model ids are stored in `gratia.llms.model_name` (e.g. `deepseek/deepseek-v4-flash`) with `provider=openrouter`.

**Runtime API:** `GET /api/v1/llm/catalog` (upstream Bifrost + overlay) · `GET /api/v1/llm/analyze?name=` · `GET /api/v1/llm/sync-status` · `POST /api/v1/llm/reconcile` · `GET/POST/PUT/DELETE /api/v1/llm/providers` (shared upstream credentials)

**Manual QA:** [`MANUAL_TEST_LLM_CATALOG.md`](MANUAL_TEST_LLM_CATALOG.md) · CLI: `gratiamesh llm providers …` · `gratiamesh get llm-providers`

**Embedded overlay:** `gratia-backend/internal/llmcatalog/model_catalog.json`

---

## 2. Seed agent assignments

| Agent | LLM name | Reasoning |
|-------|----------|-----------|
| `gratia-assistant` | `kimi-k2.6` | Platform tools + vision |
| `support-supervisor` | `deepseek-v4-flash` | Tool routing (`tool_choice: required`) · effort `low` |
| `chat-assistant` | `deepseek-v4-flash` | Fast chat · `medium` |
| `support-rag` | `deepseek-v4-flash` | Grounded FAQ · `low` |
| `security-guard` | `deepseek-v4-flash` | Strict JSON · `minimal` |
| `code-assistant` | `qwen3-coder-next` | Code + RAG playbook · `high` |
| `poc-echo*` | `deepseek-v4-flash` | MCP tool-calling PoC · `none`/`low` |
| `murcia-events` | `deepseek-v4-flash` | MCP tools · default |

**Do not** use `gemini-2.5-flash-lite` as the default for supervisors or MCP PoCs.

---

## 3. Apply to a running instance

```bash
# After API is healthy:
./scripts/apply-model-catalog-agents.sh https://gratiamesh.local

# Or re-seed (idempotent upsert of LLMs + agents):
cd deploy/k3s-dev && make seed
```

Global graph entity-extraction LLM: Settings → Extraction → **Entity extraction LLM**  
(`PATCH /api/v1/app-settings` · field `entity_extraction_llm_id`).

---

## 4. Validation harness (manual)

1. **Probe** — Models UI → Test connection.  
2. **Chat** — Playground `POST /v1/responses` with LLM name.  
3. **Tools** — `agent:poc-echo` / `agent:gratia-assistant` must emit `tool_calls`.  
4. **Supervisor** — `agent:support-supervisor` must delegate (no empty reply).  
5. **Reasoning** — [`REASONING_EFFORT_MANUAL_TEST.md`](REASONING_EFFORT_MANUAL_TEST.md) §5.  
6. **Embed** — upload + reindex; search returns chunks (dims ≤ 16000).  
7. **Vision** — chat with image on multimodal LLM (not DeepSeek Flash).

Filter OpenRouter tool-capable models: https://openrouter.ai/models?supported_parameters=tools

---

## 5. Related docs

- [`PLAN_REASONING_EFFORT.md`](PLAN_REASONING_EFFORT.md) · [`REASONING_EFFORT_MANUAL_TEST.md`](REASONING_EFFORT_MANUAL_TEST.md)  
- [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md) · [`LLM_PROVIDERS_PLAN.md`](LLM_PROVIDERS_PLAN.md)  
- [`GRAPH_MEMORY_PLAN.md`](GRAPH_MEMORY_PLAN.md) (§ extraction LLM)
