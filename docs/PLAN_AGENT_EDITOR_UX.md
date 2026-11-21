# Plan — Agent editor UX (punto 1)

> Status: **in progress** — Try drawer shipped; sticky TOC still planned.  
> Parent: [`PLAN_CONSOLE_UX_UI.md`](PLAN_CONSOLE_UX_UI.md) §P2.  
> Page: `/admin/build/agents/edit?id=…` · source `gratia-frontend/src/pages/admin/build/agents/edit.astro`

Other Console UX leftovers (overviews, Metrics, list filters) stay parked in the parent plan — this doc is **only** the agent editor.

### Shipped: Try drawer (Foundry-style)

Header **Try** opens a right-side chat panel that creates a playground session for the current agent and streams `/api/v1/agents/{id}/run`. Tests the **last saved** config (toast if dirty). Full Playground stays as a link inside the panel. See `agent-edit-try.js`.

---

## 1. Job to be done

A builder opens an agent to **change one thing and leave** (prompt, model, tools, channels, quota) — or to **create** a new agent with name + model + first instructions.

They should always know:

1. **Where am I** in the agent config?
2. **How do I jump** to the part I care about without hunting?
3. **What is “live” vs draft**, and how do I Save / Publish?

---

## 2. What exists today (structure)

Layout inspired by classic WP post editor: **main column + right side**.

```
┌──────────────────────────────────────────────────────────────┐
│ ← Agents   [Name]  draft/live badges     Help · Playground · Save │
├────────────────────────────────────┬─────────────────────────┤
│ MAIN (scroll)                      │ SIDE (~340px)           │
│                                    │                         │
│ Identity (always open)             │ Publish (enabled+Save)  │
│ ▸ Behavior (folded)                │ Model (LLM select)      │
│ ▸ Knowledge & data (folded)        │ Token quota             │
│ ▸ Channels (open if editing)       │ Cost/run estimate       │
│ ▸ Tools (folded)                   │ ▸ Versions              │
│ ▸ Advanced orchestration (folded)  │ ▸ Alert rules           │
│                                    │ Danger zone (delete)    │
└────────────────────────────────────┴─────────────────────────┘
```

| Zone | Blocks | UX notes |
|------|--------|----------|
| **Main** | Identity, Behavior, Knowledge, Channels, Tools, Advanced | Most of Behavior/Knowledge/Tools/Advanced start **collapsed** (`<details>`). Channels open when editing. |
| **Side** | Publish, Model, Quota, Cost, Versions, Alerts, Delete | Always visible while scrolling main — but **Model lives here**, not in main. |
| **Chrome** | Console left rail + page header | Already collapses rail on this URL; still competes for width on laptop. |

E2E (`e2e/console/agent-edit.spec.ts`) asserts folds start closed and create/edit flows work — any nav must **open** a fold when jumping into it.

---

## 3. Functional problems (user language)

| Symptom | Why it happens |
|---------|----------------|
| “I can’t find Tools / Channels / the prompt” | Long page + folds closed; no map of the page |
| “Where do I pick the model?” | Model is on the **right**, not next to Behavior/Identity |
| “I opened Behavior and drowned” | One fold mixes instructions, generation knobs, HITL, ACL, tool allow/deny |
| “Am I editing live or a draft?” | Badges exist, but navigation doesn’t reinforce publish mental model |
| Laptop feels cramped | Console rail + side column + main — even with rail collapsed |

**Not the problem (yet):** lack of tabs, lack of a wizard, lack of React. The page already has the right *pieces*; orientation is missing.

---

## 4. Personas on this page

| Persona | Typical visit | Needs |
|---------|---------------|--------|
| **Builder** | Change prompt / tools / channels | Jump to one section, save, playground |
| **FinOps / admin** | Quota, enabled flag, cost glance | Side panel stays; don’t bury Publish |
| **New agent** | Name + model + short prompt | Identity + Model + Behavior visible path |

---

## 5. Proposed UX (lazy, incremental)

