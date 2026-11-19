# Plan: direct upstream provider (OpenRouter) and optional Bifrost

Status: implemented on `cursor/direct-llm-upstream-5786` and reviewed.

Review adjustments: the direct wizard calls the provider’s `GET /v1/models` (does not assume vision or context); unknown `upstream` returns 400; the direct client does not share Bifrost’s circuit breaker; reconcile does not push `direct` rows.

Each `gratia.llm_providers` provider chooses its route. Models inherit that route. There is no `GRATIA_LLM_UPSTREAM` variable. A `direct` and a `bifrost` provider can coexist on one instance.

Complexity: **M** / ~800–1200 LOC / medium risk (tool-call streaming) / `llmgateway`, LLM handlers and setup, providers UI, `/admin/setup` wizard / verification: chat with tools on the direct path and wizard with Bifrost off.

Postgres, the job queue, and pgvector are unchanged. SQLite and Lance are out of scope.

## 1. Behavior

| Route | What a chat, embedding, OCR, or probe call does |
|-------|--------------------------------------------------|
| `bifrost` | Same as today. Outbound id is `BifrostModelID(provider, model_name)` toward `BIFROST_BASE_URL`. |
| `direct` | The transport registered for `kind` calls the provider API with the key from `llm_providers`. |

The key stays in `api_key_enc` (`ResolveLLMAPIKey`). It is not duplicated on the model row.

### Direct transport registry

Map `kind → DirectTransport`. This delivery registers only `openrouter`.

| `kind` | Direct in this delivery | Base URL | Body shape |
|--------|-------------------------|----------|------------|
| `openrouter` | Yes | `https://openrouter.ai/api/v1` | OpenAI chat completions and embeddings. `model` = `model_name` as-is (`openai/gpt-4o`). No extra `openrouter/` prefix. |
| `openai` | No. Same OpenAI client, other base URL/header; registry gap. | `https://api.openai.com/v1` | Same as OpenRouter. |
| `anthropic` | No. Messages API is not OpenAI’s. Separate gap. | `https://api.anthropic.com` | Separate work. |
| `azure`, `bedrock`, `ollama`, `gemini`, `groq`, `mistral`, `cohere`, `custom`, … | No | — | Still via Bifrost. |

UI lets you pick OpenAI and Anthropic on route `direct` and shows them disabled (“direct not available yet”). API rejects with 400 and the same text. Nothing half-saved.

Same catalog on both routes needs two provider rows, e.g. `openrouter` (`direct`) and `openrouter-bifrost` (`bifrost`). Models sharing a provider share the route.

## 2. Schema

Goose migration after `00113`:

```sql
ALTER TABLE gratia.llm_providers
  ADD COLUMN upstream text NOT NULL DEFAULT 'bifrost';

ALTER TABLE gratia.llm_providers
  ADD CONSTRAINT llm_providers_upstream_check
  CHECK (upstream IN ('direct', 'bifrost'));
```

Existing rows stay on `bifrost`. Deployments already on Bifrost do not change until an admin edits the provider.

`queries/llm_providers.sql`: include `upstream` in insert, update, list. `make sqlc-generate`. Do not edit `internal/db/` by hand.

`kind` is not extended. List from `00067_llm_provider_api_key.sql` unchanged.

## 3. Runtime resolution

Single point, used by agent chat, `/v1/chat/completions`, `/v1/responses`, knowledge embeddings, OCR, eval, and setup probe:

1. Load `gratia.llms`.
2. Load `gratia.llm_providers` by `provider` (canonical name, `BifrostProviderName`).
3. Read `upstream`.
4. `bifrost` → current client. JSON `model` field is `BifrostModelID`.
5. `direct` → `DirectTransport` for `kind`. JSON `model` is `EffectiveModelName` without Gratia provider prefix.

`prepareChatBifrost` (`handlers/chat_upstream.go`) and `BifrostModelFromLLM` (`embedding/resolve.go`) stop assuming Bifrost; return id and client per `upstream`. `chunk_embeddings.embedding_model` storage key format unchanged (identifies model, not route). Reindex not required when moving `bifrost` → `direct` if OpenRouter embedding id matches existing rows; otherwise retrieve does not mix other models — reindex required. Connection probe should state this.

Streaming: `BifrostChatModel.Stream` already parses OpenAI SSE (`data:`, `[DONE]`, chunked tool calls). Direct transport reuses that parser. Bifrost `{"_idx","args"}` envelope does not apply on direct; cover with OpenAI-style tool-call fragment test, not only Bifrost envelope test.

