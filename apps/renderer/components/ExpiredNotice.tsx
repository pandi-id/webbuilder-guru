// Tampil di semua rute situs yang domainnya lewat masa tenggang atau sudah
// dihapus registry. Pengunjung tidak perlu tahu detail tagihan; pemilik
// memperpanjang lewat dashboard.

export function ExpiredNotice({ host }: { host: string }) {
  return (
    <main
      style={{
        minHeight: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: "2rem",
        background: "#f8fafc",
        color: "#0f172a",
        fontFamily: "system-ui, -apple-system, sans-serif",
      }}
    >
      <div style={{ maxWidth: "28rem", textAlign: "center" }}>
        <div
          aria-hidden="true"
          style={{
            width: "3.5rem",
            height: "3.5rem",
            margin: "0 auto 1.25rem",
            borderRadius: "999px",
            background: "#fffbeb",
            display: "grid",
            placeItems: "center",
            fontSize: "1.5rem",
          }}
        >
          ⏱
        </div>
        <h1 style={{ fontSize: "1.5rem", fontWeight: 700, margin: 0 }}>
          Domain ini sudah tidak aktif
        </h1>
        <p style={{ marginTop: "0.75rem", lineHeight: 1.6, color: "#475569" }}>
          Masa aktif domain <strong>{host}</strong> sudah berakhir, jadi situsnya
          tidak dapat ditampilkan. Jika Anda pemilik situs ini, perpanjang
          domain melalui dashboard agar situs kembali tayang.
        </p>
      </div>
    </main>
  );
}
