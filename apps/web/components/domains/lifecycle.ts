// Status domain yang ditampilkan ke user. `status` lokal saja tidak cukup:
// domain yang baru lewat tanggal expire masih "active" sampai masa tenggang
// habis (sites.DomainGrace di API, 30 hari) — situs tetap tayang selama itu.
export const DOMAIN_GRACE_DAYS = 30;

export type DomainLifecycle = {
  key: "active" | "grace" | "hold" | "expired" | "deleted" | "suspended" | "other";
  label: string;
  variant: "success" | "warning" | "destructive" | "secondary";
  // Perpanjangan tetap dicek ulang ke registry oleh API sebelum menagih.
  renewable: boolean;
  hint?: string;
};

const HOLD = ["clienthold", "serverhold"];
const IN_REDEMPTION = ["pendingdelete", "redemptionperiod"];

export function domainLifecycle(
  status: string,
  expiresAt?: string,
  registryStatuses?: string[],
  now: number = Date.now(),
): DomainLifecycle {
  const reg = (registryStatuses ?? []).map((s) => s.trim().toLowerCase());
  if (status === "deleted") {
    return {
      key: "deleted",
      label: "Dihapus registry",
      variant: "destructive",
      renewable: false,
      hint: "Domain sudah dihapus dari registry dan tidak bisa diperpanjang.",
    };
  }
  if (status === "suspended") {
    return { key: "suspended", label: "Ditangguhkan", variant: "destructive", renewable: true };
  }
  if (reg.some((s) => IN_REDEMPTION.includes(s))) {
    return {
      key: "expired",
      label: "Masa pemulihan",
      variant: "destructive",
      renewable: false,
      hint: "Domain dalam masa pemulihan di registry. Hubungi admin untuk memulihkannya.",
    };
  }
  const exp = expiresAt ? Date.parse(expiresAt) : NaN;
  const lapsedDays = Number.isFinite(exp) ? (now - exp) / 86_400_000 : -Infinity;
  if (status === "expired" || lapsedDays > DOMAIN_GRACE_DAYS) {
    return {
      key: "expired",
      label: "Kedaluwarsa",
      variant: "destructive",
      renewable: true,
      hint: "Situs tidak lagi tayang. Perpanjang domain agar situs kembali aktif.",
    };
  }
  if (lapsedDays > 0) {
    const left = Math.max(1, Math.ceil(DOMAIN_GRACE_DAYS - lapsedDays));
    return {
      key: "grace",
      label: "Masa tenggang",
      variant: "warning",
      renewable: true,
      hint: `Domain sudah lewat tanggal expire. Situs berhenti tayang dalam ${left} hari jika tidak diperpanjang.`,
    };
  }
  if (reg.some((s) => HOLD.includes(s))) {
    return {
      key: "hold",
      label: "Ditahan registry",
      variant: "warning",
      renewable: true,
      hint: "Registry menahan domain ini sehingga situs tidak bisa diakses. Hubungi admin.",
    };
  }
  if (status === "active") return { key: "active", label: "Aktif", variant: "success", renewable: true };
  return { key: "other", label: status, variant: "secondary", renewable: true };
}
