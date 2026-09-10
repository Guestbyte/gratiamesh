-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.eval_prompt_accept_history
    ADD COLUMN IF NOT EXISTS hard_gate_override BOOLEAN NOT NULL DEFAULT false;

COMMENT ON COLUMN gratia.eval_prompt_accept_history.hard_gate_override IS
    'True when Accept proceeded with force despite eval hard gate warning.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.eval_prompt_accept_history
    DROP COLUMN IF EXISTS hard_gate_override;
-- +goose StatementEnd
