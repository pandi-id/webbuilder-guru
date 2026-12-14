-- +goose Up
-- Sinkron berkala dengan registry: dulu domain tidak pernah dibandingkan
-- ulang dengan registry, jadi perpanjangan otomatis/penghapusan/hold di sisi
-- registry tidak pernah terlihat dan status selalu "active" selamanya.
ALTER TABLE registered_domains
    ADD COLUMN IF NOT EXISTS registry_statuses TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS last_synced_at    TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_registered_domains_sync
    ON registered_domains(last_synced_at NULLS FIRST)
    WHERE status IN ('active', 'expired');

-- +goose Down
DROP INDEX IF EXISTS idx_registered_domains_sync;
ALTER TABLE registered_domains
    DROP COLUMN IF EXISTS last_synced_at,
    DROP COLUMN IF EXISTS registry_statuses;
