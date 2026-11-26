// service.go — validate + apply promo. Business logic pinjaman dari repo,
// no direct DB access. Caller (invoices.Service) pass ini via interface untuk
// hindari import cycle.

package promos

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInactive       = errors.New("promo tidak aktif")
	ErrNotYetValid    = errors.New("promo belum berlaku")
	ErrExpired        = errors.New("promo sudah expired")
	ErrMaxUses        = errors.New("promo sudah mencapai batas pemakaian")
	ErrUserMaxUses    = errors.New("Anda sudah pernah pakai promo ini")
	ErrKindMismatch   = errors.New("promo tidak berlaku untuk operasi ini")
	ErrTLDMismatch    = errors.New("promo tidak berlaku untuk TLD ini")
	ErrMinSubtotal    = errors.New("total invoice kurang dari minimum promo")
	ErrInvalidCode    = errors.New("kode promo tidak dikenal")

	ErrVoucherOtherEmail = errors.New("kode voucher ini terdaftar untuk email lain")
	ErrEmailNotAllowed   = errors.New("kode ini khusus untuk email yang terdaftar di program")
	ErrEmailNotVerified  = errors.New("verifikasi email akun Anda dulu untuk memakai kode ini (cek kotak masuk, atau masuk dengan Google/e.id)")
)

// Service wraps repo + provides validate/apply logic.
type Service struct {
	repo *Repo
}

func NewService(r *Repo) *Service { return &Service{repo: r} }

// ValidateInput — konteks untuk validasi.
type ValidateInput struct {
	Code     string
	UserID   uuid.UUID
	TLD      string
	Kind     string // "register" | "renew"
	Subtotal int64  // IDR minor unit
}

// ValidateResult — hasil validasi + hitung diskon.
type ValidateResult struct {
	Promo    *Promo
	Discount int64 // IDR minor unit, sudah di-clamp ke max_discount + subtotal
	// Voucher — terisi kalau kode yang dimasukkan adalah kode voucher unik.
	Voucher *Voucher
}

