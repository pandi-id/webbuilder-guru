package domain_purchase

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/webbuilder/api/internal/registrar"
)

// fakeRegistry — api-registry tiruan yang menjawab domain:info dengan
// registrant tertentu.
func fakeRegistry(t *testing.T, registrant string, exp time.Time) *registrar.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/info") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":{"domain":"x","status":["ok"],"registrant":%q,"expires_at":%q,"created_at":%q}}`,
			registrant, exp.Format(time.RFC3339), exp.AddDate(-1, 0, 0).Format(time.RFC3339))
	}))
	t.Cleanup(srv.Close)
	c, err := registrar.New(registrar.Config{APIRegistryURL: srv.URL, APIRegistryHMACSecret: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Dulu: B membeli domain milik A (EPP 2302), lalu Retry → domain:info
// sukses → B jadi pemilik (user_id ditimpa) dengan akses NS dan renew.
func TestSyncFromEPP_RejectsDomainRegisteredToOther(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	owner, attacker := makeUser(t, ctx), makeUser(t, ctx)
	domain := "milik-" + uuid.NewString()[:8] + ".id"
	exp := time.Now().AddDate(1, 0, 0).UTC().Truncate(time.Second)

	if _, err := repo.UpsertDomain(ctx, Domain{UserID: owner, Name: domain, Status: "active", ExpiresAt: &exp}); err != nil {
		t.Fatal(err)
	}
	job := &Purchase{UserID: attacker, RegistrarJobID: uuid.NewString(), Domain: domain, Years: 1, Status: StatusPendingProvisioning}
	if err := repo.Create(ctx, job); err != nil {
		t.Fatal(err)
	}

	h := &Handler{repo: repo, registrar: fakeRegistry(t, registrar.RegistrantHandle(owner), exp)}
	synced, err := h.syncFromEPPIfActive(ctx, job)
	if synced || !errors.Is(err, ErrRegisteredToOther) {
		t.Fatalf("synced=%v err=%v, mau ditolak ErrRegisteredToOther", synced, err)
	}
	d, err := repo.GetDomainByNameAdmin(ctx, domain)
	if err != nil || d.UserID != owner {
		t.Fatalf("pemilik domain berubah: %+v, %v", d, err)
	}

	// Registrant memang kontak pembeli → boleh disinkronkan (respons hilang).
	h.registrar = fakeRegistry(t, strings.ToUpper(registrar.RegistrantHandle(attacker)), exp)
	if synced, err := h.syncFromEPPIfActive(ctx, job); !synced || err != nil {
		t.Errorf("registrant pembeli harus tersinkron: synced=%v err=%v", synced, err)
	}
}

// expires_at di domain_purchases dulu tidak pernah terisi → email pengingat
// dan banner "akan expire" tidak pernah muncul.
func TestSyncPurchaseExpiry_CurrentOwnerRowsOnly(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	owner, previous := makeUser(t, ctx), makeUser(t, ctx)
	domain := "exp-" + uuid.NewString()[:8] + ".id"
	exp := time.Now().AddDate(0, 0, 20).UTC().Truncate(time.Second)

	rows := []*Purchase{
		{UserID: previous, Domain: domain, Kind: KindRegister},
		{UserID: owner, Domain: domain, Kind: KindRegister},
		{UserID: owner, Domain: domain, Kind: KindRenew},
	}
	for _, p := range rows {
		p.RegistrarJobID, p.Years, p.Status = uuid.NewString(), 1, StatusActive
		if err := repo.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.UpsertDomain(ctx, Domain{UserID: owner, Name: domain, Status: "active", ExpiresAt: &exp}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SyncPurchaseExpiry(ctx, domain); err != nil {
		t.Fatal(err)
	}
	for i, p := range rows {
		got, err := repo.GetByJobIDAny(ctx, p.RegistrarJobID)
		if err != nil {
			t.Fatal(err)
		}
		wantSet := p.UserID == owner
		if (got.ExpiresAt != nil) != wantSet || (wantSet && !got.ExpiresAt.Equal(exp)) {
			t.Errorf("baris %d (owner=%v): expires_at = %v", i, wantSet, got.ExpiresAt)
		}
	}
	due, err := repo.ListDueForExpiryNotice(ctx, 30*24*time.Hour, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range due {
		if d.Domain == domain {
			found = found || d.UserID == owner
			if d.UserID == previous {
				t.Error("pemilik lama tidak boleh menerima pengingat")
			}
		}
	}
	if !found {
		t.Error("pemilik saat ini harus masuk daftar pengingat")
	}
}

// Eksekusi ganda: yang kalah tidak boleh menurunkan pembelian aktif jadi gagal.
func TestMarkFailed_DoesNotDowngradeActive(t *testing.T) {
	repo := needsDB(t)
	ctx := context.Background()
	p := &Purchase{UserID: makeUser(t, ctx), RegistrarJobID: uuid.NewString(), Domain: "mf-" + uuid.NewString()[:8] + ".id", Years: 1, Status: StatusActive}
	if err := repo.Create(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := repo.MarkFailed(ctx, p.RegistrarJobID, "timeout"); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.GetByJobIDAny(ctx, p.RegistrarJobID)
	if got.Status != StatusActive {
		t.Errorf("status = %s, mau tetap active", got.Status)
	}
}

func TestExecuteFailed_InProgressIsNotFailure(t *testing.T) {
	h := &Handler{} // repo nil: jalur in_progress tidak boleh menyentuh DB
	err := h.executeFailed(context.Background(), nil, "job", "EPP renew",
		&registrar.APIError{Status: 409, Code: "in_progress", Msg: "masih diproses"})
	if !errors.Is(err, ErrExecuteInProgress) {
		t.Errorf("err = %v, mau ErrExecuteInProgress", err)
	}
}
