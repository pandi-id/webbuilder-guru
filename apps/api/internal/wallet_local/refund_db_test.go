package wallet_local

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// Refund pembelian gagal: dana kembali ke wallet yang dipotong (bisa reseller,
// bukan pemilik invoice), dan klik ganda tidak mengkredit dua kali.
func TestRefundDebit_IdempotentToPayer(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	payer := makeUser(t, ctx)
	inv := uuid.New()

	if _, err := repo.Credit(ctx, TopupInput{UserID: payer, Amount: 500_000}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Debit(ctx, DebitInput{UserID: payer, Amount: 150_000, Reason: ReasonDebitRegister, ReferenceID: &inv}); err != nil {
		t.Fatal(err)
	}

	// Dua admin menekan refund bersamaan → tepat satu yang mengkredit.
	var wg sync.WaitGroup
	results := make([]error, 4)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = repo.RefundDebit(ctx, inv, []byte(`{"note":"t"}`))
		}(i)
	}
	wg.Wait()
	okCount := 0
	for _, err := range results {
		switch {
		case err == nil:
			okCount++
		case !errors.Is(err, ErrAlreadyRefunded):
			t.Fatalf("error tak terduga: %v", err)
		}
	}
	if okCount != 1 {
		t.Fatalf("refund sukses %d kali, mau tepat 1", okCount)
	}
	b, err := repo.GetBalance(ctx, payer)
	if err != nil || b.Balance != 500_000 {
		t.Fatalf("saldo = %+v (%v), mau kembali 500000", b, err)
	}
	e, err := repo.FindByReference(ctx, inv, ReasonRefund)
	if err != nil || e.Delta != 150_000 || e.UserID != payer {
		t.Errorf("ledger refund = %+v (%v)", e, err)
	}

	if _, err := repo.RefundDebit(ctx, uuid.New(), nil); !errors.Is(err, ErrNoDebitForInvoice) {
		t.Errorf("invoice tanpa debit: %v, mau ErrNoDebitForInvoice", err)
	}
}
