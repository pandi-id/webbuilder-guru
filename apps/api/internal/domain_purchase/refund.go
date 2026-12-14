package domain_purchase

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/audit"
	"github.com/webbuilder/api/internal/auth"
	"github.com/webbuilder/api/internal/httpx"
)

var (
	// Disalin dari wallet_local lewat adapter supaya paket ini tidak import wallet.
	ErrRefundAlreadyDone = errors.New("refund sudah tercatat")
	ErrRefundNoDebit     = errors.New("tidak ada debit wallet untuk invoice ini")
)

// Refunder — pengembalian dana pembelian yang gagal. Diimplementasikan
// adapter (wallet_local + invoices) di main.go.
type Refunder interface {
	// RefundWallet — kredit balik debit wallet invoice ke pembayarnya.
	RefundWallet(ctx context.Context, invoiceID uuid.UUID, meta []byte) (amount int64, err error)
	MarkInvoiceRefunded(ctx context.Context, invoiceID uuid.UUID) error
}

func (h *Handler) SetRefunder(r Refunder) { h.refunder = r }

// ClaimForRefund — failed → cancelled secara atomik. Kondisi ini yang membuat
// refund dan retry saling eksklusif (lihat ResetForRetry). "cancelled" ikut
// diterima untuk melanjutkan refund yang terputus; pembatalan biasa terjadi
// sebelum bayar, jadi invoice-nya tidak pernah "paid" dan ditolak di handler.
func (r *Repo) ClaimForRefund(ctx context.Context, jobID, reason string) (bool, error) {
	ct, err := r.pool.Exec(ctx, `
		UPDATE domain_purchases SET status = $2, reason = $3, updated_at = now()
		 WHERE registrar_job_id = $1 AND status IN ($4, $2)`,
		jobID, StatusCancelled, reason, StatusFailed)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}

// ResetForRetry — status → pending_provisioning kecuali sudah terminal.
// Bersyarat supaya retry yang berbarengan dengan refund admin tidak
// menghidupkan lagi pembelian yang dananya sudah dikembalikan.
func (r *Repo) ResetForRetry(ctx context.Context, jobID string) (bool, error) {
	ct, err := r.pool.Exec(ctx, `
		UPDATE domain_purchases SET status = $2, reason = '', updated_at = now()
		 WHERE registrar_job_id = $1 AND status NOT IN ($3, $4, $5)`,
		jobID, StatusPendingProvisioning, StatusActive, StatusExpired, StatusCancelled)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}

type refundReq struct {
	Method string `json:"method"` // wallet | manual
	Note   string `json:"note"`
}

