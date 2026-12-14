package domain_purchase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/webbuilder/api/internal/registrar"
)

// maxRegistrationYears — kebijakan registry: exDate tidak boleh lebih dari 10
// tahun dari hari ini. Registry menolak (2306) setelah user telanjur membayar.
const maxRegistrationYears = 10

// renewBlockingStatuses — status EPP yang membuat domain:renew pasti ditolak
// registry. Dicek sebelum menagih supaya user tidak membayar perpanjangan
// yang tidak bisa dijalankan.
var renewBlockingStatuses = map[string]string{
	"pendingdelete":         "Domain sedang dalam proses penghapusan di registry dan tidak bisa diperpanjang.",
	"redemptionperiod":      "Domain sudah melewati masa aktif dan masuk masa pemulihan. Hubungi admin untuk memulihkannya.",
	"serverrenewprohibited": "Registry memblokir perpanjangan domain ini. Hubungi admin.",
	"clientrenewprohibited": "Perpanjangan domain ini sedang dikunci. Hubungi admin.",
	"pendingtransfer":       "Domain sedang dalam proses transfer dan tidak bisa diperpanjang sekarang.",
}

// renewEligibility — "" kalau boleh diperpanjang; selain itu pesan user-facing.
func renewEligibility(info *registrar.DomainInfo, years int, now time.Time) string {
	for _, st := range info.Status {
		if msg, ok := renewBlockingStatuses[strings.ToLower(strings.TrimSpace(st))]; ok {
			return msg
		}
	}
	if info.ExpiresAt.IsZero() {
		return "Tanggal kedaluwarsa domain di registry tidak diketahui. Hubungi admin."
	}
	limit := now.AddDate(maxRegistrationYears, 0, 0)
	if info.ExpiresAt.AddDate(years, 0, 0).After(limit) {
		maxYears := 0
		for y := 1; y <= maxRegistrationYears; y++ {
			if !info.ExpiresAt.AddDate(y, 0, 0).After(limit) {
				maxYears = y
			}
		}
		if maxYears == 0 {
			return fmt.Sprintf("Masa aktif domain sudah maksimal (%d tahun ke depan).", maxRegistrationYears)
		}
		return fmt.Sprintf("Masa aktif maksimal %d tahun ke depan. Domain ini berlaku sampai %s, jadi bisa diperpanjang paling banyak %d tahun.",
			maxRegistrationYears, info.ExpiresAt.In(wib).Format("2 Jan 2006"), maxYears)
	}
	return ""
}

// checkRenewEligible — 0 kalau boleh; selain itu status HTTP + pesan.
// Registry tidak bisa dihubungi = tolak, karena renew-nya pun akan gagal
// setelah user membayar.
func (h *Handler) checkRenewEligible(ctx context.Context, domain string, years int) (int, string) {
	info, err := h.registrar.InfoDomain(ctx, domain)
	if err != nil || info == nil {
		return 503, "Status domain di registry tidak bisa diperiksa saat ini. Coba lagi beberapa saat lagi."
	}
	if msg := renewEligibility(info, years, time.Now()); msg != "" {
		return 409, msg
	}
	return 0, ""
}