### 5.1 In-page “On this page” nav (core)

Sticky **mini-index** of destinations (jump links), not a redesign.

**Destinations (functional labels):**

| Nav label | Lands on | Notes |
|-----------|----------|--------|
| Identity | main Identity | always open |
| Instructions | Behavior fold | **open fold** on jump |
| Knowledge | Knowledge fold | open on jump |
| Channels | Channels fold | only when editing |
| Tools | Tools fold | open on jump |
| Advanced | Advanced fold | open on jump |
| Model | side Model | scroll/focus side block |
| Quota | side Quota | same |
| Versions | side Versions | open details if closed |

**Behavior of a jump:**

1. Expand target `<details>` if closed.  
2. `scrollIntoView` with offset under sticky header.  
3. Mark nav item as current (IntersectionObserver or click state).  
4. Do **not** change URL hash required for MVP (optional `#!section=` later for deep links).

**Placement (choose one — recommendation A):**

| Option | Description | Pros | Cons |
|--------|-------------|------|------|
| **A — Sticky strip under page header** | Horizontal pills / text links | Cheap; works with side column; mobile-friendly wrap | Less “map” than a left TOC |
| B — Third column left of main | Vertical TOC | Classic docs feel | Three columns on laptop; conflicts with console rail |
| C — Inside side, above Publish | TOC + publish together | One right column | Side already long; TOC scrolls away |

**Decision: A** for first ship. Add B only if A fails a quick usability pass.

### 5.2 Space

- Keep **force-collapsed console rail** on edit URL (already in `shell.js`).  
- Optional: slightly narrower side (320→300) only if TOC strip needs room — YAGNI until measured.

### 5.3 Save / Publish (no redesign)

- Keep primary **Save** in header + side Publish.  
- Jump nav must not steal the Save affordance.  
- Sticky bottom bar = **out of scope** until jump nav is validated.

### 5.4 Explicitly not now

- Tabs that replace folds (high churn, breaks E2E folds contract).  
- Splitting Behavior into 3 pages.  
- Moving Model into main (side is correct for “always visible binding”) — only **link it from the TOC**.  
- Wizard for create.

---

## 6. Wireframe (target)

```
┌──────────────────────────────────────────────────────────────┐
│ ← Agents   Research bot   Draft pending     Playground  Save │
├──────────────────────────────────────────────────────────────┤
│ On this page: Identity · Instructions · Knowledge · Channels │
│               Tools · Advanced · Model · Quota · Versions    │  ← sticky
├────────────────────────────────────┬─────────────────────────┤
│ [sections as today]                │ Publish / Model / …     │
└────────────────────────────────────┴─────────────────────────┘
```

Mobile: TOC wraps or becomes a compact `<select>` “Jump to…” — same destinations.

---

## 7. Acceptance (when implementing)

- [ ] Sticky “On this page” nav visible on desktop while scrolling main.  
- [ ] Jump to a folded section **opens** it and scrolls to it.  
- [ ] Jump to Model / Quota / Versions reaches the side blocks.  
- [ ] Create + edit E2E still green (`agent-edit.spec.ts`); add 1–2 tests for jump + open fold.  
- [ ] Console rail stays collapsed by default on this route.  
- [ ] No new dependencies; Alpine + CSS only.  
- [ ] `make frontend-embed` after UI change.

Complexity: **M** / ~200 LOC / risk **low** (layout + scroll helpers).

---

## 8. Verification sketch

1. Open existing agent → TOC lists destinations.  
2. Click Instructions → Behavior expands, prompt in view.  
3. Click Model → LLM select in view.  
4. Click Tools → fold opens.  
5. Narrow viewport → jump control still usable.  
6. Playwright: jump Tools → `open` attribute + visible tool filter.

---

## 9. Parked (not this doc)

See parent plan backlog: section overviews hero pattern, Metrics dedupe, list-page KPI→filter migration, token unification, multi-project, Playground in banner, Eval rail collapse.
