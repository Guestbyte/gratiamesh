# Plan — Console UX/UI unification (Admin)

> Status: **P0/P1 implemented** (shell, tokens, rail collapse, Home/KPI classes).  
> **Punto 1 (agent editor):** shipped — Try drawer + sticky TOC ([`PLAN_AGENT_EDITOR_UX.md`](PLAN_AGENT_EDITOR_UX.md)).  
> **Parked for later:** multi-project (§15). Token debt ✅ (shared `brand.css`). **#2–#6 shipped**.  
> Scope: Gratia Console `/admin/*` (`AdminLayout`, overviews, KPIs, shell, theme).  
> Related: [`brand-colors-gratia-mesh.md`](brand-colors-gratia-mesh.md) · [`brand/BRAND_GRATI.md`](brand/BRAND_GRATI.md) · [`ui-components.md`](ui-components.md) · [`PRODUCT_MAP.md`](PRODUCT_MAP.md)

---

## 1. Verdict

The Console IA (Product / Discover / Build / Operate / Manage) is sound and matches the product map. The friction is **visual density + dual design systems + shell chrome**, not a need to invent a new product taxonomy from scratch.

**Primary jobs that feel hard today**

| Job | Friction |
|-----|----------|
| See platform health / KPIs at a glance | Same flat KPI tiles everywhere; health repeated on Home, Operate Overview, Metrics |
| Edit agents | Long single-page form; no sticky section nav; chrome + rail steal width |
| Move between sections | Top nav + left rail + breadcrumb + Home link + project stub = redundant chrome |
| Trust light mode as “professional ops UI” | Console light theme is **Silk Moth cream/honey** (`gratia-console-theme.css`), while brand guide is **Deep Mesh & Core Glow** (ocean/teal) |

**Confirm:** keep the five-section model. Adjust rail grouping, shell chrome, KPI patterns, and tokens — do not rebuild IA from zero.

---

## 2. Current surface (as of analysis)

### 2.1 Shell

| Element | Location | Notes |
|---------|----------|--------|
| Top banner | `AdminLayout.astro` | Brand, **project selector (placeholder)**, search/⌘K, section nav + flyouts, locale, theme, profile |
| Left rail | `.g2-rail` | Per-section links; fixed ~200px; **not collapsible** |
| Breadcrumb | `.g2-breadcrumb` | Always includes Home link |
| Footer | `.g2-footer` | Brand + **version**, health popover, shortcut links; **no GitHub** |
| Theme default | `data-theme="dark"` + `localStorage` | Dark wins unless user chose light |

### 2.2 Dual token systems (root cause of “unprofessional light”)

| System | Files | Palette | Used by |
|--------|-------|---------|---------|
| **Brand** | `theme/brand.css` | Ocean / Teal / Amber / Ghost hex (single source) | Imported by chat + console |
| **gm-*** semantics | `theme/tokens.css` | `--bg` / `--surface` / … over brand | Chat `/app`, legacy |
| **g2-*** semantics | `gratia-console-theme.css` | `--g2-bg` / `--g2-brand` / … over brand | **Admin Console** |

Mascot colors (cream/honey) are valid for **illustration**. For an **ops console**, cream + honey primary reads soft/editorial, not enterprise. Light mode should lean on Deep Mesh neutrals + teal action, keep honey as **accent only** (warnings, mascot, rare highlight).

### 2.3 Navigation inventory

```
Home                    → /admin/
Product                 → Overview, Chat (/app/), My Documents
Discover                → Overview, Knowledge, Datasources, Data Retrievers
Build                   → Overview, Models, Agents, Data Agents, Tools, Sandboxes, Playground
Operate                 → Overview, Jobs, Runs, Approvals, Invocations, Webhooks,
                          Alerts, Autoscaling, Metrics,
                          Eval datasets / suites / runs   ← dense rail
Manage                  → Overview, Users, Groups, RBAC, Settings, Sign-in,
                          Import/Export, Audit
```

