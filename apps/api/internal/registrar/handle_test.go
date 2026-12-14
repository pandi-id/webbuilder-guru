package registrar

import (
	"testing"

	"github.com/google/uuid"
)

// Vektor yang sama dengan api-registry: "WB" + 14 alfanumerik pertama UUID.
func TestRegistrantHandle(t *testing.T) {
	got := RegistrantHandle(uuid.MustParse("6D1F0C4E-6A55-4F1E-9A51-6C0DE0000001"))
	if got != "WB6d1f0c4e6a554f" {
		t.Errorf("handle = %q", got)
	}
}
