// splitEmails — isi textarea (baris/koma/spasi) → daftar email; format
// divalidasi API supaya pesan salahnya satu sumber.
export function splitEmails(v: string): string[] {
  return v
    .split(/[\s,;]+/)
    .map((e) => e.trim().toLowerCase())
    .filter(Boolean);
}