Bug/debt: `sections[]` still sets Discover/Build/Operate/Manage `href: '/'` (flyout buttons work; direct section click does not land on overview).

### 2.4 KPI / hub pattern today

Almost every hub/list page uses the same block:

```
g2-page__header (title + subtitle + Refresh)
g2-kpis → many equal-weight g2-kpi tiles (counts / status strings)
optional g2-quick cards (emoji + title)
```

Problems: no hierarchy (critical vs inventory), no sparklines/trends, emoji as visual system, Health duplicated 3×, list KPIs that are really filters (Agents, Knowledge) compete with platform KPIs for the same visual language.

### 2.5 Agent editor

`/admin/build/agents/edit` — WordPress-style two-column form (identity, model, knowledge, tools, budgets, channels…). Usable but cognitively long; no in-page TOC; rail + header width hurts editing on laptop.

---

## 3. Personas (console)

| Persona | Goal | Needs from UI |
|---------|------|----------------|
| **Platform admin** | Health, jobs, users, settings | Sparse Home, clear alerts, Manage/Operate deep links |
| **Builder** | Models → Agents → Tools → Playground | Build hub + editor that keeps focus; less chrome |
| **Data steward** | Knowledge / datasources / retrievers | Discover hub + filter KPIs that feel like filters, not dashboards |
| **Operator / eval** | Runs, jobs, metrics, eval | Operate grouped; Metrics as the deep dashboard, not a clone of Home |

---

## 4. Proposed menu / submenu structure

**Keep** top sections. **Change** landing hrefs, Home placement, and Operate/Manage grouping.

### 4.1 Top banner (sections)

| Section | Click target | Rail |
|---------|--------------|------|
| *(Brand)* | `/admin/` Home | — |
| Product | `/admin/product/overview` | unchanged |
| Discover | `/admin/discover/overview` | unchanged |
| Build | `/admin/build/overview` | unchanged |
| Operate | `/admin/operate/overview` | **regroup** (below) |
| Manage | `/admin/manage/overview` | light regroup |

**Remove** the separate **Home** item from the top nav (brand becomes Home).  
**Remove** Projects dropdown from header (no multi-project yet; YAGNI). Reintroduce under Manage when real projects exist.  
**Remove** version from header (keep in footer).

### 4.2 Operate rail (proposed)

```
Overview
── Runtime ────────────────
Jobs
Agent runs
Approvals
Tool invocations
── Connectivity ───────────
Webhooks
Alerts
Autoscaling
── Insight ────────────────
Metrics
Eval                     → flyout or nested: Datasets | Suites | Runs
```

Minimum lazy version: keep three Eval links but under a visual **Eval** group header in the rail (no new routes). Full version: one `Eval` rail item + sub-tabs on a shared page.

### 4.3 Manage rail (proposed)

```
Overview
Users
Groups
RBAC
── Access ─────────────────
Sign-in (SSO)
── Platform ───────────────
Settings
Import / Export
Audit
```

### 4.4 Product / Discover / Build

No structural rename. Product stays end-user facing; Discover = corpus; Build = construction.

**Playground (planned):** not a Build rail page and not a banner shortcut. Chat/test lives **inside** the agent editor (Try drawer — already shipped) and **inside** the model detail/editor (Try for LLM). Standalone `/admin/build/playground` goes away (redirect → Agents or deep-link into Try). See §15.1.

---

## 5. Home and section hubs

### 5.1 Global Home (`/admin/`)

**One job:** “Is the platform OK, and where do I go next?”

| Zone | Content | Rule |
|------|---------|------|
| **Status strip** | Overall + degraded components only (not every healthy service as a KPI tile) | Compact row / dots, not 6 equal cards |
| **Attention** | Failed jobs, open approvals, alerts firing | Only if count > 0 or always show with muted zero |
| **Pulse (24h)** | Requests, tokens, active sessions | 3 metrics max; link → Metrics |
| **Go to** | 4–6 links by persona (Build agents, Knowledge, Jobs, Metrics, Users, Settings) | Text + icon (SVG), no emoji grid |

