"use client";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { Copy, Download } from "lucide-react";
import { copyText, downloadText } from "@/lib/credentials";
import { Button, Checkbox, Notice } from "./ui";

/** Menampilkan kode pemulihan SEKALI. Kode hanya ada di state komponen ini; tidak pernah ke storage/URL. */
export function RecoveryCodes({ codes, onDone, doneLabel }: { codes: string[]; onDone: () => void; doneLabel: string }) {
  const t = useTranslations("auth");
  const tc = useTranslations("common");
  const [saved, setSaved] = useState(false);
  const [copied, setCopied] = useState(false);
  return (
    <div className="space-y-4">
      <Notice kind="info">{t("recoveryLead")}</Notice>
      <ul aria-label={t("recoveryTitle")} className="layer-inset grid grid-cols-1 gap-2 rounded-lg p-4 font-mono text-base sm:grid-cols-2">
        {codes.map((c) => <li key={c} className="select-all">{c}</li>)}
      </ul>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="secondary" onClick={async () => { setCopied(await copyText(codes.join("\n"))); }}>
          <Copy size={16} className="mr-1 inline" aria-hidden />{tc("copy")}
        </Button>
        <Button type="button" variant="secondary" onClick={() => downloadText("helpdesk-recovery-codes.txt", codes.join("\n") + "\n")}>
          <Download size={16} className="mr-1 inline" aria-hidden />{t("downloadCodes")}
        </Button>
        <span role="status" className="self-center text-sm text-success">{copied ? tc("copied") : ""}</span>
      </div>
      <Checkbox label={t("recoverySaved")} checked={saved} onChange={setSaved} />
      <Button type="button" disabled={!saved} onClick={onDone}>{doneLabel}</Button>
    </div>
  );
}
