"use client";

// HomeMobileNav — dropdown nav sederhana untuk header marketing landing.
// Visible di mobile (<lg), tampil sebagai kartu solid di kanan atas
// (bukan drawer full-height). Tap link → auto-close.
//
// PENTING — pakai Portal ke document.body:
// Header pakai `backdrop-blur-xl` (backdrop-filter). Spec CSS: backdrop-filter
// bikin containing block baru → `position: fixed` di child-nya di-scope ke
// header, bukan viewport. Portal ke body escape ancestor containing block.

import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import Link from "next/link";
import { Menu, X } from "lucide-react";

type NavLink = { href: string; label: string };

const LINKS: NavLink[] = [
  { href: "#tentang", label: "Tentang" },
  { href: "#manfaat", label: "Manfaat" },
  { href: "#isi-website", label: "Isi Website" },
  { href: "#guru-bergabung", label: "Direktori Guru" },
  { href: "#mulai", label: "Cara Memulai" },
  { href: "/artikel", label: "Indonesia Hebat!" },
  { href: "/panduan-guru", label: "Dokumentasi" },
  { href: "/login", label: "Masuk" },
  { href: "/register", label: "Daftar Gratis" },
];

export function HomeMobileNav() {
  const [open, setOpen] = useState(false);
  const [mounted, setMounted] = useState(false);

  useEffect(() => {
    setMounted(true);
  }, []);

  // Close on Escape.
  useEffect(() => {
    if (!open) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label={open ? "Tutup menu" : "Buka menu"}
        aria-expanded={open}
        className="grid h-10 w-10 place-items-center rounded-full text-[#13201a] transition hover:bg-[#e7ece6] xl:hidden"
      >
        {open ? <X className="size-5" /> : <Menu className="size-5" />}
      </button>

      {mounted && open &&
        createPortal(
          <div className="xl:hidden">
            {/* Backdrop transparan untuk click-outside close */}
            <button
              type="button"
              aria-label="Tutup menu"
              onClick={() => setOpen(false)}
              className="fixed inset-0 z-[60] cursor-default"
            />
            {/* Dropdown card terang, mengambang di kanan atas */}
            <div
              role="menu"
              aria-orientation="vertical"
              className="fixed right-4 top-[68px] z-[70] w-56 overflow-hidden rounded-2xl border border-[#dde3dd] bg-white shadow-[0_20px_50px_-20px_rgba(19,32,26,0.45)]"
            >
              <nav className="grid gap-0.5 p-2">
                {LINKS.map((l) => (
                  <Link
                    key={l.href}
                    href={l.href}
                    role="menuitem"
                    onClick={() => setOpen(false)}
                    className="rounded-xl px-3.5 py-2.5 text-[14px] font-medium text-[#13201a] transition hover:bg-[#eef2ed]"
                  >
                    {l.label}
                  </Link>
                ))}
              </nav>
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}