// Validate — check semua constraint promo. Return ValidateResult kalau lolos,
// error yang di-map ke Err* kalau tidak.
func (s *Service) Validate(ctx context.Context, in ValidateInput) (*ValidateResult, error) {
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if code == "" {
		return nil, ErrInvalidCode
	}
	// Voucher dicek lebih dulu: kodenya unik per orang, sedangkan kode
	// kampanye voucher sendiri tidak boleh dipakai langsung.
	var voucher *Voucher
	var p *Promo
	v, err := s.repo.GetVoucherByCode(ctx, code)
	switch {
	case err == nil:
		if !v.Available {
			return nil, ErrVoucherUsed
		}
		voucher = v
		if p, err = s.repo.GetByID(ctx, v.PromoID); err != nil {
			return nil, err
		}
	case errors.Is(err, ErrNotFound):
		p, err = s.repo.GetByCode(ctx, code)
		if errors.Is(err, ErrNotFound) || (err == nil && p.IsVoucher) {
			return nil, ErrInvalidCode
		}
		if err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	if !p.Active {
		return nil, ErrInactive
	}
	now := time.Now()
	if p.ValidFrom != nil && now.Before(*p.ValidFrom) {
		return nil, ErrNotYetValid
	}
	if p.ValidUntil != nil && now.After(*p.ValidUntil) {
		return nil, ErrExpired
	}

	if err := s.checkEmail(ctx, in.UserID, p, voucher); err != nil {
		return nil, err
	}

	// Kind gate.
	if p.AppliesTo != AppliesToBoth && p.AppliesTo != in.Kind {
		return nil, ErrKindMismatch
	}

	// TLD gate (kalau di-set).
	if len(p.AllowedTLDs) > 0 {
		tld := strings.ToLower(strings.TrimSpace(in.TLD))
		found := false
		for _, t := range p.AllowedTLDs {
			if strings.ToLower(t) == tld {
				found = true
				break
			}
		}
		if !found {
			return nil, ErrTLDMismatch
		}
	}

	// Min subtotal gate.
	if p.MinSubtotal > 0 && in.Subtotal < p.MinSubtotal {
		return nil, ErrMinSubtotal
	}

	// Global uses cap.
	if p.MaxUses != nil {
		total, err := s.repo.CountRedemptions(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if total >= *p.MaxUses {
			return nil, ErrMaxUses
		}
	}

	// Per-user uses cap.
	if p.MaxUsesPerUser > 0 {
		userUses, err := s.repo.CountRedemptionsByUser(ctx, p.ID, in.UserID)
		if err != nil {
			return nil, err
		}
		if userUses >= p.MaxUsesPerUser {
			return nil, ErrUserMaxUses
		}
	}

	// Hitung diskon.
	discount := calculateDiscount(p, in.Subtotal)
	return &ValidateResult{Promo: p, Discount: discount, Voucher: voucher}, nil
}

// Reservation — klaim voucher selama checkout. Nil untuk kode promo biasa.
type Reservation struct {
	repo      *Repo
	voucherID uuid.UUID
}

// Release — kembalikan voucher kalau invoice gagal dibuat. Aman untuk nil.
func (r *Reservation) Release(ctx context.Context) error {
	if r == nil {
		return nil
	}
	return r.repo.ReleaseVoucher(ctx, r.voucherID)
}

// Reserve — klaim atomik kode voucher tepat sebelum invoice dibuat. Validate
// saja tidak cukup: dua checkout bersamaan bisa sama-sama lolos cek. Kode
// promo biasa (dipakai banyak orang) tidak direservasi → (nil, nil).
func (s *Service) Reserve(ctx context.Context, code string, userID uuid.UUID) (*Reservation, error) {
	v, err := s.repo.GetVoucherByCode(ctx, strings.ToUpper(strings.TrimSpace(code)))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.repo.ReserveVoucher(ctx, v.ID, userID); err != nil {
		return nil, err
	}
	return &Reservation{repo: s.repo, voucherID: v.ID}, nil
}

// Redeem — insert redemption row. Race protection lewat unique(invoice_id):
// kalau invoice sudah punya redemption (retry saat error setelah insert),
// upstream harus fetch existing redemption, bukan bikin dobel.
func (s *Service) Redeem(ctx context.Context, promoID, userID, invoiceID uuid.UUID, discount int64) (*Redemption, error) {
	rd := &Redemption{
		PromoID:         promoID,
		UserID:          userID,
		InvoiceID:       invoiceID,
		DiscountApplied: discount,
	}
	if err := s.repo.InsertRedemption(ctx, rd); err != nil {
		return nil, err
	}
	return rd, nil
}

// calculateDiscount — hitung diskon berdasarkan tipe. Clamp ke max_discount
// (kalau di-set > 0) dan clamp ke subtotal (jangan negatif total).
func calculateDiscount(p *Promo, subtotal int64) int64 {
	var d int64
	switch p.DiscountType {
	case DiscountPercent:
		// discount_value = 1-100 (%). Bulat ke integer minor unit.
		d = subtotal * p.DiscountValue / 100
	case DiscountFixed:
		d = p.DiscountValue
	default:
		return 0
	}
	if p.MaxDiscount > 0 && d > p.MaxDiscount {
		d = p.MaxDiscount
	}
	if d > subtotal {
		d = subtotal
	}
	if d < 0 {
		d = 0
	}
	return d
}

// checkEmail — kode yang diikat ke email hanya untuk akun itu; kode lain
// mengikuti allowed_emails kampanye. Email wajib terverifikasi karena akun
// bisa dibuat tanpa verifikasi: tanpa syarat ini orang lain cukup mendaftar
// memakai email peserta yang belum punya akun.
func (s *Service) checkEmail(ctx context.Context, userID uuid.UUID, p *Promo, v *Voucher) error {
	bound := v != nil && v.Email != ""
	if !bound && len(p.AllowedEmails) == 0 {
		return nil
	}
	email, verified, err := s.repo.UserEmail(ctx, userID)
	if err != nil {
		return err
	}
	if bound && email != v.Email {
		return ErrVoucherOtherEmail
	}
	if !bound && !EmailAllowed(email, p.AllowedEmails) {
		return ErrEmailNotAllowed
	}
	if !verified {
		return ErrEmailNotVerified
	}
	return nil
}

// EmailAllowed — entri "@upi.edu" cocok dengan domain persis (subdomain
// seperti @student.upi.edu harus didaftarkan sendiri); entri lain = email utuh.
func EmailAllowed(email string, allowed []string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndex(email, "@")
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(a))
		if strings.HasPrefix(a, "@") {
			if at >= 0 && email[at:] == a {
				return true
			}
		} else if email == a {
			return true
		}
	}
	return false
}
