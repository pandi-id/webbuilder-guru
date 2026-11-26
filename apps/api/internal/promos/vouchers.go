// vouchers.go — kode voucher unik sekali pakai milik kampanye promo
// (promo_codes.is_voucher). Satu kode = satu invoice aktif.
//
// "Terpakai" tidak disimpan sebagai kolom: diturunkan dari invoice yang
// metadata.promo_code-nya sama dan statusnya bukan expired/cancelled/refund.
// Jadi checkout yang ditinggal otomatis membebaskan kodenya lagi, tanpa job
// pembersih. claimed_at hanya menutup jeda antara cek dan invoice tercipta.

package promos

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrVoucherUsed = errors.New("kode voucher sudah dipakai")
	ErrNotVoucher  = errors.New("promo ini bukan kampanye voucher")
)

// reservedRecently — reservasi checkout masih berlaku. 15 menit cukup untuk
// membuat invoice; kalau proses mati di tengah, kode bebas lagi setelahnya.
const reservedRecently = `v.claimed_at > now() - interval '15 minutes'`

const (
	MaxVouchersPerBatch    = 5000
	MaxVouchersPerCampaign = 50000
)

// Tanpa 0/O/1/I/L supaya kode yang dibacakan atau diketik ulang tidak salah.
const voucherAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// activeVoucherInvoice — invoice yang sedang/sudah memakai kode voucher v.
const activeVoucherInvoice = `
	SELECT 1 FROM invoices i
	 WHERE UPPER(TRIM(i.metadata->>'promo_code')) = v.code
	   AND i.status NOT IN ` + inactiveInvoiceStatuses

type Voucher struct {
	ID      uuid.UUID
	PromoID uuid.UUID
	Code    string
	// Email — kode khusus untuk akun ini ("" = siapa saja yang lolos aturan kampanye).
	Email string
	// Available — belum dipakai invoice aktif dan tidak sedang direservasi.
	Available bool
}

// GetVoucherByCode — ErrNotFound kalau kode bukan voucher.
func (r *Repo) GetVoucherByCode(ctx context.Context, code string) (*Voucher, error) {
	var v Voucher
	err := r.pool.QueryRow(ctx, `
		SELECT v.id, v.promo_id, v.code, COALESCE(v.email, ''),
		       NOT (COALESCE(`+reservedRecently+`, false)
		            OR EXISTS (`+activeVoucherInvoice+`))
		  FROM promo_vouchers v
		 WHERE v.code = UPPER($1)`,
		code,
	).Scan(&v.ID, &v.PromoID, &v.Code, &v.Email, &v.Available)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ReserveVoucher — klaim atomik. Dua checkout bersamaan: yang kedua menunggu
// row lock, lalu kondisi WHERE dievaluasi ulang dan gagal (ErrVoucherUsed).
func (r *Repo) ReserveVoucher(ctx context.Context, voucherID, userID uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `
		UPDATE promo_vouchers v
		   SET claimed_by = $2, claimed_at = now()
		 WHERE v.id = $1
		   AND NOT COALESCE(`+reservedRecently+`, false)
		   AND NOT EXISTS (`+activeVoucherInvoice+`)`,
		voucherID, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrVoucherUsed
	}
	return nil
}

// ReleaseVoucher — batalkan reservasi kalau invoice gagal dibuat.
func (r *Repo) ReleaseVoucher(ctx context.Context, voucherID uuid.UUID) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE promo_vouchers SET claimed_by = NULL, claimed_at = NULL WHERE id = $1`, voucherID)
	return err
}

// VoucherCodeExists — cegah kode promo biasa bertabrakan dengan kode voucher
// (lookup checkout mendahulukan voucher).
func (r *Repo) VoucherCodeExists(ctx context.Context, code string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM promo_vouchers WHERE code = UPPER($1))`, code).Scan(&ok)
	return ok, err
}

