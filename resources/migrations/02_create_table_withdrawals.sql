-- +goose Up
-- +goose StatementBegin
DO
$$
    BEGIN
        IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'withdrawal_status') THEN
            CREATE TYPE WITHDRAWAL_STATUS AS ENUM ('pending', 'confirmed', 'failed');
        END IF;
    END
$$;

CREATE TABLE IF NOT EXISTS withdrawals (
    id              UUID                              PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID                     NOT NULL,
    amount          BIGINT                   NOT NULL,
    currency        VARCHAR(10)              NOT NULL,
    destination     TEXT                     NOT NULL,
    idempotency_key VARCHAR(255)             NOT NULL,
    payload_hash    VARCHAR(64)              NOT NULL,
    status          WITHDRAWAL_STATUS        NOT NULL             DEFAULT 'pending',
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL             DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL             DEFAULT NOW(),
    CONSTRAINT fk_withdrawals_user_id FOREIGN KEY (user_id) REFERENCES users(id),
    UNIQUE(idempotency_key)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS withdrawals;
-- +goose StatementEnd