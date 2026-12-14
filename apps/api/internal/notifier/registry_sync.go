package notifier

import (
	"context"
	"log/slog"
	"time"
)

// RegistrySync — menjalankan sinkron domain dengan registry per batch.
// Batch kecil + interval pendek: EPP diproses satu per satu di api-registry,
// jadi jangan memonopoli sesi untuk ribuan domain sekaligus.
type RegistrySync struct {
	sync     func(ctx context.Context, limit int) (int, error)
	interval time.Duration
	batch    int
}

func NewRegistrySync(sync func(ctx context.Context, limit int) (int, error), interval time.Duration, batch int) *RegistrySync {
	if interval <= 0 {
		interval = 10 * time.Minute
	}
	if batch <= 0 {
		batch = 40
	}
	return &RegistrySync{sync: sync, interval: interval, batch: batch}
}

func (r *RegistrySync) Run(ctx context.Context) {
	t := time.NewTicker(r.interval)
	defer t.Stop()
	for {
		if n, err := r.sync(ctx, r.batch); err != nil {
			slog.Error("registry sync: batch gagal", "synced", n, "error", err)
		} else if n > 0 {
			slog.Info("registry sync: batch selesai", "synced", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