// GenerateVouchers — buat `count` kode baru berformat PREFIX-XXXX-XXXX.
// Tabrakan (sangat jarang) dilewati ON CONFLICT lalu diulang.
func (r *Repo) GenerateVouchers(ctx context.Context, promoID uuid.UUID, prefix string, count int) (int, error) {
	if count < 1 || count > MaxVouchersPerBatch {
		return 0, fmt.Errorf("jumlah kode harus 1–%d per sekali buat", MaxVouchersPerBatch)
	}
	var existing int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM promo_vouchers WHERE promo_id = $1`, promoID).Scan(&existing); err != nil {
		return 0, err
	}
	if existing+count > MaxVouchersPerCampaign {
		return 0, fmt.Errorf("maksimal %d kode per kampanye (sudah ada %d)", MaxVouchersPerCampaign, existing)
	}

	created := 0
	for attempt := 0; created < count && attempt < 5; attempt++ {
		codes := make([]string, 0, count-created)
		for i := created; i < count; i++ {
			c, err := newVoucherCode(prefix)
			if err != nil {
				return created, err
			}
			codes = append(codes, c)
		}
		ct, err := r.pool.Exec(ctx, `
			INSERT INTO promo_vouchers (promo_id, code)
			SELECT $1, c FROM unnest($2::text[]) AS c
			ON CONFLICT (code) DO NOTHING`, promoID, codes)
		if err != nil {
			return created, err
		}
		created += int(ct.RowsAffected())
	}
	if created < count {
		return created, fmt.Errorf("hanya %d dari %d kode berhasil dibuat", created, count)
	}
	return created, nil
}

// GenerateVouchersForEmails — satu kode per email (sudah lowercase + unik).
// Email yang sudah punya kode di kampanye ini dilewati dan dikembalikan di
// skipped, supaya admin bisa mengunggah ulang daftar yang sama tanpa dobel.
func (r *Repo) GenerateVouchersForEmails(ctx context.Context, promoID uuid.UUID, prefix string, emails []string) (int, []string, error) {
	if len(emails) < 1 || len(emails) > MaxVouchersPerBatch {
		return 0, nil, fmt.Errorf("jumlah email harus 1–%d per sekali buat", MaxVouchersPerBatch)
	}
	var existing int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM promo_vouchers WHERE promo_id = $1`, promoID).Scan(&existing); err != nil {
		return 0, nil, err
	}
	if existing+len(emails) > MaxVouchersPerCampaign {
		return 0, nil, fmt.Errorf("maksimal %d kode per kampanye (sudah ada %d)", MaxVouchersPerCampaign, existing)
	}

	todo := emails
	var skipped []string
	created := 0
	for attempt := 0; len(todo) > 0 && attempt < 5; attempt++ {
		have, err := r.emailsWithVoucher(ctx, promoID, todo)
		if err != nil {
			return created, skipped, err
		}
		next := todo[:0:0]
		for _, e := range todo {
			if have[e] {
				skipped = append(skipped, e)
			} else {
				next = append(next, e)
			}
		}
		todo = next
		if len(todo) == 0 {
			break
		}
		codes := make([]string, len(todo))
		for i := range todo {
			if codes[i], err = newVoucherCode(prefix); err != nil {
				return created, skipped, err
			}
		}
		// Tabrakan kode (sangat jarang) dilewati lalu diulang di iterasi berikut.
		inserted, err := r.insertEmailVouchers(ctx, promoID, codes, todo)
		if err != nil {
			return created, skipped, err
		}
		created += len(inserted)
		remaining := todo[:0:0]
		for _, e := range todo {
			if !inserted[e] {
				remaining = append(remaining, e)
			}
		}
		todo = remaining
	}
	if len(todo) > 0 {
		return created, skipped, fmt.Errorf("hanya %d kode berhasil dibuat; ulangi untuk sisanya", created)
	}
	return created, skipped, nil
}

func (r *Repo) insertEmailVouchers(ctx context.Context, promoID uuid.UUID, codes, emails []string) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `
		INSERT INTO promo_vouchers (promo_id, code, email)
		SELECT $1, c, e FROM unnest($2::text[], $3::text[]) AS t(c, e)
		ON CONFLICT DO NOTHING
		RETURNING email`, promoID, codes, emails)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	inserted := map[string]bool{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		inserted[e] = true
	}
	return inserted, rows.Err()
}

func (r *Repo) emailsWithVoucher(ctx context.Context, promoID uuid.UUID, emails []string) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT email FROM promo_vouchers WHERE promo_id = $1 AND email = ANY($2)`, promoID, emails)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		have[e] = true
	}
	return have, rows.Err()
}

func newVoucherCode(prefix string) (string, error) {
	var b strings.Builder
	b.WriteString(prefix)
	max := big.NewInt(int64(len(voucherAlphabet)))
	for i := 0; i < 8; i++ {
		if i%4 == 0 {
			b.WriteByte('-')
		}
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(voucherAlphabet[n.Int64()])
	}
	return b.String(), nil
}

// Status voucher untuk admin.
const (
	VoucherAvailable = "available" // belum dipakai
	VoucherReserved  = "reserved"  // sedang checkout (≤ 15 menit)
	VoucherPending   = "pending"   // invoice dibuat, belum dibayar
	VoucherUsed      = "used"      // invoice lunas
)

type VoucherRow struct {
	Code          string     `json:"code"`
	Email         string     `json:"email"` // khusus email ini; "" = siapa saja
	Status        string     `json:"status"`
	UserEmail     string     `json:"user_email"`
	Domain        string     `json:"domain"`
	InvoiceNumber string     `json:"invoice_number"`
	UsedAt        *time.Time `json:"used_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// voucherRowsCTE — status tiap voucher kampanye $1, dari invoice aktif terbaru.