Drop full inventory grid (users/agents/llms/…) from Home — that lives on section overviews and Metrics.

### 5.2 Section overview pattern (Product / Discover / Build / Operate / Manage)

Shared skeleton:

```
PageHeader (title, one-line purpose, primary CTA if any)
Hero metrics (3–4 section-specific, hierarchical)
Secondary row OR table snapshot (optional)
Section shortcuts (links to rail children)
```

| Section | Hero metrics (examples) | CTA |
|---------|-------------------------|-----|
| Product | Sessions 24h, messages, my docs count | Open Chat |
| Discover | Knowledge collections, ready vs error, datasources | Upload / New knowledge |
| Build | Agents enabled, models enabled, tools, sandboxes | New agent |
| Operate | Health summary, jobs pending/failed, runs 24h | View failed jobs |
| Manage | Users, groups, SSO status, last audit events | Invite / New user |

**Metrics page** remains the dense dashboard (inventory + tops + Grafana). Overviews stay lighter than Metrics.

### 5.3 List-page “KPI” filters

Agents / Knowledge style clickable counts stay, but visually as **`g2-filter-stat`** (smaller, outlined, “filter” affordance), not the same class as platform KPI hero cards.

---

## 6. KPI component system (unified)

| Component | Role | Visual |
|-----------|------|--------|
| `StatusStrip` | Health overall + exceptions | Horizontal; status dots; not a KPI grid |
| `KpiHero` | 1–4 primary metrics | Large value, label, optional delta/link |
| `KpiFilter` | List filters | Compact; active state; aria-pressed |
| `MetricRow` | Secondary inventory | Dense definition list or compact grid |
| `Sparkline` (phase 2) | Trend on Pulse / Metrics | SVG; only if API already exposes series |

**Rules**

- One visual weight per page for “the number that matters.”
- Linkable KPIs must look linkable (chevron / hover), not only `cursor:pointer`.
- Prefer status color + text; never color alone.
- No emoji as primary iconography in new work (SVG or none).

---

## 7. Shell changes (explicit requests)

| Request | Proposal | Effort |
|---------|----------|--------|
| Quitar despliegue de proyectos del header | Delete `.g2-project` block + Alpine `projectOpen` | S |
| Icon/nombre entorno clicable → Home | Wrap `.g2-banner__brand` in `<a href="/admin/">` (brand name = environment product name) | S |
| Quitar enlace Home del header | Remove Home from `sections[]`; breadcrumb Home optional (keep crumb only) | S |
| Quitar versión del header | Hide/remove `g2-banner__version` / release span in banner; footer keeps version | S |
| Light mode por defecto | Default `data-theme="light"`; `localStorage` only overrides; update brand-colors doc | S |
| Rail colapsable | Toggle chevron; collapsed = icons or section initials + tooltip; persist `localStorage` `gratia-console-rail` | M |
| Footer → GitHub | Icon link `https://github.com/Guestbyte/gratiamesh` next to brand/version | S |

### 7.1 Collapsed rail behavior

- Expanded: current labels (~200px).
- Collapsed: ~56px; show first letter or small SVG; `title` + tooltip; Overview = section glyph.
- Collapse control: chevron on rail header (and keyboard).
- Home (no rail): no empty gutter.

### 7.2 Header after cleanup (wireframe)

```
[ Logo GratiaMesh ]   [ Search ⌘K ]   Product Discover Build Operate Manage   [EN] [☀] [Avatar]
         └── link Home
```

No Projects · no Home tab · no version pill.

---

## 8. Color / light mode proposal (professional + on-brand)

**Decision:** Console light mode adopts **Deep Mesh** neutrals and teal primary. Honey (`#D9A94E` / Core Amber family) = warning + mascot accent only — not primary buttons.

### 8.1 Proposed light tokens (g2 aliases remapped)

