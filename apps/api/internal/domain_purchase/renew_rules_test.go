package domain_purchase

import (
	"strings"
	"testing"
	"time"

	"github.com/webbuilder/api/internal/registrar"
)

func TestRenewEligibility(t *testing.T) {
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	in := func(exp time.Time, status ...string) *registrar.DomainInfo {
		return &registrar.DomainInfo{ExpiresAt: exp, Status: status}
	}
	cases := []struct {
		name  string
		info  *registrar.DomainInfo
		years int
		want  string // substring; "" = boleh
	}{
		{"normal", in(now.AddDate(1, 0, 0), "ok"), 1, ""},
		{"pas 10 tahun", in(now.AddDate(1, 0, 0)), 9, ""},
		{"lewat 10 tahun", in(now.AddDate(1, 0, 0)), 10, "paling banyak 9 tahun"},
		{"sudah maksimal", in(now.AddDate(10, 0, 0)), 1, "sudah maksimal"},
		{"pendingDelete", in(now.AddDate(0, 0, -40), "pendingDelete"), 1, "penghapusan"},
		{"redemption", in(now.AddDate(0, 0, -35), "redemptionPeriod"), 1, "masa pemulihan"},
		{"renew dikunci", in(now.AddDate(1, 0, 0), "clientRenewProhibited"), 1, "dikunci"},
		{"tanpa exDate", in(time.Time{}), 1, "tidak diketahui"},
	}
	for _, tc := range cases {
		got := renewEligibility(tc.info, tc.years, now)
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q, mau mengandung %q", tc.name, got, tc.want)
		}
	}
}
