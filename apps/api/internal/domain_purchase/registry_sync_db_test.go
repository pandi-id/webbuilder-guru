package domain_purchase

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/registrar"
)

func TestSyncFromRegistry(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	user := makeUser(t, ctx)
	tag := uuid.NewString()[:8]
	renewed := "sr-renew-" + tag + ".id"    // diperpanjang langsung di registry
	gone := "sr-gone-" + tag + ".id"        // sudah dihapus registry (2303)
	redeem := "sr-redeem-" + tag + ".id"    // masa pemulihan
	flaky := "sr-flaky-" + tag + ".id"      // api-registry error sementara
	wrongRoute := "sr-route-" + tag + ".id" // 404 tanpa 2303 → bukan bukti hapus

	oldExp := time.Now().AddDate(0, 0, 10).UTC().Truncate(time.Second)
	newExp := oldExp.AddDate(1, 0, 0)
	for _, d := range []string{renewed, gone, redeem, flaky, wrongRoute} {
		if _, err := repo.UpsertDomain(ctx, Domain{UserID: user, Name: d, Status: "active", ExpiresAt: &oldExp}); err != nil {
			t.Fatal(err)
		}
	}
	p := &Purchase{UserID: user, RegistrarJobID: uuid.NewString(), Domain: renewed, Years: 1, Status: StatusActive, ExpiresAt: &oldExp}
	if err := repo.Create(ctx, p); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		info := func(st string, exp time.Time) {
			fmt.Fprintf(w, `{"data":{"domain":"x","status":[%q],"registrant":"WB1","expires_at":%q}}`, st, exp.Format(time.RFC3339))
		}
		switch {
		case strings.Contains(r.URL.Path, renewed):
			info("ok", newExp)
		case strings.Contains(r.URL.Path, gone):
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":{"code":"not_found","message":"provider: not found: epp_direct upstream error [2303 epp_2303]: Object does not exist"}}`)
		case strings.Contains(r.URL.Path, redeem):
			info("redemptionPeriod", oldExp)
		case strings.Contains(r.URL.Path, wrongRoute):
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":{"code":"not_found","message":"Cannot GET"}}`)
		default: // flaky + sisa data test lain
			w.WriteHeader(502)
			fmt.Fprint(w, `{"error":{"code":"bad_gateway","message":"epp down"}}`)
		}
	}))
	t.Cleanup(srv.Close)
	rc, err := registrar.New(registrar.Config{APIRegistryURL: srv.URL, APIRegistryHMACSecret: "test"})
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{repo: repo, registrar: rc}

	// Limit besar: DB test dipakai bersama, domain lain ikut antre.
	if _, err := h.SyncFromRegistry(ctx, 100000); err != nil {
		t.Fatal(err)
	}

	type row struct {
		status string
		exp    *time.Time
		regSt  []string
		synced *time.Time
	}
	get := func(name string) row {
		var r row
		if err := testPool.QueryRow(ctx, `SELECT status, expires_at, registry_statuses, last_synced_at
			FROM registered_domains WHERE name = $1`, name).Scan(&r.status, &r.exp, &r.regSt, &r.synced); err != nil {
			t.Fatal(err)
		}
		return r
	}

	if r := get(renewed); r.status != "active" || r.exp == nil || !r.exp.Equal(newExp) || r.synced == nil {
		t.Errorf("renewed: %+v, mau active exp=%v", r, newExp)
	}
	if got, _ := repo.GetByJobIDAny(ctx, p.RegistrarJobID); got.ExpiresAt == nil || !got.ExpiresAt.Equal(newExp) {
		t.Errorf("expires_at pembelian tidak ikut: %v", got.ExpiresAt)
	}
	if r := get(gone); r.status != "deleted" {
		t.Errorf("gone: %s, mau deleted", r.status)
	}
	if r := get(redeem); r.status != "expired" || len(r.regSt) != 1 || r.regSt[0] != "redemptionPeriod" {
		t.Errorf("redeem: %+v", r)
	}
	for _, d := range []string{flaky, wrongRoute} {
		if r := get(d); r.status != "active" || r.synced == nil || !r.exp.Equal(oldExp) {
			t.Errorf("%s: error sementara tidak boleh mengubah status: %+v", d, r)
		}
	}

	// Baru disinkron → tidak diambil lagi di batch berikutnya.
	due, err := repo.DomainsDueForSync(ctx, 100000)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range due {
		if strings.Contains(d, tag) {
			t.Errorf("%s masih antre padahal baru disinkron", d)
		}
	}
}
