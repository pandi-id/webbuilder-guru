package domain_purchase

import (
	"context"
	"io"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/auth"
	"github.com/webbuilder/api/internal/httpx"
	"github.com/webbuilder/api/internal/invoices"
)

func makeInvoiceRow(t *testing.T, ctx context.Context, userID uuid.UUID, method string, due time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := testPool.Exec(ctx, `INSERT INTO invoices
		(id, number, user_id, subtotal, tax_rate, tax_amount, total, currency, status, payment_method, due_at, metadata)
		VALUES ($1, $2, $3, 100000, 0, 0, 100000, 'IDR', 'unpaid', $4, $5, '{}'::jsonb)`,
		id, "INV-P2-"+id.String()[:8], userID, method, due); err != nil {
		t.Fatalf("invoice: %v", err)
	}
	return id
}

func invoiceStatus(t *testing.T, ctx context.Context, id uuid.UUID) string {
	t.Helper()
	var s string
	if err := testPool.QueryRow(ctx, `SELECT status FROM invoices WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Dulu tidak ada yang meng-expire invoice: pembelian "menunggu pembayaran"
// selamanya dan voucher/kuota promo yang ditahannya tidak pernah bebas.
func TestInvoiceExpiry_GraceByMethodAndPurchaseFollows(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	inv := invoices.NewRepo(testPool)
	user := makeUser(t, ctx)
	now := time.Now()

	gwOld := makeInvoiceRow(t, ctx, user, "midtrans", now.Add(-2*time.Hour))
	gwFresh := makeInvoiceRow(t, ctx, user, "midtrans", now.Add(-10*time.Minute)) // masih dalam tenggang
	manual := makeInvoiceRow(t, ctx, user, "manual_bank", now.Add(-2*time.Hour))  // tenggang 3 hari
	p := &Purchase{UserID: user, RegistrarJobID: gwOld.String(), Domain: "exp-" + uuid.NewString()[:8] + ".id", Years: 1, Status: StatusPendingPayment}
	if err := repo.Create(ctx, p); err != nil {
		t.Fatal(err)
	}

	ids, err := inv.ExpireOverdue(ctx, time.Hour, 72*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	expired := map[uuid.UUID]bool{}
	for _, id := range ids {
		expired[id] = true
	}
	if !expired[gwOld] || expired[gwFresh] || expired[manual] {
		t.Fatalf("expired = %v (gwOld=%v gwFresh=%v manual=%v)", ids, expired[gwOld], expired[gwFresh], expired[manual])
	}
	if _, err := repo.ExpireUnpaid(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.GetByJobIDAny(ctx, p.RegistrarJobID)
	if got.Status != StatusExpired || got.Reason == "" {
		t.Errorf("pembelian = %s (%q), mau expired dengan alasan", got.Status, got.Reason)
	}

	// Webhook pelunasan yang terlambat tetap diterima (uang sudah masuk).
	if err := inv.MarkPaid(ctx, gwOld, time.Now(), "late"); err != nil {
		t.Errorf("invoice expired harus bisa dilunasi: %v", err)
	}
	if s := invoiceStatus(t, ctx, gwOld); s != "paid" {
		t.Errorf("status = %s, mau paid", s)
	}
	// Yang dibatalkan tetap tidak bisa.
	cancelled := makeInvoiceRow(t, ctx, user, "midtrans", now.Add(time.Hour))
	_ = inv.MarkStatus(ctx, cancelled, invoices.StatusCancelled)
	if err := inv.MarkPaid(ctx, cancelled, time.Now(), ""); err == nil {
		t.Error("invoice cancelled tidak boleh dilunasi")
	}
}

func TestHasPendingRenew(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	domain := "rn-" + uuid.NewString()[:8] + ".id"
	p := &Purchase{UserID: makeUser(t, ctx), RegistrarJobID: uuid.NewString(), Domain: domain, Years: 1, Kind: KindRenew, Status: StatusPendingPayment}
	if err := repo.Create(ctx, p); err != nil {
		t.Fatal(err)
	}
	if ok, err := repo.HasPendingRenew(ctx, domain); err != nil || !ok {
		t.Fatalf("pending renew harus terdeteksi: %v %v", ok, err)
	}
	if _, err := repo.UpdateStatus(ctx, p.RegistrarJobID, StatusActive, "", nil); err != nil {
		t.Fatal(err)
	}
	if ok, _ := repo.HasPendingRenew(ctx, domain); ok {
		t.Error("renew yang sudah aktif tidak boleh menahan perpanjangan berikutnya")
	}
}

// Klik ganda dengan Idempotency-Key yang sama: handler hanya jalan sekali,
// permintaan kedua menerima jawaban yang sama persis. Jawaban gagal tidak
// disimpan sehingga key yang sama boleh dicoba lagi.
func TestWithIdempotency_ReplaysSuccessOnly(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	user := makeUser(t, ctx)
	h := &Handler{repo: repo}
	var runs atomic.Int32
	var fail atomic.Bool

	app := fiber.New()
	app.Post("/buy", func(c *fiber.Ctx) error {
		c.Locals("auth.claims", &auth.Claims{UserID: user}) // = auth.ctxClaimsKey
		return h.withIdempotency(c, "test", func() error {
			n := runs.Add(1)
			if fail.Load() {
				return httpx.Err(c, fiber.StatusBadGateway, "x", "gagal")
			}
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"data": fiber.Map{"run": n}})
		})
	})
	call := func(key string) (int, string, string) {
		req := httptest.NewRequest("POST", "/buy", nil)
		req.Header.Set("Idempotency-Key", key)
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b), res.Header.Get("Idempotent-Replay")
	}

	key := uuid.NewString()
	c1, b1, _ := call(key)
	c2, b2, replay := call(key)
	if c1 != 202 || c2 != 202 || b1 != b2 || replay != "true" || runs.Load() != 1 {
		t.Fatalf("first=%d %s second=%d %s replay=%q runs=%d", c1, b1, c2, b2, replay, runs.Load())
	}

	fail.Store(true)
	key2 := uuid.NewString()
	call(key2)
	fail.Store(false)
	if c, _, replay := call(key2); c != 202 || replay != "" || runs.Load() != 3 {
		t.Errorf("setelah gagal, key sama harus dijalankan lagi: code=%d replay=%q runs=%d", c, replay, runs.Load())
	}

	// Permintaan pertama masih berjalan → yang kedua ditolak, bukan dijalankan.
	key3 := uuid.NewString()
	if st, _, _, err := repo.ClaimIdempotency(ctx, user, "test", key3); err != nil || st != idemNew {
		t.Fatal(st, err)
	}
	if st, _, _, _ := repo.ClaimIdempotency(ctx, user, "test", key3); st != idemBusy {
		t.Errorf("state = %v, mau busy", st)
	}
}
