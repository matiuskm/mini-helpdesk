"use client";
import { useId, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { Paperclip, X } from "lucide-react";
import { ALLOWED_EXT, DEFAULT_LIMITS, formatBytes, validateBatch } from "@/lib/attachments";
import type { QuotaInfo } from "@/lib/attachApi";
import { useApi } from "@/lib/useApi";

/** Hook batas/kuota nyata dari server (jatuh ke default PRD bila gagal). */
export function useQuota() {
  const { data, reload } = useApi<QuotaInfo>("/api/attachments/quota");
  return { limits: data?.limits ?? DEFAULT_LIMITS, quota: data?.quota ?? null, reload };
}

/** Antrean berkas (drag & drop + tombol). Validasi klien hanya kenyamanan; server otoritatif. Berkas hanya di memori. */
export function AttachmentPicker({ files, onChange, existing = 0, disabled }: { files: File[]; onChange: (f: File[]) => void; existing?: number; disabled?: boolean }) {
  const t = useTranslations("attach");
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const [drag, setDrag] = useState(false);
  const { limits, quota } = useQuota();
  const v = validateBatch(files, existing, limits, quota);

  function add(list: FileList | null) {
    if (!list) return;
    const names = new Set(files.map((f) => `${f.name}:${f.size}`));
    onChange([...files, ...Array.from(list).filter((f) => !names.has(`${f.name}:${f.size}`))]);
    if (input.current) input.current.value = "";
  }
  return (
    <div>
      <span id={`${id}-l`} className="mb-1 block text-sm font-medium">{t("title")}</span>
      <div onDragOver={(e) => { e.preventDefault(); setDrag(true); }} onDragLeave={() => setDrag(false)}
        onDrop={(e) => { e.preventDefault(); setDrag(false); if (!disabled) add(e.dataTransfer.files); }}
        className={`flex flex-col items-center gap-2 rounded-xl border-2 border-dashed p-5 text-center text-sm ${drag ? "border-primary bg-sage-light" : "border-line"}`}>
        <Paperclip aria-hidden className="text-primary" />
        <p>{t("drop")}</p>
        <input ref={input} id={id} type="file" multiple className="sr-only" aria-labelledby={`${id}-l`} disabled={disabled} onChange={(e) => add(e.target.files)} />
        <label htmlFor={id} className="cursor-pointer rounded-md border-2 border-primary px-4 py-1.5 font-semibold text-primary focus-within:outline hover:bg-sage-light">{t("choose")}</label>
        <p className="text-xs text-muted">{t("limits", { size: formatBytes(limits.max_file_bytes), count: limits.max_files_per_reply, total: formatBytes(limits.max_reply_bytes) })}</p>
        {quota && <p className="text-xs text-muted" role="status">{t("quota", { left: formatBytes(quota.remaining_bytes), limit: formatBytes(quota.limit_bytes) })}</p>}
        <p className="text-xs text-muted">{t("allowed", { ext: ALLOWED_EXT.join(", ") })}</p>
      </div>
      <div aria-live="polite">
        {v.global && <p role="alert" className="mt-2 text-sm text-danger">{t(`p_${v.global}`)}</p>}
        {files.length > 0 && (
          <ul className="mt-2 space-y-1">{files.map((f, i) => (
            <li key={`${f.name}:${f.size}`} className="flex items-center justify-between gap-2 rounded-md border border-line px-3 py-1.5 text-sm">
              <span className="min-w-0 break-all">{f.name} <span className="text-muted">({formatBytes(f.size)})</span>
                {v.perFile[i] && <span className="ml-2 font-medium text-danger">{t(`p_${v.perFile[i]}`)}</span>}</span>
              <button type="button" aria-label={`${t("remove")} ${f.name}`} className="rounded-sm p-1 hover:bg-sage-light" onClick={() => onChange(files.filter((_, j) => j !== i))}><X size={16} aria-hidden /></button>
            </li>
          ))}</ul>
        )}
      </div>
    </div>
  );
}
/** Dipakai pemanggil untuk menonaktifkan tombol kirim; memakai default PRD (server tetap otoritatif). */
export const batchHasProblem = (files: File[], existing = 0): boolean => { const v = validateBatch(files, existing); return !!v.global || v.perFile.some(Boolean); };
