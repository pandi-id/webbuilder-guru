package notifier

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/metrics"
)

// InvoiceExpirer — tandai expired invoice yang tidak dibayar, lalu pembelian
// domain yang menunggunya. Tanpa ini pembelian "menunggu pembayaran"
// selamanya, dan kode voucher/kuota promo yang dipakai checkout yang
// ditinggal tidak pernah bebas (pemakaian dihitung dari invoice aktif).
type InvoiceExpirer struct {
	expireInvoices  func(ctx context.Context, gatewayGrace, manualGrace time.Duration) ([]uuid.UUID, error)
	expirePurchases func(ctx context.Context) (int, error)
	cleanups        []func(ctx context.Context) error
	cfg             InvoiceExpiryConfig
}

// WithCleanup — tugas housekeeping ringan yang ikut jadwal sweeper
// (mis. buang Idempotency-Key lama).
func (e *InvoiceExpirer) WithCleanup(fn func(ctx context.Context) error) *InvoiceExpirer {
	e.cleanups = append(e.cleanups, fn)
	return e
}

type InvoiceExpiryConfig struct {
	Interval time.Duration // default 5 menit
	// GatewayGrace — tenggang setelah due_at untuk gateway online, menampung
	// webhook pelunasan yang terlambat. Default 1 jam.
	GatewayGrace time.Duration
	// ManualGrace — tenggang transfer bank manual (diverifikasi admin). Default 3 hari.
	ManualGrace time.Duration
}

func NewInvoiceExpirer(
	expireInvoices func(ctx context.Context, gatewayGrace, manualGrace time.Duration) ([]uuid.UUID, error),
	expirePurchases func(ctx context.Context) (int, error),
	cfg InvoiceExpiryConfig,
) *InvoiceExpirer {
	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Minute
	}
	if cfg.GatewayGrace <= 0 {
		cfg.GatewayGrace = time.Hour
	}
	if cfg.ManualGrace <= 0 {
		cfg.ManualGrace = 72 * time.Hour
	}
	return &InvoiceExpirer{expireInvoices: expireInvoices, expirePurchases: expirePurchases, cfg: cfg}
}

func (e *InvoiceExpirer) Run(ctx context.Context) {
	t := time.NewTicker(e.cfg.Interval)
	defer t.Stop()
	for {
		e.Sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Sweep — satu putaran; exported untuk test.
func (e *InvoiceExpirer) Sweep(ctx context.Context) {
	ids, err := e.expireInvoices(ctx, e.cfg.GatewayGrace, e.cfg.ManualGrace)
	if err != nil {
		slog.Error("invoice expiry: expire invoices gagal", "error", err)
	}
	// Selalu dijalankan: menyusul pembelian yang tertinggal di putaran lalu.
	n, perr := e.expirePurchases(ctx)
	if perr != nil {
		slog.Error("invoice expiry: expire purchases gagal", "error", perr)
	}
	for _, fn := range e.cleanups {
		if err := fn(ctx); err != nil {
			slog.Warn("invoice expiry: cleanup gagal", "error", err)
		}
	}
	if len(ids) > 0 || n > 0 {
		metrics.Default.CounterAdd("invoices_expired_total",
			"Invoice tak terbayar yang di-expire otomatis", nil, uint64(len(ids)))
		slog.Info("invoice expiry: selesai", "invoices", len(ids), "purchases", n)
	}
}
