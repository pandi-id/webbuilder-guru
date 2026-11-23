package domain_purchase

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// SLD length policy untuk zone .id:
//   - Direct SLD (1 label sebelum .id, mis. "nike.id"): min 5 karakter
//   - Second-level (2+ label sebelum .id, mis. "ab.co.id"): SLD min 3 karakter
//
// Alasan: nama pendek seperti "abc.id" / "ab.co.id" biasanya **domain premium**
// yang punya harga khusus di registry PANDI (jauh di atas harga standard).
// Platform catalog hanya support satu tier harga per TLD, jadi kalau user
// bisa beli domain premium dengan harga biasa, kita rugi margin / bentrok
// dengan registry billing. Blokir di sini sebagai safeguard business.
//
// Rule hanya berlaku untuk .id (regulasi PANDI punya definisi premium
// terjelas). TLD lain tidak di-restrict di sini.
const (
	minSLDDirectID  = 5 // "nike" boleh di "nike.id"? → 4 char, BLOCK
	minSLDSecondLvl = 3 // "ab" di "ab.co.id"? → 2 char, BLOCK
)

// validateDomainLength — enforce SLD length policy untuk .id zones. Return
// error user-facing kalau SLD terlalu pendek. Dipakai di:
//   - Purchase (handler.go) — gate sebelum invoice + payment
//   - checkDomain (handler.go) — skip EPP call + mark unavailable di grid
//
// Input: FQDN lowercase, misal "nike.id", "abc.co.id", "nike.my.id".
// Return nil kalau lolos (TLD non-id juga dianggap lolos di sini).
func validateDomainLength(fqdn string) error {
	parts := strings.Split(strings.ToLower(fqdn), ".")
	if len(parts) < 2 {
		return nil // bentuk invalid lain — handled oleh validator FQDN upstream
	}
	// Enforce hanya untuk .id (regulasi PANDI).
	if parts[len(parts)-1] != "id" {
		return nil
	}
	sld := parts[0]
	// Count characters, not bytes: "日本" is 6 bytes but a 2-letter name.
	n := utf8.RuneCountInString(sld)
	if len(parts) == 2 {
		// Direct SLD: "sld.id"
		if n < minSLDDirectID {
			return fmt.Errorf(
				"domain .id langsung minimal %d karakter — '%s.id' adalah domain premium yang belum didukung platform",
				minSLDDirectID, sld,
			)
		}
		return nil
	}
	// Second-level: "sld.co.id", "sld.ac.id", "sld.sch.id", "sld.my.id", dsb.
	if n < minSLDSecondLvl {
		suffix := strings.Join(parts[1:], ".")
		return fmt.Errorf(
			"domain %s minimal %d karakter — '%s.%s' adalah domain premium yang belum didukung platform",
			suffix, minSLDSecondLvl, sld, suffix,
		)
	}
	return nil
}

var ldhLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

var errIDNUnsupported = errors.New(
	"nama domain dengan huruf non-Latin (IDN) belum didukung — gunakan huruf a–z, angka, dan tanda hubung (-)")

// validateDomainSyntax — setiap label wajib huruf a–z, angka, dan tanda
// hubung (bukan di awal/akhir). Harus jalan SEBELUM validateDomainLength:
// tanpa ini "日本.id" atau "xn--wgv71a.id" (2 karakter) lolos cek premium,
// dan nama berspasi baru ditolak registry setelah user membayar.
// Input sudah lowercase; boleh SLD saja ("sekolahku") atau FQDN.
func validateDomainSyntax(name string) error {
	for _, label := range strings.Split(name, ".") {
		// "--" di posisi 3-4 dicadangkan untuk IDN (xn--) — RFC 5891 §4.2.3.1.
		if len(label) >= 4 && label[2:4] == "--" {
			return errIDNUnsupported
		}
		if ldhLabel.MatchString(label) {
			continue
		}
		for i := 0; i < len(label); i++ {
			if label[i] >= utf8.RuneSelf {
				return errIDNUnsupported
			}
		}
		return fmt.Errorf(
			"'%s' tidak bisa dipakai: nama domain hanya boleh huruf a–z, angka, dan tanda hubung (-), tanpa spasi, dan tidak diawali/diakhiri tanda hubung",
			name,
		)
	}
	return nil
}
