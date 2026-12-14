package domain_purchase

import (
	"testing"
	"time"

	"github.com/webbuilder/api/internal/registrar"
)

func TestRegistryDerivedStatus(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name   string
		info   registrar.DomainInfo
		expect string
	}{
		{"aktif", registrar.DomainInfo{Status: []string{"ok"}, ExpiresAt: now.AddDate(0, 3, 0)}, "active"},
		{"baru lewat, masih tenggang", registrar.DomainInfo{Status: []string{"ok"}, ExpiresAt: now.AddDate(0, 0, -5)}, "active"},
		{"lewat tenggang", registrar.DomainInfo{Status: []string{"ok"}, ExpiresAt: now.AddDate(0, 0, -45)}, "expired"},
		{"redemption", registrar.DomainInfo{Status: []string{"redemptionPeriod"}, ExpiresAt: now}, "expired"},
		{"pendingDelete", registrar.DomainInfo{Status: []string{" PendingDelete "}}, "expired"},
		// Hold tetap "active": registry_statuses yang menampilkannya.
		{"hold", registrar.DomainInfo{Status: []string{"clientHold"}, ExpiresAt: now.AddDate(1, 0, 0)}, "active"},
	}
	for _, c := range cases {
		if got := registryDerivedStatus(&c.info, now); got != c.expect {
			t.Errorf("%s: %s, mau %s", c.name, got, c.expect)
		}
	}
}

func TestObjectDoesNotExist_Only2303(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{&registrar.APIError{Status: 404, Code: "not_found", Msg: "provider: not found: epp_direct upstream error [2303 epp_2303]: Object does not exist"}, true},
		{&registrar.APIError{Status: 404, Code: "not_found", Msg: "Cannot GET /v1/domains/x/info"}, false},
		{&registrar.APIError{Status: 502, Msg: "2303"}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := objectDoesNotExist(c.err); got != c.want {
			t.Errorf("%v: %v, mau %v", c.err, got, c.want)
		}
	}
}
