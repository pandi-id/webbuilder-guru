package registrar

import (
	"strings"

	"github.com/google/uuid"
)

// RegistrantHandle — handle kontak EPP yang dipakai api-registry untuk user
// ini sebagai registrant ("WB" + 14 karakter alfanumerik pertama UUID).
// WAJIB sama dengan deriveHandleFromExternalID di
// apps/api-registry/internal/epp/contact.go; dipakai untuk memastikan domain
// di registry memang didaftarkan atas nama user ini.
func RegistrantHandle(userID uuid.UUID) string {
	clean := strings.ReplaceAll(strings.ToLower(userID.String()), "-", "")
	return "WB" + clean[:14]
}