| Role | Hex | Notes |
|------|-----|--------|
| Canvas | `#F4F7F9` | Ghost White (brand guide) |
| Surface | `#FFFFFF` | Cards / rail / banner |
| Border | `#E0E6ED` | Border Gray |
| Text | `#0A2E44` | Deep Ocean |
| Text muted | `#475569` | Steel |
| Primary / action | `#1F90A5` | Mesh Teal |
| Primary hover | `#2BA3B8` | |
| Primary on-btn text | `#FFFFFF` | Ensure WCAG on teal |
| Warning accent | `#F9A825` / honey | Badges, alerts — not fills for primary CTA |
| Success / error / info | keep emerald / crimson / sky (brand semantic) | |

Dark mode: keep deep ink canvas; shift brand accent from honey-primary to **teal** for consistency across themes (honey remains warning).

### 8.2 What this fixes

- Cream parchment background → cool professional gray-blue white.
- Honey buttons → teal CTAs aligned with Deep Mesh logo story.
- One story: mascot (warm) for brand moments; console (cool ocean/teal) for work.

### 8.3 Component polish (spacing / buttons)

| Token | Target |
|-------|--------|
| Page padding | `--g2-space-5` vertical rhythm; consistent `g2-main` padding |
| Primary button | Teal fill, white text, 32–36px height, `--g2-radius-md` |
| Secondary | Surface + border; hover surface-2 |
| Danger | Outline or soft red fill; never honey |
| Focus ring | Teal 2px; visible on light |
| Tables | Stronger header/muted row hover; cell padding from space scale |
| Cards | Prefer border over shadow on light; shadow-sm only for popovers |

Update [`ui-components.md`](ui-components.md): **g2** = Console semantic layer; **gm** = chat/legacy semantics; both share `theme/brand.css` hex.

---

## 9. Agent editor UX (punto 1 — active planning)

Full functional plan, structure inventory, and acceptance:

→ **[`PLAN_AGENT_EDITOR_UX.md`](PLAN_AGENT_EDITOR_UX.md)**

Summary: keep WordPress 2-col; add sticky **“On this page”** jump links (main folds + side Model/Quota/Versions); open `<details>` on jump; no tabs yet; rail already force-collapsed on edit URL.

---

## 10. Implementation phases

Complexity / change / risk (no calendar estimates).

| Phase | Scope | Complexity / ~LOC / risk | Verification | Status |
|-------|--------|---------------------------|--------------|--------|
| **P0 Shell** | Projects out; brand→Home; Home tab out; version out of header; GitHub in footer; light default | S / ~150 / low | Manual shell + E2E selectors if any | ✅ |
| **P0 Tokens** | Remap g2 light (+ dark brand accent) to Deep Mesh; button/spacing pass on shell + one CRUD page | M / ~200 CSS / medium (visual) | Screenshot light/dark; contrast check | ✅ |
| **P1 Rail** | Collapse toggle + persistence; Operate/Manage group labels | M / ~250 / low | Resize + keyboard | ✅ |
| **P1 Home** | Home status + attention + pulse + go-to | M / ~200 / medium | Home smoke | ✅ partial (Home done; overviews parked) |
| **P1 KPI CSS** | `KpiHero` vs `KpiFilter` classes; migrate Agents/Knowledge | S / ~150 / low | Existing E2E KPI tests | ✅ classes; full list migrate parked |
| **P2 Agent editor** | Try drawer + sticky TOC — see `PLAN_AGENT_EDITOR_UX.md` | M / ~400 / low | Edit smoke + jump/Try E2E | ✅ |
| **P2 Metrics** | Dedupe vs Home; live 5m + mix + tops share | M / UI-only / medium | Metrics E2E | ✅ shipped |
| **P2 Overviews** | Align 5 section overviews to hero pattern | M / ~400 / medium | Overview smoke | ✅ shipped |

**Out of scope this plan:** multi-project, React rewrite, new chart library, merging gm+g2 into one file (document debt only).

---

