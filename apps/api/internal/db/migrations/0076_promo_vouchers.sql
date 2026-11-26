-- +goose Up
-- Voucher: kode unik sekali pakai, dikelompokkan per kampanye promo_codes
-- (is_voucher = true). Status "terpakai" diturunkan dari invoice aktif yang
-- metadata.promo_code-nya sama; claimed_* hanya reservasi singkat selama
-- invoice dibuat, supaya dua checkout bersamaan tidak memakai kode yang sama.
ALTER TABLE promo_codes ADD COLUMN IF NOT EXISTS is_voucher BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS promo_vouchers (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    promo_id   UUID NOT NULL REFERENCES promo_codes(id) ON DELETE CASCADE,
    code       TEXT NOT NULL UNIQUE,
    claimed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    claimed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_promo_vouchers_promo
    ON promo_vouchers(promo_id, code);

-- Lookup "kode ini sudah dipakai invoice mana" per voucher.
CREATE INDEX IF NOT EXISTS idx_invoices_promo_code
    ON invoices ((UPPER(TRIM(metadata->>'promo_code'))));

-- +goose Down
DROP INDEX IF EXISTS idx_invoices_promo_code;
DROP TABLE IF EXISTS promo_vouchers;
ALTER TABLE promo_codes DROP COLUMN IF EXISTS is_voucher;
