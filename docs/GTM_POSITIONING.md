# GTM — Positioning: governed context + agent evaluation

> Audience: landing, pitch, OSS, professional-services sales. Aligned with [`OPEN_SOURCE_STRATEGY.md`](OPEN_SOURCE_STRATEGY.md) §0.5 (*experience first*).

## 0. Founder ethos (tone, not the buyer thesis)

**Do not lead sales with this.** Buyers buy governed context + eval. Keep the founder story in About / README / brand:

- ***Gratia*** = Latin *gratitude* — the software is a dump of lived experience into one free, usable platform (Apache-2.0, no feature gates).
- ***Learn-it-all*** — opposite of know-it-all: keep learning, and land each useful lesson as something that **runs** in GratiaMesh (code, preset, guardrail, eval), not a private note pile.

Canonical write-up: [`WHY_GRATIAMESH.md`](WHY_GRATIAMESH.md). Brand gift metaphor: [`brand/BRAND_GRATI.md`](brand/BRAND_GRATI.md).

**Voice tip:** gratitude and reciprocity may appear in “why we open-source”; the hero stays *“Connect your knowledge. Govern your AI.”*

---

## 1. Thesis in one sentence

**GratiaMesh is the platform where you run agents with governed context — and where you prove, with your own data, that those agents are ready for production.**

These are not two products: it is **runtime + lab** on the same PostgreSQL, the same Operate UI, and the same agents.

---

## 2. The two pillars (how to name them without confusion)

| Pillar | What you promise (experience) | What you are not |
|--------|------------------------------|------------------|
| **Governed context** | Answers anchored in *your* knowledge, with spend limits, traces, and policies — on your infrastructure | Not “another chat” or an OpenAI wrapper |
| **Evaluation on your data** | Upload or import cases (dataset), define judges and suites, run and compare against a baseline before publish or after each change | Not only a generic benchmark framework detached from runtime |

**Bridge line:** *“Govern in production. Prove with your data before you ship.”*

---

## 3. Narrative by buyer moment

### 3.1 Hero (10 seconds)

Keep H1 experience-first ([`PLAN_LANDING_PAGE.md`](PLAN_LANDING_PAGE.md)): *“Connect your knowledge. Govern your AI.”*

**Suggested subtitle (adds eval without stealing the H1):**

- *Open-source governed context platform, with built-in agent evaluation on your datasets.*

### 3.2 Platform / CISO / data owner

- **Pain:** “We don’t know what the agent does in production or what it costs.”
- **Promise:** traces per run, quotas, kill-switch, audit, data in your PG.
- **Eval as proof:** “Before opening to users, the suite runs on cases *you* define; soft/hard gate ties to the agent version.”
- **Full-surface lab (not a separate market wedge):** [`UC_08_GOVERNED_SUPPORT_HUB.md`](UC_08_GOVERNED_SUPPORT_HUB.md) — UC-01 plus Strata multi-format corpus, data products, ai-memory preferences, public API tools, and `ch_*` channel. SQL path: [`UC_09_SQL_DATA_OPS.md`](UC_09_SQL_DATA_OPS.md).

### 3.3 Product / ML / agent teams

- **Pain:** “We change the prompt or model and break things without noticing.”
- **Promise:** versioned datasets, judges (exact, contains, similarity, LLM adherence), compare vs last good run, schedule.
- **Governed context as differentiator:** you are not evaluating a loose script; you evaluate the **same agent** that later serves RAG + tools on the platform.

### 3.4 Education / NGO / SME (OSS)

- **Pain:** “We want useful AI without handing data to an opaque cloud.”
- **Promise:** self-host, presets, tutor with citations.
- **Eval:** “Test the tutor on curriculum questions before giving it to students.”

---

## 4. Map — one story, two layers

```text
         ┌─────────────────────────────────────┐
         │   ADOPTION (what you sell first)     │
         │   One command → wizard → first value │
         └─────────────────┬───────────────────┘
                           │
         ┌─────────────────▼───────────────────┐
         │  LAYER A — Governed context (runtime)│
         │  Knowledge · RAG · agents · guardrails│
         └─────────────────┬───────────────────┘
                           │ same agents, same DB
         ┌─────────────────▼───────────────────┐
         │  LAYER B — Eval (lab)                │
         │  datasets · suites · runs · gates    │
         └─────────────────────────────────────┘
```

**GTM rule:** in the first conversation never lead with Bifrost/pgvector. Order: (1) what I can do in 30 minutes, (2) governance in one sentence, (3) eval on my data, (4) architecture as proof.

---

## 5. Common objections

| Objection | Short answer |
|-----------|--------------|
| “Is this Langfuse / observability?” | Observability helps; GratiaMesh **runs** the agent with context and **evaluates** releases on your cases. |
| “Is this a promptfoo-style eval framework?” | Similar judges are fine, but eval runs against **real platform agents and RAG**, not a mock. |
| “Is this a vector DB?” | Vectors live in **your** PostgreSQL; the product is governance + agents + eval, not storage sales. |

---

## 6. Relation to the public roadmap

| Agreed priority | GTM |
|-----------------|-----|
| **P0/P1** — One command + wizard + bare-first | Message: *“Try GratiaMesh in one command.”* README and landing point here, not at k3s. |
| **P2** — Readiness (forecast cost, tool-call contracts, continuous eval) | Secondary message for teams already in pilot: *“Production-grade guardrails.”* Do not lead the hero with this until P0/P1 are done. |

Technical adoption plan: [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md).

---

## 7. Message metrics (qualitative)

- A visitor can repeat in one sentence: **what it is** and **how to prove an agent with their data**.
- Quickstart gets to **login + (cited chat OR first eval run)** in under 30 minutes.
- Professional services are sold as *“we help you operate and evaluate in your context”*, not as feature unlocks.
