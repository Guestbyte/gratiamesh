-- +goose Up
-- +goose StatementBegin
-- Agent-level RAG mode (E5 in docs/EINO_RESEARCH_AND_PLAN.md; complements
-- docs/RAG_ARCHITECTURES_ANALYSIS.md §3 Arquitectura 3 — Fase 1).
--
-- rag_mode controls how a leaf agent performs retrieval:
--   'always'      — current behavior: pre-inject retrieved context before
--                   the first model call (always when knowledge_ids != []).
--   'tool_only'   — skip pre-injection; expose search_knowledge as a tool
--                   only. The model decides when (and whether) to retrieve.
--   'auto'        — heuristic on query (length / keywords). No extra LLM
--                   call. Falls back to 'always' on ambiguous inputs.
--
-- Default 'always' preserves existing behavior for all agents.
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS rag_mode TEXT NOT NULL DEFAULT 'always';

ALTER TABLE gratia.agents DROP CONSTRAINT IF EXISTS agents_rag_mode_check;
ALTER TABLE gratia.agents
    ADD CONSTRAINT agents_rag_mode_check
    CHECK (rag_mode IN ('always', 'tool_only', 'auto'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.agents DROP CONSTRAINT IF EXISTS agents_rag_mode_check;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS rag_mode;
-- +goose StatementEnd