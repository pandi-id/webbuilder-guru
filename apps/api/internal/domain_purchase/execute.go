// execute.go — 2-phase self-sufficient flow: Phase B (execute EPP after invoice paid).
//
// Callback yang di-hook ke paymentwh.SetPaidCallback. Alur:
//
//   Frontend → POST /domains/purchase → invoices.CreateForRegister + paymentgw.CreateCharge
//   → return payment_url ke user
//   User bayar → Provider webhook → paymentwh.Receive → invoices.MarkPaid
//   → ExecuteAfterPayment(inv) → registrar.RegisterDomainDirect (via api-registry)
//   → update Purchase status
//
// Idempotent: kalau webhook di-retry, ExecuteAfterPayment cek Purchase.Status;
// kalau sudah 'active', no-op. api-registry menahan eksekusi ganda per
// idempotency key (= invoice.ID): key yang sudah sukses di-replay, yang masih
// berjalan dijawab 409 in_progress, dan 2302 dianggap sukses hanya kalau
// registrant-nya kontak user ini.

package domain_purchase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/auth"
	"github.com/webbuilder/api/internal/invoices"
	"github.com/webbuilder/api/internal/metrics"
	"github.com/webbuilder/api/internal/registrar"
)

const metricExecuteAfterPayment = "domain_purchase_execute_after_payment_total"

// ExecuteAfterPayment — dipanggil paymentwh.Handler setelah invoice sukses
// paid. Baca invoice.metadata untuk cari job_id + domain + years + kind,
// lalu trigger EPP execute via registrar client (api-registry direct).
//
// Return error kalau EPP execute gagal — caller (paymentwh) log tapi
// tidak retry-loop; invoice sudah paid, EPP nanti bisa di-retry via
// admin panel atau reconciliation job.
func (h *Handler) ExecuteAfterPayment(ctx context.Context, inv *invoices.Invoice) error {
	if inv == nil {
		return errors.New("invoice nil")
	}

	// Parse metadata.
	meta := parseInvoiceMetadata(inv.Metadata)
	kind := stringFromMeta(meta, "kind")

	// Topup — delegate ke callback (wired dari main.go pointing ke wallet_local).
	// Return early — tidak butuh registrar/domain/years.
	if kind == KindTopup {
		if h.onTopupPaid == nil {
			return errors.New("topup callback not wired (h.onTopupPaid nil)")
		}
		return h.onTopupPaid(ctx, inv)
	}

	if h.registrar == nil {
		return errors.New("registrar client tidak configured")
	}

	domain := stringFromMeta(meta, "domain")
	years := intFromMeta(meta, "years")
	jobID := stringFromMeta(meta, "job_id")

	if domain == "" || years < 1 {
		return fmt.Errorf("invoice metadata invalid: domain=%q years=%d", domain, years)
	}
	if kind == "" {
		kind = KindRegister // default
	}

	// Idempotency: purchase local sudah active → skip (webhook double-fire,
	// mark-paid admin berulang). Alur sekarang memakai invoice.ID sebagai
	// job_id; metadata job_id hanya ada di invoice lama.
	for _, key := range []string{inv.ID.String(), jobID} {
		if key == "" {
			continue
		}
		if p, err := h.repo.GetByJobIDAny(ctx, key); err == nil && p != nil && p.Status == StatusActive {
			slog.Info("execute_after_payment: skip (sudah active)",
				"job_id", jobID, "domain", domain)
			metrics.Default.CounterInc(metricExecuteAfterPayment,
				"EPP execute triggers after invoice paid",
				map[string]string{"result": "idempotent_skip", "kind": kind},
			)
			return nil
		}
	}

	// Fetch owner profile — butuh untuk Contact object di EPP register.
	owner, err := h.resolveOwner(ctx, inv.UserID)
	if err != nil {
		return fmt.Errorf("owner lookup (user_id=%s): %w", inv.UserID, err)
	}

	// Idempotency-Key = invoice.ID.String() — deterministic per invoice,
	// dijamin unik per checkout attempt. Kalau webhook retry, key sama →
	// api-registry idempotent by domain identity anyway.
	idemKey := inv.ID.String()

	switch kind {
	case KindRenew:
		return h.executeRenew(ctx, inv, domain, years, idemKey, owner)
	case KindRegister:
		return h.executeRegister(ctx, inv, domain, years, idemKey, owner)
	default:
		return fmt.Errorf("unknown kind %q di invoice metadata", kind)
	}
}

