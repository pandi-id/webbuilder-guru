package promos

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func makeVoucherCampaign(t *testing.T, r *Repo, ctx context.Context, n int) (*Promo, []string) {
	t.Helper()
	prefix := "V" + strings.ToUpper(uuid.NewString()[:7])
	p, err := r.Create(ctx, CreateInput{
		Code: prefix, DiscountType: DiscountPercent, DiscountValue: 100,
		AppliesTo: AppliesToRegister, AllowedTLDs: []string{}, MaxUsesPerUser: 1, IsVoucher: true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = r.Delete(context.Background(), p.ID) })
	if got, err := r.GenerateVouchers(ctx, p.ID, p.Code, n); err != nil || got != n {
		t.Fatalf("GenerateVouchers = %d, %v", got, err)
	}
	var codes []string
	err = r.EachVoucher(ctx, p.ID, func(v VoucherRow) error {
		codes = append(codes, v.Code)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return p, codes
}

// useVoucherOnInvoice — invoice yang metadata.promo_code-nya kode voucher,
// persis seperti yang dibuat invoices.Service saat checkout.
func useVoucherOnInvoice(t *testing.T, ctx context.Context, userID uuid.UUID, code, status string) uuid.UUID {
	t.Helper()
	id := makeInvoice(t, ctx, userID)
	if _, err := testPool.Exec(ctx,
		`UPDATE invoices SET status = $2, metadata = jsonb_build_object('promo_code', $3::text, 'domain', 'sekolahku.sch.id') WHERE id = $1`,
		id, status, code); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestVoucher_ValidateAndCampaignCode(t *testing.T) {
	r, svc := needsDB(t)
	ctx := context.Background()
	p, codes := makeVoucherCampaign(t, r, ctx, 2)
	user := makeUser(t, ctx)

	if !strings.HasPrefix(codes[0], p.Code+"-") || len(codes[0]) != len(p.Code)+10 {
		t.Errorf("format kode %q, mau %s-XXXX-XXXX", codes[0], p.Code)
	}
	res, err := svc.Validate(ctx, ValidateInput{Code: strings.ToLower(codes[0]), UserID: user, Kind: "register", Subtotal: 150000})
	if err != nil {
		t.Fatalf("Validate voucher: %v", err)
	}
	if res.Voucher == nil || res.Discount != 150000 {
		t.Errorf("voucher=%v discount=%d, mau voucher terisi + diskon penuh", res.Voucher, res.Discount)
	}
	// Kode kampanye hanya awalan, bukan kode yang bisa dipakai.
	if _, err := svc.Validate(ctx, ValidateInput{Code: p.Code, UserID: user, Kind: "register", Subtotal: 150000}); !errors.Is(err, ErrInvalidCode) {
		t.Errorf("kode kampanye harus ditolak, err = %v", err)
	}
}

func TestVoucher_ConcurrentReserveOnlyOneWins(t *testing.T) {
	r, svc := needsDB(t)
	ctx := context.Background()
	_, codes := makeVoucherCampaign(t, r, ctx, 1)

	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for i := 0; i < 8; i++ {
		user := makeUser(t, ctx)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if res, err := svc.Reserve(ctx, codes[0], user); err == nil && res != nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d checkout berhasil mengklaim kode yang sama, mau tepat 1", wins)
	}
}

func TestVoucher_LifecycleFollowsInvoice(t *testing.T) {
	r, svc := needsDB(t)
	ctx := context.Background()
	p, codes := makeVoucherCampaign(t, r, ctx, 1)
	code := codes[0]
	alice, bob := makeUser(t, ctx), makeUser(t, ctx)

	res, err := svc.Reserve(ctx, code, alice)
	if err != nil || res == nil {
		t.Fatalf("Reserve: %v", err)
	}
	// Invoice gagal dibuat → kode bebas lagi.
	if err := res.Release(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reserve(ctx, code, alice); err != nil {
		t.Fatalf("setelah release harus bisa direservasi lagi: %v", err)
	}
	inv := useVoucherOnInvoice(t, ctx, alice, code, "unpaid")

	// Invoice belum dibayar: kode tertahan untuk orang lain.
	if _, err := svc.Validate(ctx, ValidateInput{Code: code, UserID: bob, Kind: "register", Subtotal: 1}); !errors.Is(err, ErrVoucherUsed) {
		t.Errorf("kode dengan invoice aktif harus ditolak, err = %v", err)
	}
	if s, _ := r.VoucherSummary(ctx, p.ID); s.Pending != 1 {
		t.Errorf("summary = %+v, mau 1 pending", s)
	}

	// Invoice kedaluwarsa + reservasi lewat → kode bisa dipakai orang lain.
	if _, err := testPool.Exec(ctx, `UPDATE invoices SET status = 'expired' WHERE id = $1`, inv); err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx,
		`UPDATE promo_vouchers SET claimed_at = now() - interval '20 minutes' WHERE code = $1`, code); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Validate(ctx, ValidateInput{Code: code, UserID: bob, Kind: "register", Subtotal: 1}); err != nil {
		t.Fatalf("kode dari invoice kedaluwarsa harus tersedia lagi: %v", err)
	}

	// Lunas → terpakai permanen.
	useVoucherOnInvoice(t, ctx, bob, code, "paid")
	if _, err := svc.Reserve(ctx, code, alice); !errors.Is(err, ErrVoucherUsed) {
		t.Errorf("kode dari invoice lunas harus ditolak, err = %v", err)
	}
	rows, total, err := r.ListVouchers(ctx, p.ID, VoucherFilter{Status: VoucherUsed, Like: "%"}, 10, 0)
	if err != nil || total != 1 || rows[0].Domain != "sekolahku.sch.id" || rows[0].UserEmail == "" {
		t.Errorf("ListVouchers used = %+v (total %d, err %v)", rows, total, err)
	}
}

// Checkout yang ditinggal tidak boleh menghanguskan jatah promo user.
func TestCountRedemptions_IgnoresExpiredInvoices(t *testing.T) {
	r, _ := needsDB(t)
	ctx := context.Background()
	p, err := r.Create(ctx, CreateInput{
		Code: "EXP" + strings.ToUpper(uuid.NewString()[:6]), DiscountType: DiscountFixed, DiscountValue: 1000,
		AppliesTo: AppliesToBoth, AllowedTLDs: []string{}, MaxUsesPerUser: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Delete(context.Background(), p.ID) })
	user := makeUser(t, ctx)
	inv := makeInvoice(t, ctx, user)
	if err := r.InsertRedemption(ctx, &Redemption{PromoID: p.ID, UserID: user, InvoiceID: inv, DiscountApplied: 1000}); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.CountRedemptionsByUser(ctx, p.ID, user); n != 1 {
		t.Fatalf("draft dihitung, dapat %d", n)
	}
	if _, err := testPool.Exec(ctx, `UPDATE invoices SET status = 'expired' WHERE id = $1`, inv); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.CountRedemptionsByUser(ctx, p.ID, user); n != 0 {
		t.Errorf("invoice kedaluwarsa masih dihitung: %d", n)
	}
}

func userEmail(t *testing.T, ctx context.Context, id uuid.UUID) string {
	t.Helper()
	var e string
	if err := testPool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, id).Scan(&e); err != nil {
		t.Fatal(err)
	}
	return e
}

func verifyEmail(t *testing.T, ctx context.Context, id uuid.UUID) {
	t.Helper()
	if _, err := testPool.Exec(ctx, `UPDATE users SET email_verified_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func TestVoucher_BoundToEmail(t *testing.T) {
	r, svc := needsDB(t)
	ctx := context.Background()
	p, _ := makeVoucherCampaign(t, r, ctx, 1)
	ani, dodi := makeUser(t, ctx), makeUser(t, ctx)
	aniEmail := userEmail(t, ctx, ani)

	n, skipped, err := r.GenerateVouchersForEmails(ctx, p.ID, p.Code, []string{aniEmail})
	if err != nil || n != 1 || len(skipped) != 0 {
		t.Fatalf("generate = %d %v %v", n, skipped, err)
	}
	// Unggah ulang daftar yang sama tidak membuat kode kedua.
	if n, skipped, _ := r.GenerateVouchersForEmails(ctx, p.ID, p.Code, []string{aniEmail}); n != 0 || len(skipped) != 1 {
		t.Fatalf("ulang = %d %v, mau 0 dibuat 1 dilewati", n, skipped)
	}
	rows, _, err := r.ListVouchers(ctx, p.ID, VoucherFilter{Like: "%" + aniEmail + "%"}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0].Email != aniEmail {
		t.Fatalf("ListVouchers by email = %+v, %v", rows, err)
	}
	code := rows[0].Code
	in := func(u uuid.UUID) ValidateInput {
		return ValidateInput{Code: code, UserID: u, Kind: "register", Subtotal: 100000}
	}

	if _, err := svc.Validate(ctx, in(dodi)); !errors.Is(err, ErrVoucherOtherEmail) {
		t.Errorf("email lain harus ditolak, err = %v", err)
	}
	if _, err := svc.Validate(ctx, in(ani)); !errors.Is(err, ErrEmailNotVerified) {
		t.Errorf("email belum terverifikasi harus ditolak, err = %v", err)
	}
	verifyEmail(t, ctx, ani)
	if _, err := svc.Validate(ctx, in(ani)); err != nil {
		t.Errorf("pemilik email terverifikasi harus lolos: %v", err)
	}
}

func TestPromo_AllowedEmailsCampaign(t *testing.T) {
	r, svc := needsDB(t)
	ctx := context.Background()
	inside, outside := makeUser(t, ctx), makeUser(t, ctx) // keduanya @test.local
	verifyEmail(t, ctx, inside)
	verifyEmail(t, ctx, outside)

	p, err := r.Create(ctx, CreateInput{
		Code: "MAIL" + strings.ToUpper(uuid.NewString()[:6]), DiscountType: DiscountFixed, DiscountValue: 5000,
		AppliesTo: AppliesToBoth, AllowedTLDs: []string{}, MaxUsesPerUser: 1,
		AllowedEmails: []string{userEmail(t, ctx, inside)},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Delete(context.Background(), p.ID) })
	in := func(u uuid.UUID) ValidateInput {
		return ValidateInput{Code: p.Code, UserID: u, Kind: "register", Subtotal: 100000}
	}
	if _, err := svc.Validate(ctx, in(inside)); err != nil {
		t.Errorf("email terdaftar harus lolos: %v", err)
	}
	if _, err := svc.Validate(ctx, in(outside)); !errors.Is(err, ErrEmailNotAllowed) {
		t.Errorf("email di luar daftar harus ditolak, err = %v", err)
	}
	// Entri domain berlaku untuk semua email di domain itu.
	if _, err := r.Update(ctx, p.ID, UpdateInput{
		DiscountType: DiscountFixed, DiscountValue: 5000, AppliesTo: AppliesToBoth, AllowedTLDs: []string{},
		MaxUsesPerUser: 1, Active: true, AllowedEmails: []string{"@test.local"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Validate(ctx, in(outside)); err != nil {
		t.Errorf("domain @test.local harus lolos: %v", err)
	}
}
