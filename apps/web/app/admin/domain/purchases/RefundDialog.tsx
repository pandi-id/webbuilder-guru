"use client";

import { useEffect, useState } from "react";
import { Banknote, Loader2, Wallet } from "lucide-react";
import { toast } from "sonner";
import { api, errMessage } from "@/lib/api";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

export type RefundTarget = { job_id: string; domain: string; payment_method?: string };

type Method = "wallet" | "manual";

// Refund pembelian gagal. Wallet hanya untuk invoice yang dibayar dengan
// saldo; selain itu admin mengembalikan dana di gateway/bank lalu mencatatnya.
export function RefundDialog({
  target,
  onClose,
  onDone,
}: {
  target: RefundTarget | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const walletPaid = target?.payment_method === "deposit_wallet";
  const [method, setMethod] = useState<Method>("manual");
  const [note, setNote] = useState("");
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    if (!target) return;
    setMethod(target.payment_method === "deposit_wallet" ? "wallet" : "manual");
    setNote("");
    setErr(null);
  }, [target]);

  const noteMissing = method === "manual" && note.trim().length < 5;

  async function submit() {
    if (!target || noteMissing) return;
    setSaving(true);
    setErr(null);
    try {
      await api(`/api/v1/admin/registrar/purchases/${target.job_id}/refund`, {
        method: "POST",
        body: JSON.stringify({ method, note: note.trim() }),
      });
      toast.success(
        method === "wallet"
          ? `Dana ${target.domain} dikembalikan ke saldo wallet`
          : `Refund ${target.domain} tercatat`,
      );
      onDone();
    } catch (e) {
      setErr(errMessage(e, "Refund gagal"));
    } finally {
      setSaving(false);
    }
  }

  const options: { value: Method; title: string; desc: string; icon: typeof Wallet; disabled?: boolean }[] = [
    {
      value: "wallet",
      title: "Kembalikan ke saldo wallet",
      desc: walletPaid
        ? "Saldo pembayar langsung bertambah sebesar potongan pembelian ini."
        : `Tidak tersedia — dibayar lewat ${target?.payment_method || "gateway"}, bukan saldo.`,
      icon: Wallet,
      disabled: !walletPaid,
    },
    {
      value: "manual",
      title: "Catat refund manual",
      desc: "Anda sudah/akan mengembalikan dana di gateway atau lewat transfer bank.",
      icon: Banknote,
    },
  ];

  return (
    <Dialog open={!!target} onOpenChange={(o) => !o && !saving && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>Refund pembelian gagal</DialogTitle>
          <DialogDescription>
            Pembelian <span className="font-mono font-medium text-foreground">{target?.domain}</span> akan
            dibatalkan dan tidak bisa dicoba ulang. Invoice ditandai refund.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <div className="grid gap-2" role="radiogroup" aria-label="Metode refund">
            {options.map((o) => (
              <button
                key={o.value}
                type="button"
                role="radio"
                aria-checked={method === o.value}
                disabled={o.disabled || saving}
                onClick={() => setMethod(o.value)}
                className={cn(
                  "flex items-start gap-3 rounded-lg border p-3 text-left transition",
                  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  method === o.value ? "border-primary bg-primary/5" : "hover:bg-muted/50",
                  o.disabled && "cursor-not-allowed opacity-50 hover:bg-transparent",
                )}
              >
                <o.icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                <span>
                  <span className="block text-sm font-medium">{o.title}</span>
                  <span className="block text-xs text-muted-foreground">{o.desc}</span>
                </span>
              </button>
            ))}
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="refund-note">
              Catatan {method === "manual" ? "(wajib)" : "(opsional)"}
            </Label>
            <Textarea
              id="refund-note"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              maxLength={500}
              placeholder={
                method === "manual"
                  ? "Mis. Refund Midtrans ID 8812, 14 Des 2026"
                  : "Mis. EPP ditolak registry, domain tidak tersedia"
              }
              disabled={saving}
            />
          </div>

          {err && <p className="text-sm text-destructive">{err}</p>}
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={saving}>
            Batal
          </Button>
          <Button variant="destructive" onClick={submit} disabled={saving || noteMissing}>
            {saving && <Loader2 className="size-4 animate-spin" />}
            Refund
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
