# NN 27 — Agent Memory: The First Wave (Modern Data 101, 2026-09-08)

> **Fuente:** [Agent Memory: The First Wave](https://moderndata101.substack.com/p/agent-memory-the-first-wave) (Animesh Kumar, 2026-09-08) · análisis contra el codebase 2026-09-09.
> **Estado:** 🔬 investigación cerrada → absorbida en [`GRAPH_MEMORY_PLAN.md`](../GRAPH_MEMORY_PLAN.md) **Fase 5b** (T5b.1–T5b.3) + **T5.2b** + abstention en **T5.5**.
> **Relacionados:** `TODO_INVESTIGATIONS/08_agentic-capability-stack-c4-rdf-bridge.md` (C4/KG) · `07_wiki-collection-no-rag.md` (#11 Wiki) · `10_agentic-capability-stack-c7-provenance.md` (C7 provenance) · `PLAN_CONTEXT_POLICY.md` (capa context window).

## Tesis central

Lo que se descarta en el **write path** es irrecuperable en el read path: capture/resolve/persist ocurren antes de que exista la pregunta; retrieval después. El artículo distingue tres capas que el mercado confunde:

| Capa | Qué es | En GratiaMesh hoy |
|------|--------|-------------------|
| Context window | Lo que el modelo ve por turn | ✅ F0–F3 context policy (mig `00054`, `contextpolicy`) |
| Retrieval | Hechos del mundo (docs) | ✅ Hybrid RRF + `require_rag_citation` |
| Memory | Experiencia cross-sesión sobre una relación | ⬜ hueco — graph memory compartido es lo más cercano (#11 Wiki WIP) |

## Las 6 grietas de la primera ola vs GM

| # | Grieta | Situación GM |
|---|--------|--------------|
| 1 | Extracción pierde contra verbatim (+15.9/+22 pts en ablations); verbatim+estructura iguala al mejor | ✅ alineado: `knowledge_graph_chunk_links` ancla entidad a chunk; T5.2 lo refuerza |
| 2 | Benchmarks no miden updates/ordering/abstention (22.5% de LoCoMo son refusals; harness los descarta) | 🟡 golden corpus mide precision@k; sin abstention → **T5.5b** |
| 3 | Una corrección borra su propia historia (DELETE/window/sin reason); *nadie lo ha shipeado bien* | ❌ `mutate_graph` destructivo hoy → **Fase 5b T5b.1/T5b.2/T5b.3** |
| 4 | Memoria hace que el agente esté de acuerdo contigo (asserted ≡ observed) | ❌ sin tipado de adquisición → **T5.2b** |
| 5 | Evidencia y suposiciones puntúan igual (sin confidence/provenance en write path) | 🟡 T5.2 cubre extracción LLM; write path agente sin cubrir → **T5.2b** |
| 6 | El chat no es donde está la memoria (Slack/Jira/Notion/CRM); memory = plataforma: sync incremental, permission inheritance en write, dedup, identity resolution, propagating deletion | 🟡 GM ya es plataforma (PG único + conectores); faltan Slack/Jira/Notion/Confluence (`KNOWLEDGE_SOURCES_PLAN` §2.2) y propagating deletion (precedente: tombstones web crawler) |

## Requisitos del artículo → destinos en GM

| Req | Requisito | Destino | Estado |
|-----|-----------|---------|--------|
| R1 | Fuente junto al hecho derivado | GRAPH_MEMORY T5.2 + `chunk_links` | ⬜ planificado |
| R2 | Tipar memoria por adquisición (`observed/asserted/inferred`) | GRAPH_MEMORY **T5.2b** | ⬜ planificado (nuevo) |
| R3 | Cambio aditivo, nunca destructivo (corrección = nuevo record con autor+timestamp+reason+replaced) | GRAPH_MEMORY **Fase 5b** | ⬜ planificado (nuevo) — *el más diferenciador: nadie lo tiene* |
| R4 | Ingestar donde ocurre el trabajo real | `KNOWLEDGE_SOURCES_PLAN` §2.2 + #6 PAR (write-time ACL) + tombstones→propagating deletion | 🟡 parcial |
| R5 | Medir updates/ordering/abstention | GRAPH_MEMORY T5.5 + **T5.5b** | 🟡 parcial |

## Insight estratégico clave

**El moat = correcciones humanas acumuladas.** Embeddings, grafos y extracciones se regeneran gratis con el modelo del año siguiente; las correcciones humanas no — existen solo porque alguien vio al agente fallar y lo corrigió. Un competidor con más compute empieza ese corpus en cero. GM debe tratar el CRUD admin del grafo como correction log de primera clase (T5b.3).

**Context layer ≠ memory layer:** la capa de contexto (semántica compartida, authored, correcta para todos) y la de memoria (observada, útil para una relación) son pares, no una sola. Mezclarlas produce el anti-patrón "slow, badly governed context layer". El grafo GM es hoy ambivalente (compartido + escribible por agentes); Fase 5b le da semántica de memoria sin romper su rol de conocimiento compartido. El handoff ascendente (corrección humana → revisar la definición oficial) queda como observación, sin ítem.

## Qué NO hacer (anti-patrones del artículo aplicados a GM)

- No adoptar Graphiti/Neo4j ni sidecar de memoria (footprint Zep: 600k tokens/conversación; self-host deprecated) — ya descartado en GRAPH_MEMORY_PLAN.
- No almacenar solo estructura extraída sin verbatim (crack 1): `chunk_links` es obligatorio, no opcional.
- No esperar un benchmark que certifique R4/crack 6: no existe — es el que menos cobertura académica tiene y el que el enterprise buyer golpea primero.
