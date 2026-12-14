import type { Metadata } from "next";
import Link from "next/link";
import { EB_Garamond, Geist } from "next/font/google";
import {
  ArrowRight,
  BookOpen,
  Compass,
  FileText,
  Globe2,
  GraduationCap,
  Info,
  LayoutTemplate,
  Library,
  Lock,
  MonitorSmartphone,
  Network,
  PenLine,
  ShieldCheck,
  Sparkles,
  User,
  Users,
} from "lucide-react";
import { HomeNavAuth } from "@/components/HomeNavAuth";
import { HomeMobileNav } from "@/components/HomeMobileNav";
import { HomeArticlesSection } from "@/components/HomeArticlesSection";
import { HomeGuruDirectory } from "@/components/HomeGuruDirectory";
import { IsiWebsitePreview } from "@/components/IsiWebsitePreview";
import { RuangPromosiCarousel } from "@/components/RuangPromosiCarousel";
import { Button } from "@/components/ui/button";

// Landing Literanesia (literanesia.id). Isi & alur sama dengan landing
// kubaca.id (Rumah Digital Guru); yang diganti hanya tampilan: header terang,
// serif editorial (EB Garamond) untuk judul, satu aksen hijau hutan #1d5c45.
// Aksen dipasang lewat --primary di <main> supaya shadcn Button ikut; serif
// diekspos sebagai --font-lit-serif untuk komponen landing (direktori, artikel).
// Foto: Unsplash (via picsum, disimpan lokal di /public/literanesia).

const serif = EB_Garamond({
  subsets: ["latin"],
  weight: ["500", "600"],
  style: ["normal", "italic"],
  variable: "--font-lit-serif",
});
const sans = Geist({ subsets: ["latin"] });

export const metadata: Metadata = {
  title: "Literanesia | Rumah Digital untuk Guru Indonesia",
  description:
    "Ruang pribadi bagi guru untuk membangun identitas digital, mendokumentasikan pengetahuan, dan menampilkan karya profesional dengan website .id.",
};

const navLinks = [
  { href: "#tentang", label: "Tentang" },
  { href: "#manfaat", label: "Manfaat" },
  { href: "#isi-website", label: "Isi Website" },
  { href: "#guru-bergabung", label: "Direktori Guru" },
  { href: "#mulai", label: "Cara Memulai" },
  { href: "/artikel", label: "Indonesia Hebat!" },
  { href: "/panduan-guru", label: "Dokumentasi" },
];

const pillars = [
  {
    icon: User,
    title: "Identitas Digital Pribadi",
    desc: "Alamat website .id yang mewakili diri guru, bukan hanya profil di platform milik orang lain.",
  },
  {
    icon: PenLine,
    title: "Rekam Jejak Pengetahuan",
    desc: "Tulisan, materi, refleksi, dan dokumentasi kelas tersimpan rapi sebagai arsip yang bisa dibaca ulang.",
  },
  {
    icon: LayoutTemplate,
    title: "Etalase Profesional",
    desc: "Karya, keahlian, dan pengalaman ditampilkan dalam satu ruang yang mudah dibagikan ke kolega maupun institusi.",
  },
  {
    icon: Library,
    title: "Knowledge Hub",
    desc: "Kumpulan pengetahuan guru se-Indonesia yang terhubung, memperkaya wawasan bersama dan konteks lokal.",
  },
];

const benefits = [
  {
    icon: ShieldCheck,
    title: "Membangun reputasi profesional",
    desc: "Karya, pengalaman, dan bidang keahlian jadi lebih mudah dikenali lewat kanal pribadi guru.",
  },
  {
    icon: BookOpen,
    title: "Menyimpan praktik baik & pengalaman",
    desc: "Pengetahuan dari kelas bisa dituangkan ke tulisan, materi, refleksi, dokumentasi, atau video.",
  },
  {
    icon: Users,
    title: "Membangun interaksi dengan pembaca",
    desc: "Website jadi saluran hubungan guru dengan siswa, orang tua, guru lain, dan pembaca yang lebih luas.",
  },
  {
    icon: Compass,
    title: "Membuka peluang pengembangan profesi",
    desc: "Etalase karya dan keahlian yang memperluas jaringan dan kemungkinan pengembangan profesional.",
  },
];