func (h *Handler) executeRegister(
	ctx context.Context, inv *invoices.Invoice, domain string, years int, idemKey string,
	owner *ownerProfile,
) error {
	req := registrar.RegisterRequest{
		Domain:         domain,
		Years:          years,
		ExternalUserID: inv.UserID.String(),
		IdempotencyKey: idemKey,
		Contact: registrar.Contact{
			Name:        owner.Name,
			Email:       owner.Email,
			Phone:       owner.PhoneNumber,
			Address:     owner.Address,
			City:        owner.City,
			State:       owner.State,
			PostalCode:  owner.PostalCode,
			CountryCode: "ID",
		},
	}
	// Nameservers tidak di-set di sini — pakai default registry (biasanya
	// PANDI hosting NS default). Kalau ada auto-attach Cloudflare, akan
	// di-update via UpdateNameservers di step berikutnya.

	resp, err := h.registrar.RegisterDomainDirect(ctx, req)
	if err != nil {
		metrics.Default.CounterInc(metricExecuteAfterPayment,
			"EPP execute triggers after invoice paid",
			map[string]string{"result": "epp_error", "kind": KindRegister},
		)
		slog.Error("execute_after_payment: RegisterDomainDirect gagal",
			"invoice_id", inv.ID, "domain", domain, "error", err)
		return h.executeFailed(ctx, inv, idemKey, "EPP register", err)
	}

	// Sukses. Purchase row sudah ada (created di purchase.go dengan
	// RegistrarJobID = inv.ID.String() = idemKey). Update status-nya supaya
	// frontend polling by jobID langsung lihat 'active'.
	//
	// UpdateStatus return (changed=false, err=nil) kalau row tidak ada
	// ATAU status sudah sama (WHERE status <> $2). Untuk kasus row belum
	// ada (edge case webhook path lama tanpa initial row), fallback ke
	// Create dengan resp.JobID.
	changed, upErr := h.repo.UpdateStatus(ctx, idemKey, StatusActive, "", nil)
	if upErr != nil {
		slog.Error("execute_after_payment: update existing failed",
			"job_id", idemKey, "error", upErr)
	} else if !changed {
		// Cek: row memang ada tapi sudah active (idempotent), atau row belum
		// ada sama sekali. GetByJobIDAny distinguish keduanya.
		if p, _ := h.repo.GetByJobIDAny(ctx, idemKey); p == nil {
			local := &Purchase{
				UserID:         inv.UserID,
				PurchasedBy:    inv.PurchasedBy,
				RegistrarJobID: resp.JobID,
				Domain:         domain,
				Years:          years,
				Status:         StatusActive,
				PaymentMethod:  inv.PaymentMethod,
			}
			if err := h.repo.Create(ctx, local); err != nil && !errors.Is(err, ErrJobTaken) {
				slog.Error("execute_after_payment: local save gagal",
					"job_id", resp.JobID, "error", err)
			} else if errors.Is(err, ErrJobTaken) {
				_, _ = h.repo.UpdateStatus(ctx, resp.JobID, StatusActive, "", nil)
			}
		}
	}

	// Sync current-state ke tabel `registered_domains` — expires_at +
	// contact_id dari EPP info. Baris domain WAJIB tercipta walaupun info
	// gagal: dulu langkah ini di-skip, sehingga domain yang sudah terdaftar
	// hilang dari /admin/domain dan laporan per tanggal.
	d := Domain{
		UserID:         inv.UserID,
		PurchasedBy:    inv.PurchasedBy,
		Name:           domain,
		Status:         "active",
		RegistrarJobID: resp.JobID,
	}
	info, infoErr := h.registrar.InfoDomain(ctx, domain)
	if infoErr != nil || info == nil {
		slog.Warn("execute_after_payment: info domain gagal, simpan dari data pembelian",
			"domain", domain, "error", infoErr)
		// Perkiraan; nilai registry menimpanya saat sync ulang (retry/detail).
		exp := time.Now().AddDate(years, 0, 0)
		d.ExpiresAt = &exp
	} else {
		d.ContactID = info.Registrant
		if !info.ExpiresAt.IsZero() {
			exp := info.ExpiresAt
			d.ExpiresAt = &exp
		}
		if !info.CreatedAt.IsZero() {
			d.RegisteredAt = info.CreatedAt
		}
	}
	if _, err := h.repo.UpsertDomain(ctx, d); err != nil {
		slog.Error("execute_after_payment: upsert domain gagal",
			"domain", domain, "error", err)
	}
	// Notifier + banner dashboard membaca domain_purchases.expires_at.
	if err := h.repo.SyncPurchaseExpiry(ctx, domain); err != nil {
		slog.Warn("execute_after_payment: sync expiry pembelian gagal", "domain", domain, "error", err)
	}

	// Trigger Cloudflare auto-attach best-effort — same pattern dengan
	// legacy webhook flow.
	if h.cloudflare != nil {
		h.tryAttachToCloudflare(ctx, domain)
	}

	metrics.Default.CounterInc(metricExecuteAfterPayment,
		"EPP execute triggers after invoice paid",
		map[string]string{"result": "success", "kind": KindRegister},
	)
	slog.Info("execute_after_payment: register success",
		"invoice_id", inv.ID, "job_id", idemKey, "upstream_job_id", resp.JobID, "domain", domain)
	return nil
}

