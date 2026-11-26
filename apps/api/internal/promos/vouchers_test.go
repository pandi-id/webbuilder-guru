package promos

import (
	"regexp"
	"testing"
)

func TestNewVoucherCode_Format(t *testing.T) {
	re := regexp.MustCompile(`^GURU-[` + voucherAlphabet + `]{4}-[` + voucherAlphabet + `]{4}$`)
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		c, err := newVoucherCode("GURU")
		if err != nil {
			t.Fatal(err)
		}
		if !re.MatchString(c) {
			t.Fatalf("format %q", c)
		}
		seen[c] = true
	}
	if len(seen) < 499 {
		t.Errorf("terlalu banyak kode kembar: %d unik dari 500", len(seen))
	}
}

func TestCSVSafe(t *testing.T) {
	for in, want := range map[string]string{
		"=HYPERLINK(1)": "'=HYPERLINK(1)", "+62812": "'+62812", "guru@x.id": "guru@x.id", "": "",
	} {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestEmailAllowed(t *testing.T) {
	allowed := []string{"@upi.edu", "Budi@Gmail.com"}
	for email, want := range map[string]bool{
		"ani@upi.edu": true, "ANI@UPI.EDU": true, "budi@gmail.com": true,
		"ani@student.upi.edu": false, // subdomain harus didaftarkan sendiri
		"ani@upi.edu.evil.com": false, "dodi@gmail.com": false, "": false,
	} {
		if got := EmailAllowed(email, allowed); got != want {
			t.Errorf("EmailAllowed(%q) = %v, mau %v", email, got, want)
		}
	}
}

func TestNormalizeEmails(t *testing.T) {
	got, msg := normalizeEmails([]string{" Ani@UPI.edu ", "ani@upi.edu", "", "@sch.id"}, true)
	if msg != "" || len(got) != 2 || got[0] != "ani@upi.edu" || got[1] != "@sch.id" {
		t.Errorf("got %v, msg %q", got, msg)
	}
	if _, msg := normalizeEmails([]string{"@sch.id"}, false); msg == "" {
		t.Error("kode per email tidak boleh menerima entri domain")
	}
	if _, msg := normalizeEmails([]string{"bukan-email"}, true); msg == "" {
		t.Error("format salah harus ditolak")
	}
}
