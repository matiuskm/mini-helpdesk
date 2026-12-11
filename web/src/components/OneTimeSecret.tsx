"use client";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Copy } from "lucide-react";
import { copyText, credentialValue } from "@/lib/credentials";
import type { OneTimeCredential } from "@/lib/types";
import { formatDateTime } from "@/lib/format";
import { Button, Notice } from "./ui";

/** Kredensial sekali tampil untuk satu pengguna (password sementara atau link set-password 72 jam). Hanya di state. */
export function OneTimeSecret({ cred, email }: { cred: OneTimeCredential; email: string }) {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const { locale } = useParams<{ locale: string }>();
  const [copied, setCopied] = useState(false);
  const value = credentialValue({ ...cred, email }, window.location.origin, locale);
  if (!value) return null;
  return (
    <div className="space-y-3">
      <Notice kind="info">{cred.token ? t("linkHelp") : t("tempHelp")}</Notice>
      <label className="block text-sm font-medium" htmlFor="one-time-secret">{cred.token ? t("setLink") : t("tempPassword")}</label>
      <input id="one-time-secret" readOnly value={value} onFocus={(e) => e.currentTarget.select()}
        className="layer-inset w-full rounded-md border-2 border-line px-3 py-2 font-mono text-sm" />
      {cred.expires_at && <p className="text-sm text-muted">{t("linkExpires", { time: formatDateTime(cred.expires_at, locale) })}</p>}
      <div className="flex items-center gap-3">
        <Button type="button" variant="secondary" onClick={async () => setCopied(await copyText(value))}>
          <Copy size={16} className="mr-1 inline" aria-hidden />{tc("copy")}
        </Button>
        <span role="status" className="text-sm text-success">{copied ? tc("copied") : ""}</span>
      </div>
      <p className="text-sm font-semibold text-warning">{tc("onlyOnce")}</p>
    </div>
  );
}