func (h *Handler) executeRenew(
	ctx context.Context, inv *invoices.Invoice, domain string, years int, idemKey string,
	owner *ownerProfile,
) error {
	req := registrar.RenewRequest{
		Years:          years,
		IdempotencyKey: idemKey,
		ExternalUserID: inv.UserID.String(),
	}
	resp, err := h.registrar.RenewDomainDirect(ctx, domain, req)
	if err != nil {
		metrics.Default.CounterInc(metricExecuteAfterPayment,
			"EPP execute triggers after invoice paid",
			map[string]string{"result": "epp_error", "kind": KindRenew},
		)
		slog.Error("execute_after_payment: RenewDomainDirect gagal",
			"invoice_id", inv.ID, "domain", domain, "error", err)
		return h.executeFailed(ctx, inv, idemKey, "EPP renew", err)
	}
	// Update row existing (created di renew.go dengan RegistrarJobID = idemKey).
	// Fallback create kalau row belum ada (edge webhook path).
	changed, upErr := h.repo.UpdateStatus(ctx, idemKey, StatusActive, "", nil)
	if upErr != nil {
		slog.Error("execute_after_payment: update existing (renew) failed",
			"job_id", idemKey, "error", upErr)
	} else if !changed {
		if p, _ := h.repo.GetByJobIDAny(ctx, idemKey); p == nil {
			local := &Purchase{
				UserID:         inv.UserID,
				PurchasedBy:    inv.PurchasedBy,
				RegistrarJobID: resp.JobID,
				Domain:         domain,
				Years:          years,
				Kind:           KindRenew,
				Status:         StatusActive,
				PaymentMethod:  inv.PaymentMethod,
			}
			if err := h.repo.Create(ctx, local); err != nil && !errors.Is(err, ErrJobTaken) {
				slog.Error("execute_after_payment: local save (renew) gagal",
					"job_id", resp.JobID, "error", err)
			} else if errors.Is(err, ErrJobTaken) {
				_, _ = h.repo.UpdateStatus(ctx, resp.JobID, StatusActive, "", nil)
			}
		}
	}
	// Sync ke registered_domains — extend expires_at + last_renewed_at.
	// Info gagal tidak boleh membuat expiry basi: perpanjang perkiraan
	// `years`, nilai registry menimpanya saat sync berikutnya.
	info, infoErr := h.registrar.InfoDomain(ctx, domain)
	infoOK := infoErr == nil && info != nil && !info.ExpiresAt.IsZero()
	var syncErr error
	if infoOK {
		syncErr = h.repo.UpdateDomainExpiry(ctx, domain, info.ExpiresAt)
	} else {
		slog.Warn("execute_after_payment: info domain (renew) gagal, perpanjang perkiraan",
			"domain", domain, "error", infoErr)
		syncErr = h.repo.ExtendDomainExpiry(ctx, domain, years)
	}
	// Domain tanpa baris (register-nya tidak tercatat) tetap domain aktif
	// yang harus muncul di /admin/domain dan laporan — buat barisnya.
	if errors.Is(syncErr, ErrNotFound) {
		d := Domain{
			UserID:         inv.UserID,
			PurchasedBy:    inv.PurchasedBy,
			Name:           domain,
			Status:         "active",
			RegistrarJobID: resp.JobID,
		}
		exp := time.Now().AddDate(years, 0, 0)
		if infoOK {
			d.ContactID = info.Registrant
			exp = info.ExpiresAt
			if !info.CreatedAt.IsZero() {
				d.RegisteredAt = info.CreatedAt
			}
		}
		d.ExpiresAt = &exp
		if _, err := h.repo.UpsertDomain(ctx, d); err != nil {
			slog.Error("execute_after_payment: upsert domain (renew) gagal",
				"domain", domain, "error", err)
		} else {
			_ = h.repo.UpdateDomainExpiry(ctx, domain, exp) // catat last_renewed_at
		}
	} else if syncErr != nil {
		slog.Warn("execute_after_payment: update domain expiry gagal",
			"domain", domain, "error", syncErr)
	}
	// Termasuk baris register lama: tanpa ini pemilik tetap menerima email
	// "akan expire" dengan tanggal sebelum perpanjangan.
	if err := h.repo.SyncPurchaseExpiry(ctx, domain); err != nil {
		slog.Warn("execute_after_payment: sync expiry pembelian gagal", "domain", domain, "error", err)
	}

	metrics.Default.CounterInc(metricExecuteAfterPayment,
		"EPP execute triggers after invoice paid",
		map[string]string{"result": "success", "kind": KindRenew},
	)
	slog.Info("execute_after_payment: renew success",
		"invoice_id", inv.ID, "job_id", resp.JobID, "domain", domain)
	return nil
}