const voucherRowsCTE = `
	WITH rows AS (
		SELECT v.code, v.created_at, COALESCE(v.email, '') AS email,
		       COALESCE(u.email, '') AS user_email,
		       COALESCE(inv.domain, '') AS domain,
		       COALESCE(inv.number, '') AS invoice_number,
		       inv.created_at AS used_at,
		       CASE
		           WHEN inv.status = 'paid' THEN 'used'
		           WHEN inv.status IS NOT NULL THEN 'pending'
		           WHEN COALESCE(` + reservedRecently + `, false) THEN 'reserved'
		           ELSE 'available'
		       END AS status
		  FROM promo_vouchers v
		  LEFT JOIN LATERAL (
		      SELECT i.number, i.status, i.created_at, i.user_id,
		             i.metadata->>'domain' AS domain
		        FROM invoices i
		       WHERE UPPER(TRIM(i.metadata->>'promo_code')) = v.code
		         AND i.status NOT IN ` + inactiveInvoiceStatuses + `
		       ORDER BY i.created_at DESC
		       LIMIT 1
		  ) inv ON true
		  LEFT JOIN users u ON u.id = inv.user_id
		 WHERE v.promo_id = $1
	)`

type VoucherSummary struct {
	Total     int `json:"total"`
	Used      int `json:"used"`
	Pending   int `json:"pending"`
	Reserved  int `json:"reserved"`
	Available int `json:"available"`
}

func (r *Repo) VoucherSummary(ctx context.Context, promoID uuid.UUID) (VoucherSummary, error) {
	var s VoucherSummary
	err := r.pool.QueryRow(ctx, voucherRowsCTE+`
		SELECT count(*),
		       count(*) FILTER (WHERE status = 'used'),
		       count(*) FILTER (WHERE status = 'pending'),
		       count(*) FILTER (WHERE status = 'reserved'),
		       count(*) FILTER (WHERE status = 'available')
		  FROM rows`, promoID,
	).Scan(&s.Total, &s.Used, &s.Pending, &s.Reserved, &s.Available)
	return s, err
}

// VoucherFilter — status "" = semua; like dari httpx.LikePattern (kode/email/domain).
type VoucherFilter struct {
	Status string
	Like   string
}

const voucherFilterSQL = `
	 WHERE ($2 = '' OR status = $2)
	   AND (LOWER(code) LIKE $3 OR email LIKE $3 OR LOWER(user_email) LIKE $3 OR LOWER(domain) LIKE $3)`

func (r *Repo) ListVouchers(ctx context.Context, promoID uuid.UUID, f VoucherFilter, limit, offset int) ([]VoucherRow, int, error) {
	args := []any{promoID, f.Status, f.Like}
	var total int
	if err := r.pool.QueryRow(ctx, voucherRowsCTE+`SELECT count(*) FROM rows`+voucherFilterSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, voucherRowsCTE+`
		SELECT code, email, status, user_email, domain, invoice_number, used_at, created_at
		  FROM rows`+voucherFilterSQL+`
		 ORDER BY (status = 'available'), used_at DESC NULLS LAST, code
		 LIMIT $4 OFFSET $5`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []VoucherRow{}
	for rows.Next() {
		var v VoucherRow
		if err := rows.Scan(&v.Code, &v.Email, &v.Status, &v.UserEmail, &v.Domain, &v.InvoiceNumber, &v.UsedAt, &v.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}

// EachVoucher — semua voucher kampanye (untuk ekspor CSV), urut kode.
func (r *Repo) EachVoucher(ctx context.Context, promoID uuid.UUID, fn func(VoucherRow) error) error {
	rows, err := r.pool.Query(ctx, voucherRowsCTE+`
		SELECT code, email, status, user_email, domain, invoice_number, used_at, created_at
		  FROM rows ORDER BY (email = ''), email, code`, promoID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v VoucherRow
		if err := rows.Scan(&v.Code, &v.Email, &v.Status, &v.UserEmail, &v.Domain, &v.InvoiceNumber, &v.UsedAt, &v.CreatedAt); err != nil {
			return err
		}
		if err := fn(v); err != nil {
			return err
		}
	}
	return rows.Err()
}