OpenRouter transport auth: `Authorization: Bearer <key>`. Optional default-empty: `HTTP-Referer` and `X-Title` from provider `config` jsonb, not env.

Errors: upstream 401/402/429 return as provider errors, not “Bifrost unreachable”.

## 4. Providers panel

Build → Models → Providers (`gratia-frontend/src/pages/admin/build/models.astro`, `public/lib/admin/models/models-providers.js`).

On the shared credential form:

- **Route** selector: `direct` (label “Direct”) or `bifrost` (label “Bifrost”).
- If `direct` and kind not in registry, kind selector disables that kind or save shows 400.
- Current hint (“Bifrost id models route on”) depends on route. On `direct`, hint says model id is from provider catalog.

Existing providers API (`handlers/llm_provider.go`, platform `gm_*` tools): accept/return `upstream`. Missing in JSON = `bifrost`, for old clients.

Create/update validate `(kind, upstream)` on server. UI is not the only guard.

No global Settings toggle. Route lives on the provider.

## 5. First-run wizard (`/admin/setup`)

Password step unchanged.

### Health

Today `GET /health` marks `status: degraded` if Bifrost is down; wizard (`setup.astro`, `health` phase) expects Postgres, Bifrost, object storage.

New `/health` contract:

| Situation | `bifrost` | `status` |
|-----------|-----------|----------|
| Some provider `upstream=bifrost`, Bifrost up | `ok` | not degraded |
| Some `bifrost` provider, Bifrost down | `error` | `degraded` |
| No `bifrost` provider (empty or `direct` only) | `skipped` | not degraded |

First boot has no rows yet. `health` phase does not block on Bifrost. Still blocks on Postgres and object storage. If operator picks Bifrost route in model step, probe requires healthy Bifrost (UI says so). If `direct`, probe does not call Bifrost.

`/api/v1/ready` must not newly require Bifrost if it does not today. Wizard uses `/health`.

### Model form

Fields: kind, provider id, API key, model name. Add **Route**, default `direct`.

- Kinds on `direct`: only `openrouter`.
- OpenAI and Anthropic listed disabled on that route.
- Other kinds only if route is `bifrost`.
- Provider id and API key unchanged.
- Model name: OpenRouter catalog id (`openai/gpt-4o`), current placeholder.

`PostSetupBaseModel` probe unchanged: vision, tool calling, context ≥ 16384, response within 20s, no embeddings. Only client changes: direct transport if route is `direct`. Setup still saves provider, creates LLM, assigns `gratia-assistant`.

Assistant interview (`setupwizard.FirstRunAddendum`) unchanged; does not mention Bifrost.

## 6. Health, reconcile, and Compose

- `handlers/health.go` and `footer.go`: probe Bifrost only if at least one `bifrost` provider exists; else `skipped`.
- `jobs/worker_reconcile.go`: does not sync `direct` providers to Bifrost. `bifrost` rows unchanged.
- Compose and Helm keep Bifrost service for providers that need it. Turning it off is a deployment choice when no provider uses it. This plan does not change `docker-compose.yml`.

## 7. Tests

- Unit: reject `(kind, upstream)` pair; direct model id has no duplicate `openrouter/` prefix; Bifrost id remains `provider/model`.
- Unit: OpenAI tool-call delta SSE parser (split args, no Bifrost envelope) produces JSON object.
- Handler: create `direct` + `openrouter` does not call Bifrost. `direct` + `azure` → 400.
- Wizard: fake transport on `POST /api/v1/setup/base-model`; `/health` without Bifrost and without `bifrost` providers is not `degraded`.
- Manual on VPS after implement: tool turn (`gm_list_llms` or equivalent) via direct provider and a model still on Bifrost on same instance.

## 8. Out of scope

- Implement `openai` or `anthropic` transport.
- Remove Bifrost container from production Compose.
- Delete `BifrostClient`.
- Different route per model within same provider.
- SQLite, Lance, or stop using Postgres.
- Migrate already-indexed vectors. If embedding id changes, operator reindexes.

## 9. Implementation order

1. Migration + sqlc + `(kind, upstream)` validation.
2. OpenRouter transport and single resolution point. Id and SSE tests.
3. Wire chat, embeddings, OCR, eval, probe to single point.
4. Providers API and UI.
5. `/health` and wizard.
6. Reconcile ignores `direct`.
