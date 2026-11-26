// handler.go — endpoint promo:
//   Admin:
//     GET    /api/v1/admin/promos           — list all
//     POST   /api/v1/admin/promos           — create
//     GET    /api/v1/admin/promos/:id       — detail
//     PATCH  /api/v1/admin/promos/:id       — update
//     DELETE /api/v1/admin/promos/:id       — delete
//     POST   /api/v1/admin/promos/:id/vouchers          — tambah kode voucher
//     GET    /api/v1/admin/promos/:id/vouchers          — daftar kode (paginated)
//     GET    /api/v1/admin/promos/:id/vouchers/summary  — ringkasan status
//     GET    /api/v1/admin/promos/:id/vouchers/export   — CSV semua kode
//   User:
//     POST   /api/v1/promos/validate        — validate code (dipakai wizard preview)

package promos

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/auth"
	"github.com/webbuilder/api/internal/httpx"
)

type Handler struct {
	repo *Repo
	svc  *Service
}

func NewHandler(r *Repo, s *Service) *Handler { return &Handler{repo: r, svc: s} }

// --- Admin endpoints ---

func (h *Handler) AdminList(c *fiber.Ctx) error {
	items, err := h.repo.ListAdmin(c.Context())
	if err != nil {
		return httpx.Internal(c, err.Error())
	}
	return httpx.OK(c, items)
}

func (h *Handler) AdminGet(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return httpx.BadRequest(c, "id tidak valid")
	}
	p, err := h.repo.GetByID(c.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound(c, "promo tidak ditemukan")
		}
		return httpx.Internal(c, err.Error())
	}
	return httpx.OK(c, p)
}

type promoWriteReq struct {
	Code            string     `json:"code"`
	Description     string     `json:"description"`
	DiscountType    string     `json:"discount_type"`
	DiscountValue   int64      `json:"discount_value"`
	AppliesTo       string     `json:"applies_to"`
	AllowedTLDs     []string   `json:"allowed_tlds"`
	MinSubtotal     int64      `json:"min_subtotal"`
	MaxDiscount     int64      `json:"max_discount"`
	ValidFrom       *time.Time `json:"valid_from,omitempty"`
	ValidUntil      *time.Time `json:"valid_until,omitempty"`
	MaxUses         *int       `json:"max_uses,omitempty"`
	MaxUsesPerUser  int        `json:"max_uses_per_user"`
	Active          bool       `json:"active"`
	// Hanya saat create: kampanye voucher + jumlah kode awal.
	IsVoucher    bool `json:"is_voucher"`
	VoucherCount int  `json:"voucher_count"`
	// Email lengkap atau "@domain"; kosong = siapa saja.
	AllowedEmails []string `json:"allowed_emails"`
}

