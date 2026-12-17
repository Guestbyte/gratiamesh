# UC-10 — Multi-Agent Research Desk

> **Status: DOCUMENTED · DEFERRED** — do not run UAT yet. Activate after UC-08 (and ideally UC-09) have a baseline.  
> **Role:** validate **supervisor / leaf orchestration** when a single governed leaf is not enough.

---

## 1. Problem (Problem First)

**One sentence:** Complex research questions need specialized workers (KB, web, optional SQL) and a single synthesis with sources — without uncontrolled cost or contradictory answers.

| Element | Answer |
|---------|--------|
| **Problem** | One agent jams tools / contradicts itself; humans stitch Slack + docs + BI |
| **Person** | L2 support · PMO · research / ops lead |
| **Task** | Decompose → delegate → synthesize with citations / tool evidence |

---

## 2. Gratia surfaces (already exist)

| Surface | Notes |
|---------|--------|
| Agent type **`supervisor`** | Seed: Support Supervisor + children |
| Leaf agents | RAG hub, optional web_search, optional Data Agent path |
| Tool policy / doom-loop | Cost and loop control |
| Eval | Compare **supervisor vs single leaf** on the same dataset |

---

## 3. Design rule (from agent-engineering practice)

**Always A/B:** multi-agent vs one leaf on the same questions.

Ship UC-10 only if supervisor wins on quality **or** clearly wins on maintainability at acceptable cost/latency. Otherwise keep UC-08 leaf.

---

## 4. Suggested metrics (when activated)

| KPI | Measure |
|-----|---------|
| **Value** | Time to researched answer vs manual stitch |
| **Quality** | Pass rate vs leaf; contradiction rate; citation coverage |
| **Cost** | Tokens and latency **vs leaf baseline** |

---

## 5. Out of scope for now

- No new preset required until activation.
- No L1x UAT scenario until this doc is marked active.
- Not a coding / repo agent.

## 6. Activation checklist (later)

1. Freeze a 20–40 question set (can reuse Strata text + a few web-needed asks).  
2. Run leaf UC-08 suite (baseline).  
3. Wire supervisor with 2–3 children.  
4. Same suite + cost/latency table.  
5. Keep or kill multi-agent based on evidence.
