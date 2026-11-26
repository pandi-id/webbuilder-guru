"use client";

// VoucherSection — kode voucher sekali pakai milik kampanye promo: ringkasan
// status, tambah kode, unduh CSV untuk dibagikan, dan daftar kode.

import { useCallback, useEffect, useState } from "react";
import { toast } from "sonner";
import { Download, Loader2, Plus, Ticket } from "lucide-react";
import { api, API_BASE, getAccessToken } from "@/lib/api";
import { Pagination, SearchBar, useDebounced } from "@/components/Pagination";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { splitEmails } from "../_emails";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

type VoucherStatus = "available" | "reserved" | "pending" | "used";

type VoucherRow = {
  code: string;
  email: string;
  status: VoucherStatus;
  user_email: string;
  domain: string;
  invoice_number: string;
  used_at?: string;
};

type Summary = {
  total: number;
  used: number;
  pending: number;
  reserved: number;
  available: number;
};

type Page = {
  items: VoucherRow[];
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
};

const STATUS: Record<VoucherStatus, { label: string; variant: "success" | "secondary" | "warning" | "outline" }> = {
  used: { label: "Terpakai", variant: "success" },
  pending: { label: "Menunggu pembayaran", variant: "secondary" },
  reserved: { label: "Sedang checkout", variant: "warning" },
  available: { label: "Tersedia", variant: "outline" },
};

const PAGE_SIZE = 25;