// AdminRefund — POST /api/v1/admin/registrar/purchases/:job_id/refund
//
// Hanya untuk pembelian gagal yang invoice-nya lunas. "wallet" mengkredit
// balik saldo (hanya invoice deposit_wallet); "manual" mencatat bahwa admin
// sudah mentransfer balik di luar sistem (gateway/bank) — wajib catatan.
func (h *Handler) AdminRefund(c *fiber.Ctx) error {
	if h.invoicesSvc == nil || h.refunder == nil {
		return httpx.Err(c, fiber.StatusServiceUnavailable, "refund_not_ready", "Fitur refund belum aktif.")
	}
	cl := auth.ClaimsFrom(c)
	if cl == nil {
		return httpx.Unauthorized(c, "no claims")
	}
	var req refundReq
	if err := c.BodyParser(&req); err != nil {
		return httpx.BadRequest(c, "body tidak valid")
	}
	req.Note = strings.TrimSpace(req.Note)
	if len(req.Note) > 500 {
		return httpx.BadRequest(c, "Catatan maksimal 500 karakter.")
	}
	switch req.Method {
	case "wallet":
	case "manual":
		if len(req.Note) < 5 {
			return httpx.BadRequest(c, "Refund manual wajib disertai catatan (mis. nomor referensi transfer).")
		}
	default:
		return httpx.BadRequest(c, "method harus wallet atau manual")
	}

	jobID := strings.TrimSpace(c.Params("job_id"))
	job, err := h.repo.GetByJobIDAny(c.Context(), jobID)
	if err != nil || job == nil {
		return httpx.NotFound(c, "pembelian tidak ditemukan")
	}
	if job.Status != StatusFailed && job.Status != StatusCancelled {
		return httpx.Err(c, fiber.StatusConflict, "not_refundable",
			"Hanya pembelian berstatus gagal yang bisa di-refund (status sekarang: "+job.Status+").")
	}
	invoiceID, err := uuid.Parse(jobID)
	if err != nil {
		return httpx.BadRequest(c, "job_id tidak valid")
	}
	inv, err := h.invoicesSvc.GetInvoiceForCallback(c.Context(), invoiceID)
	if err != nil || inv == nil {
		return httpx.NotFound(c, "invoice tidak ditemukan")
	}
	switch inv.Status {
	case "paid":
	case "refund":
		return httpx.Err(c, fiber.StatusConflict, "already_refunded", "Pembelian ini sudah di-refund.")
	default:
		return httpx.Err(c, fiber.StatusConflict, "not_paid",
			"Invoice belum lunas (status: "+string(inv.Status)+"), tidak ada dana untuk dikembalikan.")
	}
	if req.Method == "wallet" && inv.PaymentMethod != "deposit_wallet" {
		return httpx.BadRequest(c, "Invoice ini dibayar lewat "+inv.PaymentMethod+
			", bukan saldo wallet. Kembalikan dana lewat gateway/bank lalu catat sebagai refund manual.")
	}

	reason := "Dana dikembalikan ke saldo wallet."
	if req.Method == "manual" {
		reason = "Dana dikembalikan oleh admin: " + req.Note
	}
	ok, err := h.repo.ClaimForRefund(c.Context(), jobID, reason)
	if err != nil {
		return httpx.Internal(c, "gagal mengubah status pembelian")
	}
	if !ok {
		return httpx.Err(c, fiber.StatusConflict, "status_changed",
			"Status pembelian berubah (mungkin sedang dicoba ulang). Muat ulang halaman.")
	}

	var amount int64
	if req.Method == "wallet" {
		meta, _ := json.Marshal(map[string]any{
			"admin_id": cl.UserID.String(), "job_id": jobID, "domain": job.Domain, "note": req.Note,
		})
		amount, err = h.refunder.RefundWallet(c.Context(), invoiceID, meta)
		switch {
		case errors.Is(err, ErrRefundAlreadyDone):
			// Refund sebelumnya terputus setelah kredit; lanjut tandai invoice.
		case errors.Is(err, ErrRefundNoDebit):
			return httpx.Err(c, fiber.StatusConflict, "no_wallet_debit",
				"Tidak ditemukan potongan saldo untuk invoice ini. Gunakan refund manual.")
		case err != nil:
			slog.Error("refund: kredit wallet gagal", "job_id", jobID, "error", err)
			return httpx.Internal(c, "Kredit saldo gagal. Coba lagi — refund aman diulang.")
		}
	} else {
		amount = inv.Total
	}
	if err := h.refunder.MarkInvoiceRefunded(c.Context(), invoiceID); err != nil {
		slog.Error("refund: tandai invoice gagal", "job_id", jobID, "error", err)
		return httpx.Internal(c, "Dana sudah dikembalikan tapi status invoice gagal diubah. Ulangi refund.")
	}

	h.logAudit(c.Context(), cl.UserID, audit.EventDomainRefunded, "job", jobID, map[string]any{
		"method": req.Method, "amount": amount, "domain": job.Domain,
		"invoice_id": invoiceID.String(), "note": req.Note,
	})
	fresh, _ := h.repo.GetByJobIDAny(c.Context(), jobID)
	if fresh == nil {
		fresh = job
	}
	return httpx.OK(c, fiber.Map{"purchase": toResp(fresh), "method": req.Method, "amount": amount})
}
