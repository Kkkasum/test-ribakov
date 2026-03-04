-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS ledger_entries (
    id            UUID           PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID           NOT NULL REFERENCES users(id),
    withdrawal_id UUID           REFERENCES withdrawals(id),
    amount        BIGINT         NOT NULL,
    created_at    TIMESTAMP WITH TIME ZONE    NOT NULL DEFAULT NOW()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS ledger_entries;
-- +goose StatementEnd