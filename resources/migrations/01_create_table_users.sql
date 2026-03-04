-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS users (
    id         UUID                              PRIMARY KEY DEFAULT gen_random_uuid(),
    balance    BIGINT                   NOT NULL             DEFAULT 0,
    currency   VARCHAR(10)              NOT NULL             DEFAULT 'USDT',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL             DEFAULT NOW()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS users;
-- +goose StatementEnd