const ownership = [
  {
    icon: Sparkles,
    title: "Domain .id sendiri",
    desc: "Alamat pribadi guru, bukan sub-path platform. Identitas tetap milik guru meski platform berubah.",
  },
  {
    icon: BookOpen,
    title: "Konten yang terus dapat dikembangkan",
    desc: "Tulisan, materi, dan karya dapat ditambah, disunting, atau diarsip kapan saja tanpa batasan format.",
  },
  {
    icon: Lock,
    title: "Tidak terkunci pada satu layanan",
    desc: "Export ke file statis. Konten guru dapat dipindah ke hosting apa pun tanpa kehilangan.",
  },
];

const steps = [
  {
    label: "Identitas",
    title: "Buat identitas Anda",
    desc: "Siapkan profil dan alamat website pribadi yang mewakili diri serta bidang yang Anda tekuni.",
  },
  {
    label: "Tampilan",
    title: "Pilih tampilan",
    desc: "Gunakan template ringan, mudah dipahami, dan nyaman dibuka dari desktop maupun ponsel.",
  },
  {
    label: "Cerita",
    title: "Mulai bercerita",
    desc: "Isi website dengan cerita, bacaan, inspirasi, pengalaman, karya, dan bidang yang Anda kuasai.",
  },
];

const journey = [
  { icon: GraduationCap, title: "Guru", desc: "Sumber pengalaman dan pengetahuan." },
  { icon: MonitorSmartphone, title: "Website Pribadi", desc: "Rumah digital yang dimiliki guru." },
  { icon: FileText, title: "Pengetahuan Guru", tags: ["Tulisan", "Pengalaman", "Praktik Baik", "Materi"] },
  { icon: Network, title: "Knowledge Hub", desc: "Pengetahuan terhubung dan terus tumbuh." },
  { icon: Globe2, title: "Pengetahuan Indonesia", desc: "Ekosistem pengetahuan yang berakar pada pengalaman guru Indonesia.", outcome: true },
];

const rubrics = ["Ceritaku", "Bacaanku", "Inspirasiku", "Bangsaku", "Peradaban", "Forum Diskusi"];

const ink = "text-[#13201a]";
const muted = "text-[#4b5a52]";
const eyebrow = "text-sm font-medium text-[#1d5c45]";
const h2 = `${serif.className} text-4xl font-medium leading-[1.1] tracking-[-0.015em] md:text-5xl`;
const primaryCta = "h-12 gap-2 rounded-full px-7 text-[15px] shadow-[0_12px_28px_-12px_rgba(29,92,69,.7)] transition-transform hover:-translate-y-0.5 active:scale-[0.98]";
const secondaryCta = "h-12 rounded-full border-[#cfd8d1] bg-white px-6 text-[15px] text-[#13201a] hover:bg-[#eef3ef]";

