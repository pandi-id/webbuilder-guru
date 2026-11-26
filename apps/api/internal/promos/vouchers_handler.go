package promos

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/httpx"
)

var voucherStatuses = map[string]bool{
	VoucherAvailable: true, VoucherReserved: true, VoucherPending: true, VoucherUsed: true,
}

// voucherCampaign — load promo :id dan pastikan memang kampanye voucher.
func (h *Handler) voucherCampaign(c *fiber.Ctx) (*Promo, error) {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return nil, httpx.BadRequest(c, "id tidak valid")
	}
	p, err := h.repo.GetByID(c.Context(), id)
	if errors.Is(err, ErrNotFound) {
		return nil, httpx.NotFound(c, "promo tidak ditemukan")
	}
	if err != nil {
		return nil, httpx.Internal(c, err.Error())
	}
	if !p.IsVoucher {
		return nil, httpx.BadRequest(c, ErrNotVoucher.Error())
	}
	return p, nil
}

// AdminGenerateVouchers — POST /api/v1/admin/promos/:id/vouchers
// Body { count } untuk kode bebas, atau { emails: [...] } untuk satu kode per email.
func (h *Handler) AdminGenerateVouchers(c *fiber.Ctx) error {
	p, err := h.voucherCampaign(c)
	if p == nil {
		return err
	}
	var req struct {
		Count  int      `json:"count"`
		Emails []string `json:"emails"`
	}
	if err := c.BodyParser(&req); err != nil {
		return httpx.BadRequest(c, "invalid json")
	}
	if len(req.Emails) > 0 {
		emails, msg := normalizeEmails(req.Emails, false)
		if msg != "" {
			return httpx.BadRequest(c, msg)
		}
		n, skipped, err := h.repo.GenerateVouchersForEmails(c.Context(), p.ID, p.Code, emails)
		if err != nil {
			return httpx.BadRequest(c, err.Error())
		}
		if skipped == nil {
			skipped = []string{}
		}
		return httpx.Created(c, fiber.Map{"created": n, "skipped": skipped, "total": p.VoucherCount + n})
	}
	n, err := h.repo.GenerateVouchers(c.Context(), p.ID, p.Code, req.Count)
	if err != nil {
		return httpx.BadRequest(c, err.Error())
	}
	return httpx.Created(c, fiber.Map{"created": n, "skipped": []string{}, "total": p.VoucherCount + n})
}

// AdminVoucherSummary — GET /api/v1/admin/promos/:id/vouchers/summary
func (h *Handler) AdminVoucherSummary(c *fiber.Ctx) error {
	p, err := h.voucherCampaign(c)
	if p == nil {
		return err
	}
	s, err := h.repo.VoucherSummary(c.Context(), p.ID)
	if err != nil {
		return httpx.Internal(c, err.Error())
	}
	return httpx.OK(c, s)
}

// AdminListVouchers — GET /api/v1/admin/promos/:id/vouchers?page=&page_size=&q=&status=
func (h *Handler) AdminListVouchers(c *fiber.Ctx) error {
	p, err := h.voucherCampaign(c)
	if p == nil {
		return err
	}
	pg := httpx.ParsePagination(c)
	status := c.Query("status")
	if status != "" && !voucherStatuses[status] {
		return httpx.BadRequest(c, "status harus available|reserved|pending|used")
	}
	items, total, err := h.repo.ListVouchers(c.Context(), p.ID,
		VoucherFilter{Status: status, Like: pg.LikePattern()}, pg.PageSize, pg.Offset())
	if err != nil {
		return httpx.Internal(c, err.Error())
	}
	return httpx.OK(c, httpx.MakePaginated(items, pg, total))
}

var voucherStatusLabel = map[string]string{
	VoucherAvailable: "Tersedia",
	VoucherReserved:  "Sedang checkout",
	VoucherPending:   "Menunggu pembayaran",
	VoucherUsed:      "Terpakai",
}

// AdminExportVouchers — GET /api/v1/admin/promos/:id/vouchers/export
// Seluruh kode dalam satu CSV (maks 50.000 baris ≈ 5 MB) untuk dibagikan.
func (h *Handler) AdminExportVouchers(c *fiber.Ctx) error {
	p, err := h.voucherCampaign(c)
	if p == nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // BOM supaya Excel membaca UTF-8
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"kode", "untuk_email", "status", "email_pemakai", "domain", "invoice", "dipakai_pada"})
	err = h.repo.EachVoucher(c.Context(), p.ID, func(v VoucherRow) error {
		usedAt := ""
		if v.UsedAt != nil {
			usedAt = v.UsedAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02 15:04")
		}
		return w.Write([]string{v.Code, csvSafe(v.Email), voucherStatusLabel[v.Status],
			csvSafe(v.UserEmail), csvSafe(v.Domain), v.InvoiceNumber, usedAt})
	})
	if err != nil {
		return httpx.Internal(c, err.Error())
	}
	w.Flush()
	c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
	c.Set(fiber.HeaderContentDisposition,
		fmt.Sprintf(`attachment; filename="voucher-%s.csv"`, strings.ToLower(p.Code)))
	return c.Send(buf.Bytes())
}

// csvSafe — cegah formula injection saat CSV dibuka di spreadsheet.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
