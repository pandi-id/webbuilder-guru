-- +goose Up
-- Header Idempotency-Key di POST /domains/purchase dan /renew selama ini
-- diwajibkan tapi tidak dipakai: klik ganda membuat dua invoice / memotong
-- saldo dua kali. Jawaban sukses pertama disimpan di sini dan diulang.
CREATE TABLE IF NOT EXISTS request_idempotency (
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scope       TEXT NOT NULL,          -- domain_purchase | domain_renew
    key         TEXT NOT NULL,
    status_code INT,                    -- NULL = masih diproses
    response    BYTEA,                  -- body jawaban pertama
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, scope, key)
);

CREATE INDEX IF NOT EXISTS idx_request_idempotency_created
    ON request_idempotency(created_at);

-- +goose Down
DROP TABLE IF EXISTS request_idempotency;