export default function Home() {
  return (
    <main
      className={`${sans.className} ${serif.variable} min-h-[100dvh] bg-[#f7f8f5] ${ink}`}
      style={{ ["--primary" as string]: "158 52% 24%", ["--ring" as string]: "158 52% 24%" }}
    >
      <header className="sticky top-0 z-40 border-b border-[#dde3dd] bg-[#f7f8f5]/90 backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-5 px-4 sm:px-6">
          <Link href="/" className="flex shrink-0 items-center gap-2.5" aria-label="Literanesia, beranda">
            <span className={`${serif.className} grid size-8 place-items-center rounded-full bg-[#1d5c45] text-lg font-semibold italic text-[#f7f8f5]`}>
              L
            </span>
            <span className={`${serif.className} text-[1.35rem] font-semibold tracking-tight`}>Literanesia</span>
          </Link>
          <nav className="hidden items-center gap-5 text-[13.5px] font-medium xl:flex">
            {navLinks.map((l) => (
              <Link key={l.href} href={l.href} className={`${muted} whitespace-nowrap transition-colors hover:text-[#13201a]`}>
                {l.label}
              </Link>
            ))}
          </nav>
          <div className="flex items-center gap-2">
            <div className="hidden items-center gap-2 sm:flex">
              <HomeNavAuth />
            </div>
            <HomeMobileNav />
          </div>
        </div>
      </header>

      {/* Hero */}
      <section id="top" className="mx-auto max-w-6xl px-4 pt-14 sm:px-6 md:pt-20">
        <div className="grid items-center gap-14 lg:grid-cols-[1.1fr_1fr]">
          <div>
            <p className={`lit-rise ${eyebrow}`} style={{ ["--i" as string]: 0 }}>Program guru Indonesia</p>
            <h1
              className={`${serif.className} lit-rise mt-4 text-[2.6rem] font-medium leading-[1.08] tracking-[-0.02em] sm:text-[3.4rem] lg:text-[3.75rem]`}
              style={{ ["--i" as string]: 1 }}
            >
              Rumah Digital untuk <em className="italic text-[#1d5c45]">Guru Indonesia</em>
            </h1>
            <p className={`lit-rise mt-6 max-w-xl text-lg leading-relaxed ${muted}`} style={{ ["--i" as string]: 2 }}>
              Ruang pribadi bagi guru untuk membangun identitas digital, mendokumentasikan pengetahuan, dan menampilkan karya profesional. Website .id yang tetap menjadi milik guru.
            </p>
            <div className="lit-rise mt-9 flex flex-wrap gap-3" style={{ ["--i" as string]: 3 }}>
              <Button asChild size="lg" className={primaryCta}>
                <Link href="/register">
                  Daftar Sekarang
                  <ArrowRight />
                </Link>
              </Button>
              <Button asChild size="lg" variant="outline" className={secondaryCta}>
                <Link href="#tentang">Pelajari lebih dahulu</Link>
              </Button>
            </div>
          </div>

          {/* Visual: foto + pratinjau website guru + rubrik */}
          <div className="lit-rise relative pb-10 sm:pb-16" style={{ ["--i" as string]: 2 }}>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src="/literanesia/buku-terbuka.jpg"
              alt="Buku terbuka di atas meja kayu"
              width={1400}
              height={1050}
              fetchPriority="high"
              decoding="async"
              className="aspect-[4/3] w-full rounded-2xl object-cover shadow-[0_30px_60px_-30px_rgba(19,32,26,.45)]"
            />
            <div className="absolute -bottom-2 left-3 right-3 overflow-hidden rounded-2xl border border-[#dde3dd] bg-white shadow-[0_24px_50px_-24px_rgba(19,32,26,.55)] sm:-left-8 sm:right-auto sm:w-[22rem]">
              <div className="flex items-center gap-1.5 border-b border-[#dde3dd] bg-[#f3f5f2] px-3.5 py-2.5">
                <span className="size-2 rounded-full bg-[#cfd8d1]" />
                <span className="size-2 rounded-full bg-[#cfd8d1]" />
                <span className="size-2 rounded-full bg-[#cfd8d1]" />
                <span className="ml-1 flex-1 rounded-md bg-white px-2 py-1 font-mono text-[11px] text-[#5d6b63]">gururatna.id</span>
              </div>
              <div className="flex items-center gap-3 p-4">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src="/assets/rdg/mini-avatar.webp" alt="" className="size-10 shrink-0 rounded-xl object-cover" decoding="async" />
                <div className="min-w-0">
                  <p className="text-sm font-semibold leading-tight">Ratna Prameswari</p>
                  <p className={`text-xs ${muted}`}>Guru Bahasa Indonesia (tokoh fiktif)</p>
                </div>
              </div>
              <div className="flex flex-wrap gap-1.5 border-t border-[#dde3dd] px-4 py-3">
                {rubrics.map((r) => (
                  <span key={r} className="rounded-full bg-[#eef3ef] px-2.5 py-1 text-[11px] font-medium text-[#1d5c45]">
                    {r}
                  </span>
                ))}
              </div>
            </div>
          </div>
        </div>

        {/* Pilar ringkas */}
        <div className="mt-16 grid grid-cols-2 border-y border-[#dde3dd] md:grid-cols-4">
          {[
            { icon: User, label: "Identitas Digital" },
            { icon: PenLine, label: "Karya & Pengalaman" },
            { icon: Network, label: "Knowledge Hub" },
            { icon: Globe2, label: "Indonesia" },
          ].map((t, i) => (
            <div
              key={t.label}
              className={`flex items-center justify-center gap-2.5 py-5 text-sm font-medium ${i % 2 === 0 ? "border-r" : ""} ${i < 2 ? "border-b md:border-b-0" : ""} ${i === 1 ? "md:border-r" : ""} border-[#dde3dd]`}
            >
              <t.icon className="size-4 text-[#1d5c45]" strokeWidth={1.75} />
              {t.label}
            </div>
          ))}
        </div>
      </section>

      {/* Tentang: 4 pilar */}
      <section id="tentang" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-24 sm:px-6">
        <div className="max-w-3xl">
          <p className={eyebrow}>Tentang program</p>
          <h2 className={`${h2} mt-3`}>Lebih dari Sekadar Website</h2>
          <p className={`mt-5 text-lg leading-relaxed ${muted}`}>
            Website pribadi guru bukan sekadar halaman online. Ia adalah identitas, rekam jejak, etalase, dan simpul dalam ekosistem pengetahuan lintas guru.
          </p>
        </div>
        <div className="mt-14 grid gap-x-12 gap-y-12 sm:grid-cols-2">
          {pillars.map((p, i) => (
            <article key={p.title} className="lit-reveal grid grid-cols-[auto_1fr] gap-5 border-t border-[#cfd8d1] pt-6">
              <span className={`${serif.className} text-5xl font-medium leading-none text-[#1d5c45]/30`}>{i + 1}</span>
              <div>
                <p.icon className="size-5 text-[#1d5c45]" strokeWidth={1.75} />
                <h3 className={`${serif.className} mt-3 text-2xl font-medium`}>{p.title}</h3>
                <p className={`mt-2 leading-relaxed ${muted}`}>{p.desc}</p>
              </div>
            </article>
          ))}
        </div>
      </section>

      {/* Isi website */}
      <section id="isi-website" className="scroll-mt-20 border-t border-[#dde3dd] bg-white/60">
        <div className="mx-auto max-w-6xl px-4 py-24 sm:px-6">
          <div className="mb-12 max-w-3xl">
            <p className={eyebrow}>Isi website</p>
            <h2 className={`${h2} mt-3`}>Apa yang Bisa Ada di Website Saya?</h2>
            <p className={`mt-5 text-lg leading-relaxed ${muted}`}>
              Setiap guru punya cerita, pengalaman, minat, dan cara mengajar yang berbeda. Enam area berikut menjadi kerangka awal yang bisa terus disempurnakan.
            </p>
          </div>
          <IsiWebsitePreview />
          <p className={`mt-6 flex items-start gap-3 text-sm leading-relaxed ${muted}`}>
            <Info className="mt-0.5 size-4 shrink-0 text-[#1d5c45]" strokeWidth={1.75} />
            Enam menu ini adalah kerangka awal. Guru tetap dapat menyesuaikan nama, isi, submenu, dan area mata pelajaran sesuai karakter serta kebutuhannya.
          </p>
        </div>
      </section>

      {/* Manfaat */}
      <section id="manfaat" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-24 sm:px-6">
        <div className="grid items-start gap-14 lg:grid-cols-[0.9fr_1.1fr]">
          <div className="lg:sticky lg:top-24">
            <p className={eyebrow}>Manfaat</p>
            <h2 className={`${h2} mt-3`}>Bagaimana Website Ini Membantu Guru?</h2>
            <p className={`mt-5 text-lg leading-relaxed ${muted}`}>
              Bukan sekadar tempat menyimpan konten, tetapi ruang untuk membangun jejak, keahlian, dan hubungan profesional.
            </p>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src="/literanesia/mesin-tik.jpg"
              alt="Mesin tik klasik"
              width={1000}
              height={1000}
              loading="lazy"
              className="mt-10 aspect-[5/4] w-full rounded-2xl object-cover"
            />
          </div>
          <div className="grid gap-4">
            {benefits.map((b) => (
              <article
                key={b.title}
                className="lit-reveal flex gap-5 rounded-2xl border border-[#dde3dd] bg-white p-6 transition-all duration-300 hover:-translate-y-0.5 hover:border-[#b9c7bd] hover:shadow-[0_18px_40px_-24px_rgba(19,32,26,.4)]"
              >
                <span className="grid size-11 shrink-0 place-items-center rounded-full bg-[#eef3ef] text-[#1d5c45]">
                  <b.icon className="size-5" strokeWidth={1.75} />
                </span>
                <div>
                  <h3 className="text-lg font-semibold tracking-tight">{b.title}</h3>
                  <p className={`mt-1.5 leading-relaxed ${muted}`}>{b.desc}</p>
                </div>
              </article>
            ))}
            <blockquote className={`${serif.className} lit-reveal mt-2 border-l-2 border-[#1d5c45] py-2 pl-6 text-2xl font-medium italic leading-snug text-[#1d5c45]`}>
              “Website adalah etalase profesional guru, bukan pengganti ruang kelas.”
            </blockquote>
          </div>
        </div>
      </section>

      {/* Knowledge hub: satu-satunya blok gelap, sengaja sebagai jeda visual */}
      <section id="knowledge" className="scroll-mt-20 bg-[#10261d] text-[#f3f5f2]">
        <div className="mx-auto max-w-6xl px-4 py-24 sm:px-6">
          <div className="max-w-3xl">
            <p className="text-sm font-medium text-[#9fc9b4]">Knowledge Hub</p>
            <h2 className={`${h2} mt-3`}>Pengetahuan Guru, Menjadi Pengetahuan Indonesia</h2>
            <p className="mt-5 text-lg leading-relaxed text-[#c3d3c9]">
              Cerita, pengalaman, praktik baik, dan karya guru tidak berhenti di satu kelas. Semuanya dapat menjadi bagian dari knowledge hub yang terus tumbuh.
            </p>
          </div>
          <div className="mt-14 grid gap-6 lg:grid-cols-[1.35fr_0.65fr]">
            <ol className="relative grid gap-6 rounded-2xl border border-white/10 bg-white/[0.03] p-6 sm:p-8 md:grid-cols-5 md:gap-4" aria-label="Alur pengetahuan dari guru ke ekosistem">
              <span className="absolute left-[10%] right-[10%] top-[4.1rem] hidden h-px bg-gradient-to-r from-[#9fc9b4]/20 via-[#9fc9b4]/70 to-[#9fc9b4] md:block" aria-hidden />
              {journey.map((n) => (
                <li
                  key={n.title}
                  className={`relative flex flex-col items-center text-center md:px-1 ${n.outcome ? "rounded-2xl border border-[#9fc9b4]/30 bg-[#1d5c45]/30 py-3" : ""}`}
                >
                  <span className={`grid size-14 place-items-center rounded-2xl border border-[#9fc9b4]/25 ${n.outcome ? "bg-[#1d5c45] text-white" : "bg-[#10261d] text-[#9fc9b4]"}`}>
                    <n.icon className="size-6" strokeWidth={1.6} />
                  </span>
                  <h3 className="mt-4 text-sm font-semibold">{n.title}</h3>
                  {n.desc && <p className="mt-1.5 max-w-[11rem] text-xs leading-relaxed text-[#aebfb5]">{n.desc}</p>}
                  {n.tags && (
                    <div className="mt-2 flex flex-wrap justify-center gap-1.5">
                      {n.tags.map((t) => (
                        <span key={t} className="rounded-full border border-white/10 bg-white/5 px-2 py-0.5 text-[11px] text-[#c3d3c9]">{t}</span>
                      ))}
                    </div>
                  )}
                </li>
              ))}
            </ol>
            <aside className="rounded-2xl border border-white/10 bg-gradient-to-br from-[#1d5c45]/45 to-transparent p-7">
              <span className="inline-flex rounded-full border border-[#9fc9b4]/30 px-3 py-1 text-xs font-medium text-[#9fc9b4]">
                Dalam pengembangan
              </span>
              <h3 className={`${serif.className} mt-4 text-3xl font-medium leading-tight`}>Menuju AI yang memahami konteks kita</h3>
              <p className="mt-3 leading-relaxed text-[#c3d3c9]">
                Kumpulan pengetahuan dari website guru diarahkan menjadi sumber dataset bagi platform AI yang dikembangkan sendiri untuk kebutuhan ekosistem pendidikan. Fitur ini belum diposisikan sebagai layanan yang sudah tersedia.
              </p>
            </aside>
          </div>
        </div>
      </section>

      {/* Prinsip */}
      <section className="mx-auto max-w-6xl px-4 py-24 sm:px-6">
        <div className="grid gap-12 lg:grid-cols-[0.8fr_1.2fr]">
          <div>
            <p className={eyebrow}>Prinsip</p>
            <h2 className={`${h2} mt-3`}>Dibangun untuk Tetap Menjadi Milik Guru</h2>
          </div>
          <div className="divide-y divide-[#dde3dd] border-y border-[#dde3dd]">
            {ownership.map((o) => (
              <div key={o.title} className="lit-reveal grid grid-cols-[auto_1fr] gap-5 py-7">
                <o.icon className="mt-1 size-6 text-[#1d5c45]" strokeWidth={1.6} />
                <div>
                  <h3 className={`${serif.className} text-2xl font-medium`}>{o.title}</h3>
                  <p className={`mt-1.5 max-w-xl leading-relaxed ${muted}`}>{o.desc}</p>
                </div>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Direktori guru (data asli dari /public/guru) */}
      <section id="guru-bergabung" className="scroll-mt-20 border-y border-[#dde3dd] bg-white/60">
        <div className="mx-auto max-w-6xl px-4 py-24 sm:px-6">
          <HomeGuruDirectory />
        </div>
      </section>

      {/* Ruang promosi */}
      <section id="ruang-promosi" className="mx-auto max-w-6xl scroll-mt-20 px-4 py-24 sm:px-6">
        <div className="grid items-center gap-12 lg:grid-cols-2">
          <RuangPromosiCarousel />
          <div>
            <p className={eyebrow}>Ruang Promosi Guru</p>
            <h2 className={`${h2} mt-3`}>Informasi dan peluang untuk pengembangan guru</h2>
            <p className={`mt-5 max-w-xl text-lg leading-relaxed ${muted}`}>
              Program, pelatihan, buku, dan layanan pendidikan yang relevan untuk mendukung pengembangan profesional guru.
            </p>
          </div>
        </div>
      </section>

      {/* Cara memulai */}
      <section id="mulai" className="scroll-mt-20 border-t border-[#dde3dd]">
        <div className="mx-auto grid max-w-6xl gap-14 px-4 py-24 sm:px-6 lg:grid-cols-[1fr_1.3fr]">
          <div>
            <p className={eyebrow}>Cara memulai</p>
            <h2 className={`${h2} mt-3`}>Mulai Website Anda</h2>
            <p className={`mt-5 max-w-md text-lg leading-relaxed ${muted}`}>
              Mulai dari hal sederhana: kenalkan diri, pilih tampilan yang nyaman, lalu isi dengan cerita dan pengetahuan yang ingin Anda bagikan.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <Button asChild size="lg" className={primaryCta}>
                <Link href="/register">
                  Buat Website Saya
                  <ArrowRight />
                </Link>
              </Button>
              <Button asChild size="lg" variant="outline" className={secondaryCta}>
                <Link href="/panduan-guru">Baca Panduan Lengkap</Link>
              </Button>
            </div>
          </div>
          <div>
            <ol className="relative space-y-10 border-l border-[#c9d3cb] pl-8">
              {steps.map((s, i) => (
                <li key={s.title} className="lit-reveal relative">
                  <span
                    className={`${serif.className} absolute -left-[3.05rem] top-0 grid size-9 place-items-center rounded-full border border-[#c9d3cb] bg-[#f7f8f5] text-lg font-semibold text-[#1d5c45]`}
                    aria-hidden="true"
                  >
                    {i + 1}
                  </span>
                  <p className="text-xs font-medium text-[#1d5c45]">{s.label}</p>
                  <h3 className="mt-1 text-xl font-semibold tracking-tight">{s.title}</h3>
                  <p className={`mt-2 max-w-lg leading-relaxed ${muted}`}>{s.desc}</p>
                </li>
              ))}
            </ol>
            <p className={`mt-10 flex items-start gap-3 rounded-2xl bg-[#eef3ef] p-4 text-sm leading-relaxed ${muted}`}>
              <Info className="mt-0.5 size-4 shrink-0 text-[#1d5c45]" strokeWidth={1.75} />
              Pada tahap awal, implementasi platform disiapkan secara bertahap. Kustomisasi tema dan fitur khusus guru terus dikembangkan.
            </p>
          </div>
        </div>
      </section>

      {/* Ajakan akhir di atas foto */}
      <section aria-labelledby="final-title" className="relative isolate overflow-hidden">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src="/literanesia/surat.jpg"
          alt=""
          width={1800}
          height={900}
          loading="lazy"
          className="absolute inset-0 -z-10 h-full w-full object-cover"
        />
        <div className="absolute inset-0 -z-10 bg-[#0d1813]/75" />
        <div className="mx-auto max-w-4xl px-4 py-28 text-center text-[#f7f8f5] sm:px-6 md:py-32">
          <p className="text-sm font-medium text-[#9fc9b4]">Mulai dari satu cerita</p>
          <h2 id="final-title" className={`${serif.className} mt-4 text-4xl font-medium leading-[1.1] md:text-6xl`}>
            Setiap guru punya pengetahuan <em className="italic text-[#9fc9b4]">yang layak diwariskan.</em>
          </h2>
          <p className="mx-auto mt-6 max-w-xl text-lg leading-relaxed text-[#d5e0d9]">
            Mulai simpan cerita, refleksi, dan karya di rumah digital Anda sendiri, hari ini.
          </p>
          <div className="mt-9 flex flex-wrap justify-center gap-3">
            <Button asChild size="lg" className={`${primaryCta} bg-[#f7f8f5] text-[#13201a] hover:bg-white`}>
              <Link href="/register">
                Buat Rumah Digital
                <ArrowRight />
              </Link>
            </Button>
            <Button asChild size="lg" variant="ghost" className="h-12 rounded-full px-6 text-[15px] text-[#f7f8f5] hover:bg-white/10 hover:text-white">
              <Link href="#tentang">Pelajari lagi</Link>
            </Button>
          </div>
        </div>
      </section>

      {/* Artikel platform (disembunyikan otomatis kalau kosong) */}
      <HomeArticlesSection />

      <footer className="border-t border-[#dde3dd]">
        <div className="mx-auto grid max-w-6xl gap-10 px-4 py-14 sm:px-6 md:grid-cols-[1.4fr_1fr_1fr_1fr]">
          <div>
            <div className="flex items-center gap-2.5">
              <span className={`${serif.className} grid size-8 place-items-center rounded-full bg-[#1d5c45] text-lg font-semibold italic text-[#f7f8f5]`}>L</span>
              <span className={`${serif.className} text-2xl font-semibold`}>Literanesia</span>
            </div>
            <p className={`mt-3 max-w-xs text-sm leading-relaxed ${muted}`}>
              Rumah digital untuk guru Indonesia: identitas digital pribadi dengan domain .id yang berumur panjang.
            </p>
          </div>
          {[
            { title: "Program", links: [["#tentang", "Tentang"], ["#manfaat", "Manfaat"], ["#knowledge", "Knowledge Hub"], ["/artikel", "Indonesia Hebat!"]] },
            { title: "Guru", links: [["/guru", "Direktori Guru"], ["/panduan-guru", "Panduan"], ["/register", "Daftar"], ["/login", "Masuk"]] },
            { title: "Platform", links: [["/daftar-reseller", "Reseller / Agency"], ["/register", "Bikin Website"], ["/aduan", "Laporkan Konten"]] },
          ].map((col) => (
            <nav key={col.title} aria-label={col.title} className="text-sm">
              <p className="font-semibold">{col.title}</p>
              <ul className={`mt-3 space-y-2 ${muted}`}>
                {col.links.map(([href, label]) => (
                  <li key={label}>
                    <Link href={href} className="transition-colors hover:text-[#13201a]">{label}</Link>
                  </li>
                ))}
              </ul>
            </nav>
          ))}
        </div>
        <div className={`mx-auto flex max-w-6xl flex-wrap justify-between gap-2 border-t border-[#dde3dd] px-4 py-6 text-xs sm:px-6 ${muted}`}>
          <p>© {new Date().getFullYear()} Literanesia</p>
          <p>Website .id, identitas digital yang tetap milik guru</p>
        </div>
      </footer>
    </main>
  );
}