// ErrExecuteInProgress — eksekusi lain untuk invoice yang sama masih berjalan
// di api-registry (webhook dikirim ulang, Retry bersamaan). Bukan kegagalan.
var ErrExecuteInProgress = errors.New("eksekusi untuk invoice ini masih diproses")

// executeFailed — catat gagal + alasan pada baris pembelian supaya user melihat
// status gagal dan tombol Coba lagi, bukan "Menunggu pembayaran" selamanya.
func (h *Handler) executeFailed(ctx context.Context, inv *invoices.Invoice, jobKey, op string, err error) error {
	var apiErr *registrar.APIError
	if errors.As(err, &apiErr) && apiErr.Code == "in_progress" {
		return ErrExecuteInProgress
	}
	if mErr := h.repo.MarkFailed(ctx, jobKey, failureReason(err)); mErr != nil {
		slog.Error("execute_after_payment: tandai gagal gagal", "job_id", jobKey, "error", mErr)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// failureReason — alasan yang tampil di halaman status pembelian.
func failureReason(err error) string {
	var apiErr *registrar.APIError
	if errors.As(err, &apiErr) && apiErr.Status == 409 {
		return "Domain sudah terdaftar atas nama pihak lain. Hubungi admin untuk pengembalian dana."
	}
	return "Registrasi di registry gagal: " + err.Error()
}

// --- metadata helpers ---

// ownerProfile — subset auth.User yang dipakai untuk Contact object EPP.
// Kita abstract minimal supaya test bisa fake tanpa full auth.User.
type ownerProfile struct {
	ID          uuid.UUID
	Name        string
	Email       string
	PhoneNumber string
	Address     string
	City        string
	State       string
	PostalCode  string
}

// resolveOwner — helper untuk fetch profile dari auth.Repo dan convert
// ke ownerProfile struct minimal.
//
// Kita cast via h.users.GetByID langsung — auth.User punya field yang kita
// butuh. Wrapper cuma untuk decoupling test.
//
// Field contact divalidasi di sini juga sebagai second line of defense:
// kalau data lama (sebelum validasi profile ditambahkan) berbentuk invalid,
// kita gagal cepat dengan pesan jelas sebelum hit EPP (yang hanya return
// 2001/2004 cryptic).
func (h *Handler) resolveOwner(ctx context.Context, id uuid.UUID) (*ownerProfile, error) {
	u, err := h.users.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := validateOwnerForEPP(u.Name, u.Email, u.PhoneNumber, u.Address, u.City, u.State, u.PostalCode); err != nil {
		return nil, err
	}
	return &ownerProfile{
		ID:          u.ID,
		Name:        u.Name,
		Email:       u.Email,
		PhoneNumber: u.PhoneNumber,
		Address:     u.Address,
		City:        u.City,
		State:       u.State,
		PostalCode:  u.PostalCode,
	}, nil
}

// validateOwnerForEPP — minimal viable contact check sebelum RegisterDomainDirect.
// Mirror validasi UpdateMe / ResellerApply tapi untuk data yang sudah tersimpan
// (misal akun lama). Kalau fail, caller mark purchase failed dengan reason yang
// langsung actionable: user tahu field mana yang harus diperbaiki.
//
// Semua field postal (name/address/city/state) wajib ASCII murni karena EPP
// contact:create pakai PostalInfo type="int" (RFC 5733 §2.6). Em-dash,
// aksen, tanda kutip kurva, dsb. akan ditolak PANDI dengan "Transaction
// rolled back" — cegah di sini supaya user dapat pesan jelas.
func validateOwnerForEPP(name, email, phone, address, city, state, postal string) error {
	if name == "" || !auth.IsASCIIPrintable(name) {
		return fmt.Errorf("profil kontak invalid: nama kosong atau mengandung karakter non-ASCII — perbaiki di Pengaturan → Profil")
	}
	if !auth.ValidEmail(email) {
		return fmt.Errorf("profil kontak invalid: email %q tidak valid untuk WHOIS", email)
	}
	if !auth.ValidPhone(phone) {
		return fmt.Errorf("profil kontak invalid: nomor HP tidak valid (minimal 7 digit) — perbaiki di Pengaturan → Profil")
	}
	if address == "" || !auth.IsASCIIPrintable(address) {
		return fmt.Errorf("profil kontak invalid: alamat kosong atau mengandung karakter non-ASCII — perbaiki di Pengaturan → Profil")
	}
	if city == "" || !auth.IsASCIIPrintable(city) {
		return fmt.Errorf("profil kontak invalid: kota kosong atau mengandung karakter non-ASCII — perbaiki di Pengaturan → Profil")
	}
	if state != "" && !auth.IsASCIIPrintable(state) {
		return fmt.Errorf("profil kontak invalid: provinsi mengandung karakter non-ASCII (mis. em-dash '—', aksen) — perbaiki di Pengaturan → Profil")
	}
	if !auth.ValidPostalCode(postal) {
		return fmt.Errorf("profil kontak invalid: kode pos harus 4-10 digit angka — perbaiki di Pengaturan → Profil")
	}
	return nil
}

// parseInvoiceMetadata — safe JSON decode. Return empty map kalau invalid.
func parseInvoiceMetadata(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func stringFromMeta(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func intFromMeta(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok {
		return 0
	}
	// JSON number → float64 di Go standard decode. Cast + round.
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	}
	return 0
}
