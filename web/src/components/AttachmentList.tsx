"use client";
import { useTranslations } from "next-intl";
import { Download, ShieldAlert, ShieldCheck, ShieldQuestion } from "lucide-react";
import { downloadUrl, inlineUrl, type Attachment } from "@/lib/attachApi";
import { formatBytes } from "@/lib/attachments";
import { Tag } from "./ui";

/** Daftar lampiran + status pemindaian. Hanya `clean` yang punya tautan unduh; lainnya hanya teks status. */
export function AttachmentItems({ items }: { items: Attachment[] }) {
  const t = useTranslations("attach");
  if (items.length === 0) return null;
  return (
    <ul className="mt-2 space-y-1" aria-label={t("title")}>{items.map((a) => (
      <li key={a.id} className="flex flex-wrap items-center gap-2 rounded-md border border-line px-3 py-1.5 text-sm">
        {a.scan_status === "clean" && a.previewable && /* eslint-disable-next-line @next/next/no-img-element */ <img src={inlineUrl(a)} alt="" loading="lazy" className="size-10 rounded-sm border border-line object-cover" />}
        <span className="min-w-0 break-all font-medium">{a.name}</span><span className="text-muted">({formatBytes(a.size_bytes)})</span>
        {a.scan_status === "clean" && <><Tag tone="ok"><ShieldCheck size={12} className="mr-1" aria-hidden />{t("s_clean")}</Tag>{a.sanitized && <Tag>{t("sanitized")}</Tag>}
          <a href={downloadUrl(a)} download className="inline-flex items-center gap-1 font-medium text-primary underline"><Download size={14} aria-hidden />{t("download")}<span className="sr-only"> {a.name}</span></a></>}
        {(a.scan_status === "scanning" || a.scan_status === "uploading") && <span role="status"><Tag tone="warn"><ShieldQuestion size={12} className="mr-1" aria-hidden />{t(`s_${a.scan_status}`)}</Tag> <span className="text-xs text-muted">{t("h_pending")}</span></span>}
        {a.scan_status === "infected" && <span><Tag tone="bad"><ShieldAlert size={12} className="mr-1" aria-hidden />{t("s_infected")}</Tag> <span className="text-xs text-danger">{t("h_infected")}</span></span>}
        {a.scan_status === "failed" && <span><Tag tone="bad"><ShieldAlert size={12} className="mr-1" aria-hidden />{t("s_failed")}</Tag> <span className="text-xs text-danger">{t("h_failed")}</span></span>}
      </li>
    ))}</ul>
  );
}

