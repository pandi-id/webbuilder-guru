package sites

import (
	"context"
	"strings"
	"time"
)

// DomainGrace — masa tenggang setelah expires_at: situs tetap tayang dan
// domain masih bisa diperpanjang biasa. Sesuaikan dengan kebijakan PANDI.
const DomainGrace = 30 * 24 * time.Hour

// DomainDropAfter — setelah ini domain hampir pasti sudah dilepas registry;
// Caddy berhenti menerbitkan sertifikat supaya kuota ACME tidak terbuang.
const DomainDropAfter = 60 * 24 * time.Hour

// hostVariants — host, tanpa www., dan dengan www. (sama dengan cek penangguhan).
func hostVariants(host string) []string {
	bare := strings.TrimPrefix(host, "www.")
	return []string{host, bare, "www." + bare}
}

// DomainExpiredForHost — host adalah domain yang didaftarkan lewat platform
// dan sudah lewat masa tenggang, atau registry menyatakannya habis/dihapus.
// Domain BYO punya siklusnya sendiri (site_byo_domains) dan tidak ikut.
func (r *Repo) DomainExpiredForHost(ctx context.Context, host string) (bool, error) {
	var expired bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM registered_domains
		     WHERE name = ANY($1)
		       AND (status IN ('expired', 'deleted')
		            OR expires_at < now() - make_interval(secs => $2)))`,
		hostVariants(host), DomainGrace.Seconds()).Scan(&expired)
	return expired, err
}
