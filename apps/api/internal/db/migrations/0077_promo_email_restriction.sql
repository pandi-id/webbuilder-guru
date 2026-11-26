-- +goose Up
-- Pembatasan email untuk promo/voucher:
--   promo_codes.allowed_emails — email lengkap atau domain ("@upi.edu");
--     kosong = siapa saja. Berlaku untuk kode yang tidak diikat ke email.
--   promo_vouchers.email — kode diikat ke satu email; hanya akun itu yang
--     boleh memakai. Satu email maksimal satu kode per kampanye.
ALTER TABLE promo_codes ADD COLUMN IF NOT EXISTS allowed_emails TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE promo_vouchers ADD COLUMN IF NOT EXISTS email TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS uq_promo_vouchers_promo_email
    ON promo_vouchers(promo_id, email) WHERE email IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS uq_promo_vouchers_promo_email;
ALTER TABLE promo_vouchers DROP COLUMN IF EXISTS email;
ALTER TABLE promo_codes DROP COLUMN IF EXISTS allowed_emails;
