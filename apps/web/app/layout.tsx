//@ts-ignore
import "./globals.css";
import type { Metadata } from "next";
import { Toaster } from "sonner";

export const metadata: Metadata = {
  metadataBase: new URL("https://literanesia.id"),
  title: "Literanesia",
  description:
    "Situs pribadi ber-domain .id untuk penulis dan penggiat literasi. Terbitkan esai, cerpen, dan catatan baca tanpa coding.",
  openGraph: {
    siteName: "Literanesia",
    images: ["/literanesia/buku-terbuka.jpg"],
  },
};

// Force dynamic rendering app-wide — dashboard is per-user auth, zero SSG
// benefit. Required so middleware CSP nonce gets injected into Next.js
// inline bootstrap/RSC/hydration scripts (SSG bakes HTML at build-time
// without per-request nonce → CSP blocks everything).
export const dynamic = "force-dynamic";

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="id">
      <body>
        {children}
        <Toaster richColors closeButton position="top-right" />
      </body>
    </html>
  );
}
