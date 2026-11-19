# Manual test script — Reasoning effort (LLM + Agent)

> **When to use:** after deploying k3s-dev with migration `00053` applied and embedded frontend.  
> **Plan:** [`PLAN_REASONING_EFFORT.md`](PLAN_REASONING_EFFORT.md)  
> **Precedence:** **agent > LLM > omit** · `NULL ≠ none` · body with `reasoning` wins

---

## 0. Preparation

```bash
cd deploy/k3s-dev
make dev
# If seed rows lack reasoning_effort, re-seed or edit in UI.
make seed   # optional; requires OPENROUTER_API_KEY

curl -fsSk https://gratiamesh.local/health
# After UI changes: PATH="$HOME/.nvm/versions/node/v22.12.0/bin:$PATH" make -C ../.. frontend-embed
```

Login: https://gratiamesh.local/login · `root` / `root`

API key (`sl_...`): Users → root → regenerate/copy.

```bash
export GM=https://gratiamesh.local
export GM_KEY='sl_...'
```

Useful seed models (OpenRouter, with `reasoning`): `gemini-2.5-flash-lite`, `deepseek-v4-flash`, `kimi-k2.6`.

Fixed prompt to compare effort (copy as-is):

```
Solve step by step: a train goes 60 mph for 2.5 hours. What distance does it travel? Explain the reasoning.
```

---

## 1. UI — model form

| # | Step | Expected | ☐ |
|---|------|----------|---|
| 1.1 | Open `/admin/build/models` → New / Edit LLM (type=llm) | **Reasoning effort** select visible (next to Temperature) | |
| 1.2 | Type = embeddings | Reasoning select **hidden** | |
| 1.3 | Chat LLM: effort = `medium` → Save | Saves; reopen shows `medium` | |
| 1.4 | Empty effort → Save → reopen | Empty field (NULL in DB) | |

---

## 2. UI — agent form

| # | Step | Expected | ☐ |
|---|------|----------|---|
| 2.1 | `/admin/build/agents` → New / Edit | **Reasoning effort** with “Use LLM default” | |
| 2.2 | Agent empty + LLM `medium` from §1 | Reopen: empty select (inherits) | |
| 2.3 | Agent effort = `none` → Save | Reopen: `none` | |
| 2.4 | Change to `high` → Save | Reopen: `high` | |

---

## 3. Precedence agent > LLM (agent API)

### 3.1 Inherit (agent NULL, LLM `medium`)

```bash
curl -fsSk -X POST "$GM/v1/chat/completions" \
  -H "Authorization: Bearer $GM_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"agent:INDICATOR","messages":[{"role":"user","content":"Say only: ok"}],"stream":false}'
```

| Expected | ☐ |
|----------|---|
| 200; upstream `reasoning.effort=medium` (optional log check) | |

### 3.2 Agent override (`none` over LLM `high`)

| Expected | ☐ |
|----------|---|
| Upstream `reasoning.effort=none` | |

### 3.3 Body wins

```bash
curl -fsSk -X POST "$GM/v1/chat/completions" \
  -H "Authorization: Bearer $GM_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"agent:INDICATOR","messages":[{"role":"user","content":"Say only: ok"}],"reasoning":{"effort":"low"},"stream":false}'
```

| Expected | ☐ |
|----------|---|
| Body `low` respected | |

---

## 4. Direct LLM — inject from form

| # | Setup | Expected | ☐ |
|---|-------|----------|---|
| 4.1 | LLM `medium`, no body `reasoning` | Injects `medium` | |
| 4.2 | LLM `medium`, body `minimal` | Stays `minimal` | |
| 4.3 | LLM empty effort | No `reasoning` block | |

---

## 5. Smoke — `low` vs `high`

Same agent, LLM, prompt (§0). Note latency/tokens.

---

## 6. Quick regression

| # | Case | Expected | ☐ |
|---|------|----------|---|
| 6.1 | Embedding LLM | No reasoning select | |
| 6.2 | Agent without LLM | No crash | |
| 6.3 | API `reasoning_effort: "turbo"` | 400 | |
| 6.4 | Playground seed agent | Responds | |

---

## 7. Closing checklist

- [ ] §1–§6 as above  

**Result:** ☐ PASS · ☐ FAIL  
**Date / environment:** _______________