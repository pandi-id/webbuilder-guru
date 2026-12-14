package domain_purchase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/webbuilder/api/internal/metrics"
	"github.com/webbuilder/api/internal/registrar"
	"github.com/webbuilder/api/internal/sites"
)

const metricRegistrySync = "domain_registry_sync_total"

// DomainsDueForSync — domain yang perlu dibandingkan ulang dengan registry:
// yang mendekati/lewat kedaluwarsa tiap hari, sisanya tiap minggu.
func (r *Repo) DomainsDueForSync(ctx context.Context, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT name FROM registered_domains
		 WHERE status IN ('active', 'expired')
		   AND (last_synced_at IS NULL
		        OR last_synced_at < now() - CASE
		               WHEN expires_at IS NULL OR expires_at < now() + interval '45 days'
		               THEN interval '1 day' ELSE interval '7 days' END)
		 ORDER BY last_synced_at NULLS FIRST,
		          -- Yang tampak sudah lewat duluan: expires_at lokal bisa hanya
		          -- perkiraan, dan situsnya 410 sampai dikoreksi registry.
		          expires_at ASC NULLS FIRST
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// ApplyRegistrySync — simpan hasil domain:info. expiresAt nil = tidak diubah.
func (r *Repo) ApplyRegistrySync(ctx context.Context, name string, expiresAt *time.Time, registryStatuses []string, status string) error {
	if registryStatuses == nil {
		registryStatuses = []string{}
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE registered_domains
		   SET expires_at = COALESCE($2, expires_at),
		       registry_statuses = $3,
		       status = $4,
		       last_synced_at = now(),
		       updated_at = now()
		 WHERE name = $1`, name, expiresAt, registryStatuses, status)
	return err
}

// MarkSyncAttempt — sinkron gagal sementara: tunda ke jadwal berikutnya
// supaya satu domain bermasalah tidak menahan antrean.
func (r *Repo) MarkSyncAttempt(ctx context.Context, name string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE registered_domains SET last_synced_at = now() WHERE name = $1`, name)
	return err
}

// registryDerivedStatus — status lokal dari domain:info. "expired" juga
// mencakup masa pemulihan/penghapusan di registry walau exDate belum lewat
// tenggang lokal.
func registryDerivedStatus(info *registrar.DomainInfo, now time.Time) string {
	for _, st := range info.Status {
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "pendingdelete", "redemptionperiod":
			return "expired"
		}
	}
	if !info.ExpiresAt.IsZero() && info.ExpiresAt.Before(now.Add(-sites.DomainGrace)) {
		return "expired"
	}
	return "active"
}

// objectDoesNotExist — hanya jawaban EPP 2303 yang boleh menandai domain
// "deleted"; 404 lain (salah rute, dsb.) bisa mematikan situs yang sehat.
func objectDoesNotExist(err error) bool {
	var apiErr *registrar.APIError
	return errors.As(err, &apiErr) && apiErr.Status == 404 && strings.Contains(apiErr.Msg, "2303")
}

// SyncFromRegistry — satu batch sinkron. Menangkap perpanjangan langsung di
// registry/auto-renew, penghapusan, dan status hold yang sebelumnya tidak
// pernah terlihat (notifier & dashboard memakai data lokal).
func (h *Handler) SyncFromRegistry(ctx context.Context, limit int) (int, error) {
	if h.registrar == nil || !h.registrar.UsesAPIRegistry() {
		return 0, nil
	}
	names, err := h.repo.DomainsDueForSync(ctx, limit)
	if err != nil {
		return 0, err
	}
	synced := 0
	for _, name := range names {
		if ctx.Err() != nil {
			return synced, ctx.Err()
		}
		info, err := h.registrar.InfoDomain(ctx, name)
		result := "synced"
		switch {
		case err == nil && info != nil:
			var exp *time.Time
			if !info.ExpiresAt.IsZero() {
				e := info.ExpiresAt
				exp = &e
			}
			if err := h.repo.ApplyRegistrySync(ctx, name, exp, info.Status, registryDerivedStatus(info, time.Now())); err != nil {
				return synced, err
			}
			if err := h.repo.SyncPurchaseExpiry(ctx, name); err != nil {
				slog.Warn("registry sync: sync expiry pembelian gagal", "domain", name, "error", err)
			}
			synced++
		case objectDoesNotExist(err):
			result = "deleted"
			if err := h.repo.ApplyRegistrySync(ctx, name, nil, nil, "deleted"); err != nil {
				return synced, err
			}
			synced++
		default:
			result = "error"
			slog.Warn("registry sync: domain:info gagal", "domain", name, "error", err)
			if err := h.repo.MarkSyncAttempt(ctx, name); err != nil {
				return synced, err
			}
		}
		metrics.Default.CounterInc(metricRegistrySync, "Sinkron domain dengan registry",
			map[string]string{"result": result})
	}
	return synced, nil
}
