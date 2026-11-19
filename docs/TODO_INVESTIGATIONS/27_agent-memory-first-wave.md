# NN 27 — Agent Memory: The First Wave (Modern Data 101, 2026-09-08)

> **Source:** [Agent Memory: The First Wave](https://moderndata101.substack.com/p/agent-memory-the-first-wave) (Animesh Kumar, 2026-09-08) · analysis against the codebase 2026-09-09.
> **Status:** closed research → absorbed into [`GRAPH_MEMORY_PLAN.md`](../GRAPH_MEMORY_PLAN.md) **Phase 5b** (T5b.1–T5b.3) + **T5.2b** + abstention in **T5.5**.
> **Related:** `TODO_INVESTIGATIONS/08_agentic-capability-stack-c4-rdf-bridge.md` (C4/KG) · `07_wiki-collection-no-rag.md` (#11 Wiki) · `10_agentic-capability-stack-c7-provenance.md` (C7 provenance) · `PLAN_CONTEXT_POLICY.md` (context window layer).

## Core thesis

What you discard on the **write path** is unrecoverable on the read path: capture/resolve/persist happen before the question exists; retrieval comes after. The article distinguishes three layers the market conflates:

| Layer | What it is | In GratiaMesh today |
|------|--------|-------------------|
| Context window | What the model sees per turn | F0–F3 context policy (migration `00054`, `contextpolicy`) |
| Retrieval | World facts (docs) | Hybrid RRF + `require_rag_citation` |
| Memory | Cross-session experience on a relationship | gap — shared graph memory is the closest fit (#11 Wiki WIP) |

## The six first-wave cracks vs GM

| # | Crack | GM situation |
|---|--------|--------------|
| 1 | Extraction loses to verbatim (+15.9/+22 pts in ablations); verbatim+structure matches the best | aligned: `knowledge_graph_chunk_links` anchors entity to chunk; T5.2 reinforces |
| 2 | Benchmarks do not measure updates/ordering/abstention (22.5% of LoCoMo are refusals; harnesses drop them) | golden corpus measures precision@k; no abstention → **T5.5b** |
| 3 | One correction erases its own history (DELETE/window/no reason); *nobody has shipped this well* | `mutate_graph` is destructive today → **Phase 5b T5b.1/T5b.2/T5b.3** |
| 4 | Memory makes the agent agree with you (asserted ≡ observed) | no acquisition typing → **T5.2b** |
| 5 | Evidence and assumptions score the same (no confidence/provenance on write path) | T5.2 covers LLM extraction; agent write path uncovered → **T5.2b** |
| 6 | Chat is not where memory lives (Slack/Jira/Notion/CRM); memory = platform: incremental sync, permission inheritance on write, dedup, identity resolution, propagating deletion | GM is already a platform (single PG + connectors); missing Slack/Jira/Notion/Confluence (`KNOWLEDGE_SOURCES_PLAN` §2.2) and propagating deletion (precedent: web crawler tombstones) |

## Article requirements → GM destinations

| Req | Requirement | Destination | Status |
|-----|-----------|---------|--------|
| R1 | Source next to derived fact | GRAPH_MEMORY T5.2 + `chunk_links` | planned |
| R2 | Type memory by acquisition (`observed/asserted/inferred`) | GRAPH_MEMORY **T5.2b** | planned (new) |
| R3 | Additive change, never destructive (correction = new record with author+timestamp+reason+replaced) | GRAPH_MEMORY **Phase 5b** | planned (new) — *most differentiating: nobody has it* |
| R4 | Ingest where real work happens | `KNOWLEDGE_SOURCES_PLAN` §2.2 + #6 PAR (write-time ACL) + tombstones→propagating deletion | partial |
| R5 | Measure updates/ordering/abstention | GRAPH_MEMORY T5.5 + **T5.5b** | partial |

## Key strategic insight

**The moat = accumulated human corrections.** Embeddings, graphs, and extractions regenerate for free with next year's model; human corrections do not — they exist only because someone saw the agent fail and fixed it. A competitor with more compute starts that corpus at zero. GM must treat admin graph CRUD as a first-class correction log (T5b.3).

**Context layer ≠ memory layer:** the context layer (shared semantics, authored, correct for everyone) and the memory layer (observed, useful for one relationship) are peers, not one thing. Mixing them produces the anti-pattern "slow, badly governed context layer". GM's graph today is ambiguous (shared + agent-writable); Phase 5b gives it memory semantics without breaking its shared-knowledge role. Upward handoff (human correction → review official definition) remains an observation, no backlog item.

## What NOT to do (article anti-patterns applied to GM)

- Do not adopt Graphiti/Neo4j or a memory sidecar (Zep footprint: 600k tokens/conversation; self-host deprecated) — already ruled out in GRAPH_MEMORY_PLAN.
- Do not store only extracted structure without verbatim (crack 1): `chunk_links` is mandatory, not optional.
- Do not wait for a benchmark that certifies R4/crack 6: none exists — least academic coverage and what enterprise buyers hit first.