## 11. Acceptance criteria (when implementing)

- [ ] Header has no Projects control, no version, no Home tab; brand navigates to `/admin/`.
- [ ] Default theme is light; toggle still persists dark.
- [ ] Light surfaces use Ghost/Ocean/Teal; primary buttons are teal on white text.
- [ ] Left rail collapses and state persists across reloads.
- [ ] Footer shows GitHub icon → `Guestbyte/gratiamesh`.
- [ ] Home shows status + attention + pulse + go-to — not a full inventory wall.
- [ ] Section overviews follow the shared hero pattern; Metrics stays the dense view.
- [ ] List filter stats no longer share identical styling with hero KPIs.
- [ ] `make frontend-embed` after UI changes; smoke `/admin/` light mode.

---

## 12. Open questions (defaults if silent)

| Question | Default |
|----------|---------|
| Collapse rail by default? | Expanded on desktop; collapsed remembered if user sets it; **force collapsed on agent edit** |
| Keep honey anywhere in chrome? | Favicon/avatar only; not buttons |
| Eval as one rail item? | Group headers first; single item later |
| Breadcrumb still shows Home? | Yes (text), since header Home tab is gone |
| Environment name vs product name? | Keep branding API name; click → Home (projects deferred) |

---

## 13. File touch map (implementation)

| Area | Files |
|------|--------|
| Shell | `gratia-frontend/src/layouts/AdminLayout.astro`, `styles/gratia-console-shell.css`, `public/lib/admin/shell.js` |
| Theme | `lib/gratia-console-theme.css`, `docs/brand-colors-gratia-mesh.md` |
| Home / hubs | `pages/admin/index.astro`, `*/overview.astro` |
| KPI styles | `gratia-console-shell.css` (+ page classes) |
| Docs | this plan, `ui-components.md`, `docs/README.md` |

---

## 14. Summary

IA stays Foundry-like. P0/P1 + puntos **1–6 shipped** + Eval rail B. Remaining opportunistic: multi-project.

---

## 15. Parked backlog (después del punto 4)

| # | Item | Functional UX (what the user feels) | When to pick up |
|---|------|--------------------------------------|-----------------|
| **2** | Section overviews hero | Shared hero + Attention/Pulse or corpus heroes; letter marks | ✅ shipped |
| **3** | Metrics vs Home | Live 5m hero + 24h/7d + UI/API mix + by-source + tops %; no health/inventory | ✅ shipped |
| **4** | List KPI → filter migrate | Compact dashed filter chips + `aria-pressed` on Agents/Knowledge/Jobs/Models/… | ✅ shipped |
| — | Token debt (gm vs g2 merge) | ✅ shared `theme/brand.css`; g2/gm keep semantic prefixes | done |
| — | Eval rail collapse | ✅ one rail `Eval` + tabs on `/admin/operate/eval`; legacy URLs redirect `?tab=` | done (`v0.16.17`) |
| **5** | Playground → Agent + Model only | ✅ shipped | No rail/page/banner playground; Try on agent (done) + Try on model; retire standalone page | Next UX slice |

**Out of scope for now:** multi-project (no product surface today).

Point-by-point order with the user: **1 ✅ → 2 ✅ → 3 ✅ → 4 ✅ → 5 (plan)**.

### 15.1 Playground relocation (punto 5) — plan

**Goal:** Testing is contextual. You try *this* agent or *this* model, not a global chat picker.

| Surface | Today | Target |
|---------|--------|--------|
| Build rail `Playground` | Link → `/admin/build/playground` | **Remove** from rail |
| Build overview quick card | Link to playground | **Remove** (or replace with Agents) |
| Footer / i18n hub copy | Mentions playground page | Drop page refs |
| Agent list ▶ | Often jumps to playground | Open agent editor with Try open (`?try=1`) |
| Agent editor Try drawer | Shipped (`v0.16.10`) | **Keep**; drop “open full Playground” button |
| Model list / detail | No Try | **Add** Try drawer (chat completions against that LLM) |
| `/admin/build/playground` (+ legacy `/playground`, `/chat`) | Full page agent|LLM picker | Soft-delete: redirect `?agent=` → editor Try, `?llm=` → model Try, else → Agents |
| E2E `build-playground.spec.ts` | Page flows | Retarget to agent Try + model Try |

