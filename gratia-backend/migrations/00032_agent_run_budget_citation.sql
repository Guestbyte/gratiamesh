-- +goose Up
-- +goose StatementBegin
-- G1.6 spend_cap / max_retries (per-run) + G2 require_rag_citation.
-- See docs/PLAN_GUARDRAILS_IMPLEMENTATION.md and docs/GUARDRAILS_RULES.md.
--
-- run_budget JSONB NULL = no per-run caps (defaults MaxToolIters=10 still apply in runtime).
-- Example: {"max_tokens_per_run":50000,"max_llm_calls":12,"max_tool_rounds":8}
-- require_rag_citation: when true, empty KnowledgeHits after a run forces a safe refusal.

ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS run_budget JSONB,
    ADD COLUMN IF NOT EXISTS require_rag_citation BOOLEAN NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.agents
    DROP COLUMN IF EXISTS require_rag_citation,
    DROP COLUMN IF EXISTS run_budget;
-- +goose StatementEnd