var (
	emailRe       = regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}$`)
	emailDomainRe = regexp.MustCompile(`^@[a-z0-9.\-]+\.[a-z]{2,}$`)
)

// normalizeEmails — lowercase, buang kosong/dobel, tolak format salah.
// allowDomain=true menerima entri "@domain" (daftar kampanye), false hanya
// email utuh (kode per email). Return pesan error user-facing kalau ada yang salah.
func normalizeEmails(in []string, allowDomain bool) ([]string, string) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	var bad []string
	for _, raw := range in {
		e := strings.ToLower(strings.TrimSpace(raw))
		if e == "" || seen[e] {
			continue
		}
		seen[e] = true
		if emailRe.MatchString(e) || (allowDomain && emailDomainRe.MatchString(e)) {
			out = append(out, e)
		} else {
			bad = append(bad, raw)
		}
	}
	if len(bad) > 0 {
		if len(bad) > 5 {
			bad = append(bad[:5], fmt.Sprintf("dan %d lainnya", len(bad)-5))
		}
		return nil, "format email tidak valid: " + strings.Join(bad, ", ")
	}
	if len(out) > MaxVouchersPerBatch {
		return nil, fmt.Sprintf("maksimal %d email", MaxVouchersPerBatch)
	}
	return out, ""
}

// voucherPrefixRe — kode kampanye voucher jadi prefix "PREFIX-XXXX-XXXX",
// jadi dibatasi huruf/angka supaya kode yang dibagikan tetap rapi.
var voucherPrefixRe = regexp.MustCompile(`^[A-Z0-9]{2,16}$`)

func (r promoWriteReq) validate() (string, bool) {
	code := strings.ToUpper(strings.TrimSpace(r.Code))
	if code == "" {
		return "code wajib", false
	}
	if r.IsVoucher && !voucherPrefixRe.MatchString(code) {
		return "kode kampanye voucher hanya huruf/angka, 2–16 karakter (jadi awalan kode voucher)", false
	}
	if r.VoucherCount < 0 || r.VoucherCount > MaxVouchersPerBatch {
		return "jumlah kode voucher 0–5000 per sekali buat", false
	}
	if r.DiscountType != DiscountPercent && r.DiscountType != DiscountFixed {
		return "discount_type harus 'percent' atau 'fixed'", false
	}
	if r.DiscountValue <= 0 {
		return "discount_value wajib > 0", false
	}
	if r.DiscountType == DiscountPercent && r.DiscountValue > 100 {
		return "discount_value untuk 'percent' harus 1-100", false
	}
	if r.AppliesTo != AppliesToRegister && r.AppliesTo != AppliesToRenew && r.AppliesTo != AppliesToBoth {
		return "applies_to harus 'register' | 'renew' | 'both'", false
	}
	if r.MaxUsesPerUser < 0 {
		return "max_uses_per_user tidak boleh negatif", false
	}
	if r.MaxUses != nil && *r.MaxUses < 1 {
		return "max_uses harus >= 1 kalau di-set", false
	}
	if r.ValidFrom != nil && r.ValidUntil != nil && r.ValidUntil.Before(*r.ValidFrom) {
		return "valid_until harus setelah valid_from", false
	}
	return "", true
}

func (h *Handler) AdminCreate(c *fiber.Ctx) error {
	var req promoWriteReq
	if err := c.BodyParser(&req); err != nil {
		return httpx.BadRequest(c, "invalid json")
	}
	if msg, ok := req.validate(); !ok {
		return httpx.BadRequest(c, msg)
	}
	// Default max_uses_per_user = 1 kalau tidak di-set explicit oleh admin.
	if req.MaxUsesPerUser == 0 {
		req.MaxUsesPerUser = 1
	}
	cl := auth.ClaimsFrom(c)
	var createdBy *uuid.UUID
	if cl != nil && cl.UserID != uuid.Nil {
		id := cl.UserID
		createdBy = &id
	}
	// Ensure allowed_tlds tidak nil (Postgres TEXT[] NOT NULL DEFAULT '{}')
	if req.AllowedTLDs == nil {
		req.AllowedTLDs = []string{}
	}
	allowed, msg := normalizeEmails(req.AllowedEmails, true)
	if msg != "" {
		return httpx.BadRequest(c, msg)
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if !req.IsVoucher {
		taken, err := h.repo.VoucherCodeExists(c.Context(), code)
		if err != nil {
			return httpx.Internal(c, err.Error())
		}
		if taken {
			return httpx.Err(c, fiber.StatusConflict, "code_taken", "Kode promo sudah dipakai sebagai kode voucher")
		}
	}
	p, err := h.repo.Create(c.Context(), CreateInput{
		Code:            strings.ToUpper(strings.TrimSpace(req.Code)),
		Description:     strings.TrimSpace(req.Description),
		DiscountType:    req.DiscountType,
		DiscountValue:   req.DiscountValue,
		AppliesTo:       req.AppliesTo,
		AllowedTLDs:     req.AllowedTLDs,
		MinSubtotal:     req.MinSubtotal,
		MaxDiscount:     req.MaxDiscount,
		ValidFrom:       req.ValidFrom,
		ValidUntil:      req.ValidUntil,
		MaxUses:         req.MaxUses,
		MaxUsesPerUser:  req.MaxUsesPerUser,
		CreatedBy:       createdBy,
		IsVoucher:       req.IsVoucher,
		AllowedEmails:   allowed,
	})
	if err != nil {
		if errors.Is(err, ErrCodeTaken) {
			return httpx.Err(c, fiber.StatusConflict, "code_taken", "Kode promo sudah dipakai")
		}
		return httpx.Internal(c, err.Error())
	}
	if req.IsVoucher && req.VoucherCount > 0 {
		if _, err := h.repo.GenerateVouchers(c.Context(), p.ID, p.Code, req.VoucherCount); err != nil {
			return httpx.Err(c, fiber.StatusInternalServerError, "voucher_generate_failed",
				"Kampanye dibuat, tetapi pembuatan kode gagal: "+err.Error()+". Tambahkan kode dari halaman detail.")
		}
		p.VoucherCount = req.VoucherCount
	}
	return httpx.Created(c, p)
}

func (h *Handler) AdminUpdate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return httpx.BadRequest(c, "id tidak valid")
	}
	var req promoWriteReq
	if err := c.BodyParser(&req); err != nil {
		return httpx.BadRequest(c, "invalid json")
	}
	if msg, ok := req.validate(); !ok {
		return httpx.BadRequest(c, msg)
	}
	if req.MaxUsesPerUser == 0 {
		req.MaxUsesPerUser = 1
	}
	if req.AllowedTLDs == nil {
		req.AllowedTLDs = []string{}
	}
	allowed, msg := normalizeEmails(req.AllowedEmails, true)
	if msg != "" {
		return httpx.BadRequest(c, msg)
	}
	p, err := h.repo.Update(c.Context(), id, UpdateInput{
		Description:     strings.TrimSpace(req.Description),
		DiscountType:    req.DiscountType,
		DiscountValue:   req.DiscountValue,
		AppliesTo:       req.AppliesTo,
		AllowedTLDs:     req.AllowedTLDs,
		MinSubtotal:     req.MinSubtotal,
		MaxDiscount:     req.MaxDiscount,
		ValidFrom:       req.ValidFrom,
		ValidUntil:      req.ValidUntil,
		MaxUses:         req.MaxUses,
		MaxUsesPerUser:  req.MaxUsesPerUser,
		Active:          req.Active,
		AllowedEmails:   allowed,
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound(c, "promo tidak ditemukan")
		}
		return httpx.Internal(c, err.Error())
	}
	return httpx.OK(c, p)
}

// AdminListRedemptions — GET /api/v1/admin/promos/:id/redemptions
// History pemakaian promo (user + invoice + discount + timestamp).
func (h *Handler) AdminListRedemptions(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return httpx.BadRequest(c, "id tidak valid")
	}
	items, err := h.repo.ListRedemptionsByPromo(c.Context(), id, 200)
	if err != nil {
		return httpx.Internal(c, err.Error())
	}
	return httpx.OK(c, items)
}

func (h *Handler) AdminDelete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return httpx.BadRequest(c, "id tidak valid")
	}
	if err := h.repo.Delete(c.Context(), id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return httpx.NotFound(c, "promo tidak ditemukan")
		}
		return httpx.Internal(c, err.Error())
	}
	return httpx.OK(c, fiber.Map{"id": id.String(), "deleted": true})
}

// --- User endpoints ---

// validateReq — payload dari wizard untuk cek promo sebelum checkout.
type validateReq struct {
	Code     string `json:"code"`
	TLD      string `json:"tld"`
	Kind     string `json:"kind"`     // "register" | "renew"
	Subtotal int64  `json:"subtotal"` // years × unit_price
}

// Validate — POST /api/v1/promos/validate. Dipakai wizard untuk preview
// discount sebelum submit purchase. Idempotent (tidak insert redemption).
func (h *Handler) Validate(c *fiber.Ctx) error {
	uid := auth.UserIDFrom(c)
	if uid == uuid.Nil {
		return httpx.Unauthorized(c, "unauthenticated")
	}
	var req validateReq
	if err := c.BodyParser(&req); err != nil {
		return httpx.BadRequest(c, "invalid json")
	}
	if req.Kind == "" {
		req.Kind = AppliesToRegister
	}
	res, err := h.svc.Validate(c.Context(), ValidateInput{
		Code:     req.Code,
		UserID:   uid,
		TLD:      req.TLD,
		Kind:     req.Kind,
		Subtotal: req.Subtotal,
	})
	if err != nil {
		return httpx.Err(c, fiber.StatusBadRequest, "promo_invalid", err.Error())
	}
	code := res.Promo.Code
	if res.Voucher != nil {
		code = res.Voucher.Code
	}
	return httpx.OK(c, fiber.Map{
		"code":        code,
		"description": res.Promo.Description,
		"discount":    res.Discount,
		"is_voucher":  res.Voucher != nil,
	})
}
