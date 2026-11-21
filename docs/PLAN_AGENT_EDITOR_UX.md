# Plan — Agent editor UX (punto 1)

> Status: **shipped** (Try drawer + sticky TOC). Deploy with product `VERSION`.  
> Parent: [`PLAN_CONSOLE_UX_UI.md`](PLAN_CONSOLE_UX_UI.md) §P2 / §15 (other console UX still parked).  
> Page: `/admin/build/agents/edit?id=…` · `gratia-frontend/src/pages/admin/build/agents/edit.astro`  
> JS: `public/lib/admin/agent-edit/{agent-edit-try,agent-edit-toc}.js` (+ compose in `agent-edit.js`)

---

## 1. Job to be done

A builder opens an agent to **change one thing and leave** (prompt, model, tools, channels, quota) — or to **create** a new agent with name + model + first instructions.

They should always know:

1. **Where am I** in the agent config? → sticky **On this page** TOC  
2. **How do I jump** without hunting? → TOC opens folds and scrolls  
3. **Does it work?** → header **Try** (Foundry-style right chat) without leaving the editor  
4. **Live vs draft** → existing badges + Save / Publish (unchanged)

---

## 2. Layout (current)

```
┌──────────────────────────────────────────────────────────────────────┐
│ ← Agents   [Name]  draft/live          Help · Try · Save             │
├──────────────────────────────────────────────────────────────────────┤
│ On this page: Identity · Instructions · Knowledge · Channels · …     │  sticky
├────────────────────────────────────┬─────────────────────────────────┤
│ MAIN                               │ SIDE (~340px)                   │
│ Identity                           │ Publish                         │
│ ▸ Behavior (Instructions)          │ Model · Quota · Cost            │
│ ▸ Knowledge · Channels · Tools     │ Versions · Alerts · Danger      │
│ ▸ Advanced                         │                                 │
└────────────────────────────────────┴─────────────────────────────────┘
         ▲ Try open → fixed right drawer (chat) over / beside page
```

| Zone | Blocks | Notes |
|------|--------|--------|
| **TOC** | Jump links | Sticky strip; opens `<details>` on jump; Channels/Versions only when editing |
| **Main** | Identity + folds | Behavior/Knowledge/Tools/Advanced start collapsed |
| **Side** | Publish, Model, Quota, … | Model stays on the side (linked from TOC) |
| **Try** | Right drawer | Saved agent via playground session + streamed run |

---

## 3. Shipped: Try drawer (Foundry-style)

| Item | Behavior |
|------|----------|
| Entry | Header **Try** / **Close try** (`v2-agent-edit-try`) |
| Panel | Fixed right drawer under banner (`v2-agent-edit-try-panel`) |
| Session | `POST /api/v1/playground/sessions` with `agent_id` |
| Run | `POST /api/v1/agents/{id}/run?stream=1` + `gmAgentRunSSE` |
| Dirty form | Toast: unsaved edits are **not** in Try — Save first |
| Full Playground | Link inside panel (`v2-agent-edit-run`) |
| New chat | Resets session (`v2-agent-edit-try-reset`) |

**Not in scope:** try-with-unsaved-payload API; model override inside Try (uses agent’s bound LLM).

---

## 4. Shipped: sticky “On this page” TOC

| Nav label | `data-aedit-sec` | Action |
|-----------|------------------|--------|
| Identity | `identity` | scroll |
| Instructions | `behavior` | open fold + scroll |
| Knowledge | `knowledge` | open + scroll |
| Channels | `channels` | edit only |
| Tools | `tools` | open + scroll |
| Advanced | `advanced` | open + scroll |
| Model | `model` | side scroll |
| Quota | `quota` | side scroll |
| Versions | `versions` | edit only; open side details |

Placement: **option A** (horizontal sticky strip under page header). No URL hash required.

---

## 5. Explicitly not now

- Tabs replacing folds  
- Splitting Behavior into multiple pages  
- Moving Model into main  
- Create wizard  
- Sticky bottom Save bar  

---

## 6. Acceptance

- [x] Sticky “On this page” nav  
- [x] Jump opens folded sections  
- [x] Jump to Model / Quota / Versions  
- [x] Try drawer without leaving editor  
- [x] E2E: Try open/close; TOC jump opens Tools  
- [x] Console rail force-collapsed on edit URL (pre-existing)  
- [x] Alpine + CSS only; `make frontend-embed`  

Surface coverage: **N/A** — UI reuse of playground / agent run (no new API, audit, KPIs, `gm_*`, CLI).

---

## 7. Verification

1. Edit agent → TOC visible; click Instructions → Behavior opens.  
2. Click Model → LLM select in view.  
3. Click Tools → fold open + filter visible.  
4. Try → drawer; URL stays on edit; Send uses saved config.  
5. Playwright: `e2e/console/agent-edit.spec.ts` (Try + TOC).  

---

## 8. Parked (parent §15)

Section overviews hero, Metrics vs Home, list KPI→filter, token merge, multi-project.
