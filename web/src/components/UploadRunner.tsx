"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { ApiError } from "@/lib/api";
import { uploadAttachments } from "@/lib/attachApi";
import { messageFor } from "@/lib/format";
import { Button, Notice } from "./ui";

/** Menjalankan unggahan: progres, batal, coba lagi. Mulai otomatis saat dipasang. Berkas hanya di memori. */
export function UploadRunner({ ticketId, files, commentId, onDone, onSkip }: { ticketId: string; files: File[]; commentId?: string; onDone: () => void; onSkip?: () => void }) {
  const t = useTranslations("attach");
  const te = useTranslations("errors");
  const tc = useTranslations("common");
  const [pct, setPct] = useState(0);
  const [state, setState] = useState<"running" | "error" | "cancelled">("running");
  const [err, setErr] = useState("");
  const ctl = useRef<AbortController | null>(null);
  const started = useRef(false);
  const done = useRef(onDone);
  done.current = onDone;

  const start = useCallback(async () => {
    const ac = new AbortController(); ctl.current = ac;
    setState("running"); setErr(""); setPct(0);
    try { await uploadAttachments(ticketId, files, { commentId, onProgress: setPct, signal: ac.signal }); done.current(); }
    catch (e) {
      if (e instanceof ApiError && e.code === "aborted") { setState("cancelled"); return; }
      setErr(messageFor(e, te)); setState("error");
    }
  }, [ticketId, files, commentId, te]);

  useEffect(() => { if (started.current) return; started.current = true; void start(); }, [start]);

  return (
    <div className="space-y-2" role="group" aria-label={t("uploading")}>
      {state === "running" && <>
        <div role="progressbar" aria-label={t("uploading")} aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} className="layer-inset h-3 overflow-hidden rounded-xl"><div className="h-full rounded-xl bg-primary" style={{ width: `${pct}%` }} /></div>
        <p className="text-sm" role="status">{t("uploadingPct", { pct })}</p>
        <Button type="button" variant="secondary" onClick={() => ctl.current?.abort()}>{tc("cancel")}</Button></>}
      {state === "error" && <div aria-live="assertive"><Notice kind="error">{err}</Notice></div>}
      {state === "cancelled" && <Notice kind="info">{t("cancelled")}</Notice>}
      {state !== "running" && <div className="flex flex-wrap gap-2"><Button type="button" onClick={() => void start()}>{t("retry")}</Button>{onSkip && <Button type="button" variant="secondary" onClick={onSkip}>{t("skip")}</Button>}</div>}
    </div>
  );
}