export function VoucherSection({ promoId, campaignCode }: { promoId: string; campaignCode: string }) {
  const [summary, setSummary] = useState<Summary | null>(null);
  const [data, setData] = useState<Page | null>(null);
  const [loading, setLoading] = useState(true);
  const [q, setQ] = useState("");
  const [status, setStatus] = useState<"all" | VoucherStatus>("all");
  const [page, setPage] = useState(1);
  const [count, setCount] = useState(100);
  const [mode, setMode] = useState<"count" | "emails">("count");
  const [emailsText, setEmailsText] = useState("");
  const emails = splitEmails(emailsText);
  const [generating, setGenerating] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const dq = useDebounced(q);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const params = new URLSearchParams({ page: String(page), page_size: String(PAGE_SIZE) });
      if (dq.trim()) params.set("q", dq.trim());
      if (status !== "all") params.set("status", status);
      const [s, list] = await Promise.all([
        api<Summary>(`/api/v1/admin/promos/${promoId}/vouchers/summary`),
        api<Page>(`/api/v1/admin/promos/${promoId}/vouchers?${params}`),
      ]);
      setSummary(s);
      setData(list);
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [promoId, page, dq, status]);

  useEffect(() => {
    load();
  }, [load]);

  // Filter berubah → kembali ke halaman 1.
  useEffect(() => {
    setPage(1);
  }, [dq, status]);

  async function onGenerate(e: React.FormEvent) {
    e.preventDefault();
    setGenerating(true);
    try {
      const body = mode === "emails" ? { emails } : { count: Number(count) };
      const res = await api<{ created: number; skipped: string[] }>(
        `/api/v1/admin/promos/${promoId}/vouchers`,
        { method: "POST", body: JSON.stringify(body) },
      );
      const skipped = res.skipped.length;
      toast.success(
        `${res.created.toLocaleString("id-ID")} kode baru dibuat` +
          (skipped > 0 ? `, ${skipped} email dilewati karena sudah punya kode` : ""),
      );
      if (mode === "emails") setEmailsText("");
      load();
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setGenerating(false);
    }
  }

  async function onDownload() {
    setDownloading(true);
    try {
      const t = getAccessToken();
      const res = await fetch(`${API_BASE}/api/v1/admin/promos/${promoId}/vouchers/export`, {
        headers: t ? { Authorization: `Bearer ${t}` } : {},
      });
      if (!res.ok) throw new Error(`Gagal mengunduh (HTTP ${res.status})`);
      saveBlob(await res.blob(), `voucher-${campaignCode.toLowerCase()}.csv`);
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setDownloading(false);
    }
  }

  const s = summary;
  const items = data?.items ?? [];
  const filtered = dq.trim() !== "" || status !== "all";

  return (
    <div className="space-y-4">
      <div className="grid gap-4 sm:grid-cols-4">
        <Tile label="Total kode" value={s?.total} />
        <Tile label="Terpakai" value={s?.used} />
        <Tile label="Menunggu bayar" value={s ? s.pending + s.reserved : undefined} />
        <Tile label="Tersedia" value={s?.available} />
      </div>

      <Card className="overflow-hidden p-0">
        <CardHeader className="space-y-3 p-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <CardTitle className="flex items-center gap-2 text-sm">
              <Ticket className="size-4 text-primary" /> Kode voucher
            </CardTitle>
            <div className="flex flex-wrap items-end gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={onDownload}
                disabled={downloading || !s?.total}
                className="gap-1.5"
              >
                {downloading ? <Loader2 className="size-3.5 animate-spin" /> : <Download className="size-3.5" />}
                Unduh CSV
              </Button>
            </div>
          </div>
          <form onSubmit={onGenerate} className="rounded-md border bg-muted/30 p-3">
            <Tabs value={mode} onValueChange={(v) => setMode(v as typeof mode)}>
              <TabsList>
                <TabsTrigger value="count">Tambah kode bebas</TabsTrigger>
                <TabsTrigger value="emails">Kode per email</TabsTrigger>
              </TabsList>
              <TabsContent value="count" className="mt-3">
                <div className="flex flex-wrap items-end gap-2">
                  <div className="space-y-1.5">
                    <Label htmlFor="voucher-count" className="text-xs">
                      Jumlah kode
                    </Label>
                    <Input
                      id="voucher-count"
                      type="number"
                      min={1}
                      max={5000}
                      value={count}
                      onChange={(e) => setCount(Number(e.target.value))}
                      className="h-9 w-28"
                    />
                  </div>
                  <Button type="submit" size="sm" disabled={generating || count < 1} className="gap-1.5">
                    {generating ? <Loader2 className="size-3.5 animate-spin" /> : <Plus className="size-3.5" />}
                    Buat kode
                  </Button>
                  <p className="basis-full text-[11px] text-muted-foreground">
                    Bisa dipakai siapa saja yang lolos aturan kampanye (termasuk daftar email/domain).
                  </p>
                </div>
              </TabsContent>
              <TabsContent value="emails" className="mt-3 space-y-2">
                <Label htmlFor="voucher-emails" className="text-xs">
                  Email peserta (satu per baris)
                </Label>
                <Textarea
                  id="voucher-emails"
                  value={emailsText}
                  onChange={(e) => setEmailsText(e.target.value)}
                  placeholder={"ani@sdnmekar.sch.id\nbudi@gmail.com"}
                  rows={4}
                  className="font-mono text-sm"
                />
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="text-[11px] text-muted-foreground">
                    {emails.length.toLocaleString("id-ID")} email · satu kode per email, hanya bisa
                    dipakai akun dengan email itu (wajib terverifikasi). Email yang sudah punya kode
                    dilewati.
                  </p>
                  <Button
                    type="submit"
                    size="sm"
                    disabled={generating || emails.length === 0}
                    className="gap-1.5"
                  >
                    {generating ? <Loader2 className="size-3.5 animate-spin" /> : <Plus className="size-3.5" />}
                    Buat {emails.length > 0 ? emails.length.toLocaleString("id-ID") : ""} kode
                  </Button>
                </div>
              </TabsContent>
            </Tabs>
          </form>
          <div className="flex flex-wrap items-center gap-2">
            <SearchBar value={q} onChange={setQ} placeholder="Cari kode, email, domain…" />
            <Select value={status} onValueChange={(v) => setStatus(v as typeof status)}>
              <SelectTrigger className="h-10 w-52">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">Semua status</SelectItem>
                <SelectItem value="available">Tersedia</SelectItem>
                <SelectItem value="reserved">Sedang checkout</SelectItem>
                <SelectItem value="pending">Menunggu pembayaran</SelectItem>
                <SelectItem value="used">Terpakai</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </CardHeader>
        <CardContent className="p-0">
          {loading && !data ? (
            <div className="space-y-2 p-4">
              {[0, 1, 2].map((i) => (
                <div key={i} className="h-8 animate-pulse rounded-md bg-muted/50" />
              ))}
            </div>
          ) : items.length === 0 ? (
            <p className="p-6 text-center text-sm text-muted-foreground">
              {filtered
                ? dq.trim()
                  ? `Tidak ada kode yang cocok dengan "${dq.trim()}".`
                  : "Tidak ada kode dengan status ini."
                : "Belum ada kode. Isi jumlah lalu klik Buat."}
            </p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Kode</TableHead>
                  <TableHead>Untuk</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Dipakai oleh</TableHead>
                  <TableHead>Domain</TableHead>
                  <TableHead className="text-right">Tanggal</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody className={loading ? "opacity-60" : ""}>
                {items.map((v) => (
                  <TableRow key={v.code}>
                    <TableCell className="font-mono text-sm font-semibold">{v.code}</TableCell>
                    <TableCell className="text-xs">
                      {v.email || <span className="text-muted-foreground">Siapa saja</span>}
                    </TableCell>
                    <TableCell>
                      <Badge variant={STATUS[v.status].variant} className="text-[10px]">
                        {STATUS[v.status].label}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-xs">
                      {v.user_email || <span className="text-muted-foreground">—</span>}
                      {v.invoice_number && (
                        <div className="font-mono text-[11px] text-muted-foreground">{v.invoice_number}</div>
                      )}
                    </TableCell>
                    <TableCell className="font-mono text-xs">
                      {v.domain || <span className="text-muted-foreground">—</span>}
                    </TableCell>
                    <TableCell className="text-right text-xs text-muted-foreground">
                      {v.used_at ? formatDateTime(v.used_at) : "—"}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
          {data && data.total_pages > 1 && (
            <div className="border-t p-3">
              <Pagination
                page={data.page}
                totalPages={data.total_pages}
                total={data.total}
                pageSize={data.page_size}
                onPage={setPage}
              />
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function Tile({ label, value }: { label: string; value?: number }) {
  return (
    <Card>
      <CardContent className="p-4">
        <div className="text-xs uppercase tracking-wider text-muted-foreground">{label}</div>
        <div className="mt-1 text-2xl font-bold tabular-nums tracking-tight">
          {value == null ? "…" : value.toLocaleString("id-ID")}
        </div>
      </CardContent>
    </Card>
  );
}

function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  // Revoke langsung bisa membatalkan unduhan di sebagian browser.
  setTimeout(() => URL.revokeObjectURL(url), 30_000);
}

function formatDateTime(iso: string): string {
  try {
    return new Date(iso).toLocaleString("id-ID", {
      day: "numeric",
      month: "short",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  } catch {
    return iso;
  }
}
