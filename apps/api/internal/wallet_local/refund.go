package wallet_local

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

var (
	ErrAlreadyRefunded   = errors.New("debit untuk invoice ini sudah dikembalikan")
	ErrNoDebitForInvoice = errors.New("tidak ada debit wallet untuk invoice ini")
)

// RefundDebit — kembalikan debit wallet sebuah invoice ke pembayarnya (bisa
// reseller yang membayar untuk klien, bukan pemilik invoice). Idempotent per
// invoice: klik ganda / retry admin tidak mengkredit dua kali.
func (r *Repo) RefundDebit(ctx context.Context, invoiceID uuid.UUID, metadata []byte) (*LedgerEntry, error) {
	if len(metadata) == 0 {
		metadata = []byte(`{}`)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Serialisasi per invoice; cek "sudah refund" di bawah jadi bebas race.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('wallet_refund:' || $1::text))`, invoiceID); err != nil {
		return nil, err
	}
	var refunded bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM wallet_ledger WHERE reference_id = $1 AND reason = $2)`,
		invoiceID, ReasonRefund).Scan(&refunded); err != nil {
		return nil, err
	}
	if refunded {
		return nil, ErrAlreadyRefunded
	}

	// Satu invoice = satu pembayar; dua pembayar berarti data aneh → jangan tebak.
	rows, err := tx.Query(ctx, `
		SELECT user_id, -SUM(delta)::bigint FROM wallet_ledger
		 WHERE reference_id = $1 AND delta < 0 AND reason IN ($2, $3)
		 GROUP BY user_id`, invoiceID, ReasonDebitRegister, ReasonDebitRenew)
	if err != nil {
		return nil, err
	}
	var payer uuid.UUID
	var amount int64
	n := 0
	for rows.Next() {
		if err := rows.Scan(&payer, &amount); err != nil {
			rows.Close()
			return nil, err
		}
		n++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if n == 0 || amount <= 0 {
		return nil, ErrNoDebitForInvoice
	}
	if n > 1 {
		return nil, errors.New("debit invoice ini berasal dari lebih dari satu wallet; refund manual")
	}

	var newBalance int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO wallet_balances (user_id, balance, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id) DO UPDATE SET
		    balance = wallet_balances.balance + EXCLUDED.balance,
		    updated_at = now()
		RETURNING balance`, payer, amount).Scan(&newBalance); err != nil {
		return nil, err
	}
	ref := invoiceID
	entry, err := insertLedger(ctx, tx, payer, amount, ReasonRefund, &ref, newBalance, metadata)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return entry, nil
}
