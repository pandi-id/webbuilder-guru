-- +goose Up
-- domain_purchases.expires_at tidak pernah terisi lewat alur beli/renew
-- (UpdateStatus no-op saat status sudah active), sehingga notifier dan banner
-- "akan expire" tidak pernah jalan. Salin dari registered_domains untuk baris
-- aktif milik pemilik domain saat ini — sama dengan Repo.SyncPurchaseExpiry.
UPDATE domain_purchases dp
   SET expires_at = rd.expires_at,
       updated_at = now()
  FROM registered_domains rd
 WHERE dp.domain = rd.name
   AND dp.status = 'active'
   AND rd.expires_at IS NOT NULL
   AND (dp.user_id = rd.user_id OR dp.user_id = rd.purchased_by)
   AND dp.expires_at IS DISTINCT FROM rd.expires_at;

-- +goose Down
-- Data-only; nilai lama (NULL/basi) memang salah, tidak dikembalikan.
SELECT 1;
