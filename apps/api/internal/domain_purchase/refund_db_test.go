package domain_purchase

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/auth"
	"github.com/webbuilder/api/internal/invoices"
)

// invoiceStub — hanya GetInvoiceForCallback yang dipakai AdminRefund.
type invoiceStub struct {
	InvoiceCreator
	repo *invoices.Repo
}

func (s invoiceStub) GetInvoiceForCallback(ctx context.Context, id uuid.UUID) (*invoices.Invoice, error) {
	return s.repo.GetWithLines(ctx, id)
}

type refunderStub struct {
	repo    *invoices.Repo
	credits int
}

func (r *refunderStub) RefundWallet(ctx context.Context, id uuid.UUID, meta []byte) (int64, error) {
	r.credits++
	return 100000, nil
}

func (r *refunderStub) MarkInvoiceRefunded(ctx context.Context, id uuid.UUID) error {
	return r.repo.MarkRefunded(ctx, id)
}

func TestAdminRefund(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	invRepo := invoices.NewRepo(testPool)
	admin, user := makeUser(t, ctx), makeUser(t, ctx)
	ref := &refunderStub{repo: invRepo}
	h := &Handler{repo: repo, invoicesSvc: invoiceStub{repo: invRepo}, refunder: ref}

	app := fiber.New()
	app.Post("/refund/:job_id", func(c *fiber.Ctx) error {
		c.Locals("auth.claims", &auth.Claims{UserID: admin, Role: "admin"})
		return h.AdminRefund(c)
	})
	call := func(job uuid.UUID, body string) (int, string) {
		req := httptest.NewRequest("POST", "/refund/"+job.String(), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	newJob := func(method, status string, paid bool) uuid.UUID {
		id := makeInvoiceRow(t, ctx, user, method, time.Now().Add(time.Hour))
		if paid {
			if err := invRepo.MarkPaid(ctx, id, time.Now(), "t"); err != nil {
				t.Fatal(err)
			}
		}
		p := &Purchase{UserID: user, RegistrarJobID: id.String(), Domain: "rf-" + uuid.NewString()[:8] + ".id", Years: 1, Status: status}
		if err := repo.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
		return id
	}

	// Wallet: gagal + lunas → dana kembali, invoice refund, pembelian dibatalkan.
	job := newJob("deposit_wallet", StatusFailed, true)
	if code, body := call(job, `{"method":"wallet"}`); code != 200 {
		t.Fatalf("refund wallet: %d %s", code, body)
	}
	if s := invoiceStatus(t, ctx, job); s != "refund" {
		t.Errorf("invoice = %s, mau refund", s)
	}
	if p, _ := repo.GetByJobIDAny(ctx, job.String()); p.Status != StatusCancelled || p.Reason == "" {
		t.Errorf("pembelian = %s %q", p.Status, p.Reason)
	}
	// Ulang → ditolak, tidak mengkredit lagi.
	if code, _ := call(job, `{"method":"wallet"}`); code != 409 || ref.credits != 1 {
		t.Errorf("refund kedua: code=%d credits=%d", code, ref.credits)
	}
	// Retry setelah refund tidak boleh menghidupkan pembelian.
	if ok, _ := repo.ResetForRetry(ctx, job.String()); ok {
		t.Error("ResetForRetry tidak boleh menyentuh pembelian yang di-refund")
	}

	// Gateway online tidak bisa di-refund ke wallet; manual wajib catatan.
	gw := newJob("midtrans", StatusFailed, true)
	if code, _ := call(gw, `{"method":"wallet"}`); code != 400 {
		t.Errorf("wallet untuk invoice midtrans: %d, mau 400", code)
	}
	if code, _ := call(gw, `{"method":"manual"}`); code != 400 {
		t.Errorf("manual tanpa catatan: %d, mau 400", code)
	}
	code, body := call(gw, `{"method":"manual","note":"transfer BCA ref 8812"}`)
	if code != 200 {
		t.Fatalf("manual: %d %s", code, body)
	}
	var out struct {
		Data struct {
			Amount int64 `json:"amount"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(body), &out)
	if out.Data.Amount != 100000 || ref.credits != 1 {
		t.Errorf("manual amount=%d credits=%d", out.Data.Amount, ref.credits)
	}

	// Yang tidak boleh: masih diproses, atau belum lunas.
	if code, _ := call(newJob("deposit_wallet", StatusPendingProvisioning, true), `{"method":"wallet"}`); code != 409 {
		t.Errorf("pending_provisioning: %d, mau 409", code)
	}
	if code, _ := call(newJob("midtrans", StatusFailed, false), `{"method":"manual","note":"xxxxx"}`); code != 409 {
		t.Errorf("belum lunas: %d, mau 409", code)
	}
}
