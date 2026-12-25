# Plan: Conversational Agent Progress Narration

## Goal
Allow any GratiaMesh agent to narrate its work in a natural, conversational flow while calling tools or delegating to specialists (e.g. *"Voy a buscar esa información…"*, *"Ya tengo los datos de X, ahora voy a revisar Y"*, followed by the final answer), configurable per agent with zero database migrations and zero impact on Evals or conversational memory.

## UX & Design Rules
- **Fast feedback:** Emit the first progress update as soon as a tool round begins; throttle subsequent updates by `min_delay_ms` (default `800`) and cap total updates per turn by `max_updates` (default `4`).
- **Milestone-only, human language:** Updates are 1–2 short sentences (capped at ~220 chars) in the user's language. Never expose raw tool names, function IDs, table/schema names, or internal retries.
- **Two selectable visual styles:**
  - `chat_bubbles`: Light conversational progress bubbles rendered **above** the final assistant answer, kept **visible** during streaming and after page reload (persisted via `execution_steps` message metadata).
  - `timeline`: Friendly conversational labels rendered inside the Activity timeline.
- **Defaults:**
  - Global default: `mode: "off"` (zero behavioral change for existing or newly created agents).
  - `gratia-assistant`: `conversational` + `chat_bubbles` in `platformassist/catalog.json`.
  - `Support Hub`: enabled via API after deploy.

## Schema (0 DB Migrations)
Stored inside `agents.context_policy` (JSONB, already versioned in `agent_versions`):

```json
{
  "progress_narration": {
    "mode": "off",
    "style": "chat_bubbles",
    "min_delay_ms": 800,
    "max_updates": 4
  }
}
```

- `mode`: `"off"` | `"deterministic"` | `"conversational"`
- `style`: `"chat_bubbles"` | `"timeline"`
- `min_delay_ms`: `0..10000` (default `800`)
- `max_updates`: `1..12` (default `4`)

## Architecture (Hybrid Option C)
1. **`conversational` mode (default when enabled):**
   - When `EmitStep != nil`, `agentrun/modes.go` appends a concise progress-update directive to the agent system prompt (leaf and supervisor).
   - In `agents/supervisor_guardrails.go`, streaming rounds that may call tools buffer assistant text until the round completes:
     - If the model emits tool calls, buffered text is sanitized (`runstep.SanitizeProgress`) and diverted to `event: step` with `kind: "progress"` and `style`, **never** written to the answer token stream.
     - If the model emits no tool calls (final answer), buffered text is flushed cleanly to the answer stream.
   - If the model calls tools without emitting usable prose, a friendly categorized fallback (`runstep.FallbackProgressLabel`) is emitted synchronously so the user is never left without feedback.
2. **`deterministic` mode:**
   - No prompt directive is injected; tool/delegation rounds emit friendly categorized `kind: "progress"` labels without exposing raw tool names.
3. **Eval, Memory & OpenAI Proxy Isolation:**
   - `result.Message.Content` contains **only** the final assistant answer (never preambles).
   - `evalrunner` and `/v1/chat/completions` invoke runs with `EmitStep == nil`, so neither the prompt directive nor preamble emission is active there.
   - `memory/postgres_store.go` stores only `Message.Content` for conversation history; `execution_steps` lives in message metadata for UI reload persistence.

## Files Touched
- **Backend:**
  - `gratia-backend/internal/agents/contextpolicy/policy.go` (+ tests)
  - `gratia-backend/internal/runstep/step.go`, `progress.go` (+ tests)
  - `gratia-backend/internal/agentrun/modes.go`, `runner.go` (+ tests)
  - `gratia-backend/internal/agents/supervisor_guardrails.go`, `supervisor_leaf.go`, `progress.go` (+ tests)
  - `gratia-backend/internal/handlers/agent_run.go`
  - `gratia-backend/internal/platformassist/catalog.json`
- **Frontend:**
  - `gratia-frontend/src/pages/admin/build/agents/edit.astro` & `public/lib/admin/agent-edit/agent-edit-main.js`
  - `gratia-frontend/public/lib/agent-run-sse.js`
  - `gratia-frontend/src/pages/app/index.astro`, `public/lib/app/chat.js`, `src/styles/app-chat.css`
  - `gratia-frontend/src/layouts/AdminLayout.astro`, `src/styles/gratia-console-shell.css`
  - `gratia-frontend/src/pages/embed/index.astro`, `public/lib/embed/chat.js`, `src/styles/embed-chat.css`
  - `gratia-frontend/src/lib/i18n-en.json`, `src/lib/i18n-es.json`
  - Embedded dist synced to `gratia-backend/internal/static/web/dist`

## Verification Plan
1. Unit tests (`go test ./...`) covering:
   - `contextpolicy` parse/normalize/round-trip/validation for `progress_narration`.
   - `runstep.SanitizeProgress` (length cap, markdown stripping, tool-name stripping) and `FallbackProgressLabel` (es/en).
   - Preamble diversion to `kind: "progress"`, `max_updates` cap, `min_delay_ms` throttling, deterministic fallback, and pure `Message.Content`.
   - `EmitStep == nil` leaves system prompt and `Message.Content` completely unchanged.
2. Frontend production build (`npm run build`) + embedded dist sync.
3. Live verification post-deploy: SSE stream with `event: step` (`kind: "progress"`), visible bubbles above final answer before & after reload, Support Hub + `gratia-assistant`, and Eval suite regression check.