**Grilled decisions (locked):**

| # | Decision |
|---|----------|
| 1 | Primary user = builder editing a specific agent/model (not loose demo chat) |
| 2 | Model Try = right drawer on **Models list** (not modal, not new edit page) |
| 3 | Remove Build rail Playground; `/admin/build/playground` **redirects** (`?agent=` → editor Try, `?llm=` → Models Try, else → Agents) |
| 4 | **Remove** agent-list ▶ (no playground shortcut); editor keeps Try only (drop “open full Playground”) |
| 5 | Model Try only for **enabled chat/LLM** models |
| 6 | One thread + Reset; **no** session-history sidebar |
| 7 | Try = **saved** config; dirty → hint “Save to try changes” |
| 8 | Open Model Try via row **Try** action button |
| 9–10 | **Attachments (images)** on **both** Tries in the **same ship** as relocate |
| 11 | Shared Try UI module; each screen shows only its own target (agent **or** model) |
| 12 | Remove Build overview Playground card + footer Playground link |

**Out of scope this slice:** multi-project; new backend; non-image attachments; session archive UI; advanced Try/Runs traces (§15.2 — next ship).

**Complexity:** `L` · ~500–800 LOC UI + E2E (relocate + shared Try + attachments) · risk medium · surface: `AdminLayout`, `playground.astro`→redirect, `agents*`, `models.astro`, `agent-edit-try` / shared try lib, E2E.

**Verification:** E2E agent Try (+ image attach) + model Try (+ image attach); rail/overview/footer have no Playground; old URL redirects; agent list has no ▶.

### 15.2 Try / Operate Runs advanced traces (punto 6) — ✅ shipped (`v0.16.15`)

**Goal:** After each Try reply (and in Operate → Runs), a **compact strip** + shared **Details** dialog.

**Grilled decisions (locked):**

| # | Decision |
|---|----------|
| 1 | Surfaces = **Try** (agent + model) **and** Operate → Runs (same Details UI) |
| 2 | Per reply: compact summary + **Details** (not always-expanded timeline) |
| 3 | Compact strip: agent = tokens + tok/s + ms + `#tools` + `#kb`; model = tokens + tok/s + ms |
| 4 | Details: Overview, Timeline (`executionSteps`), Tools, Knowledge/citations/quotes, Reasoning, Subagents, Guardrails — **complete Operate Runs** to match |
| 5 | **Out:** per-call LLM breakdown, TTFT (keeps Complexity out of XL/runtime-heavy) |
| 6 | **Ship after** §15.1 playground relocate (two ships) |
| 7 | Knowledge layer: resolve KB **name + source_type** + via; dedicated **Graph** section (summarize `search_graph_*` / `traverse_graph` / `get_graph_node` tools); **citation snippets** in Details (truncate + existing redaction; PII-aware) |
| 8 | Sandbox/MCP tools: persist `backend` / `mcp_server` / `mcp_command` on trace tools; resolve **sandbox id/name**; links to Sandbox + Invocations; **Open logs** on demand (not embedded). Same Details UI in **agent Try** and **Operate → Runs** |

**Complexity (this ship alone):** `L` · ~800–1.2k LOC (UI shared dialog + strip + KB/graph + sandbox meta/links/logs) · risk medium (PII snippets; 60KB trace cap; log fetch ACL) · surface: Try drawers, `runs.astro`, `agent_run_traces` persistence, sandbox resolve + logs API · verification: E2E Try Details (KB+graph+snippet+SB links/logs) + Operate Runs Details parity.

**Skipped until asked:** TTFT, per-LLM-call tokens/ms, FinOps cost in Details.
