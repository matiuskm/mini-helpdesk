"use client";
import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { api } from "@/lib/api";
import { messageFor } from "@/lib/format";
import { useApi } from "@/lib/useApi";
import { Button, Card, Checkbox, Notice, PageTitle, Spinner } from "@/components/ui";

type Settings = { require_2fa_all: boolean };

export default function SecuritySettingsPage() {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { data, loading, error, reload } = useApi<Settings>("/api/admin/settings/security");
  const [value, setValue] = useState(false);
  const [busy, setBusy] = useState(false);
  const [flash, setFlash] = useState<{ kind: "success" | "error"; text: string } | null>(null);
  useEffect(() => { if (data) setValue(data.require_2fa_all); }, [data]);

  async function save() {
    setBusy(true); setFlash(null);
    try { await api("/api/admin/settings/security", { method: "PUT", body: { require_2fa_all: value } }); setFlash({ kind: "success", text: tc("saved") }); reload(); }
    catch (e) { setFlash({ kind: "error", text: messageFor(e, te) }); } finally { setBusy(false); }
  }

  return (
    <>
      <PageTitle title={t("securityTitle")} />
      {loading && !data && <Spinner label={tc("loading")} />}
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)}</Notice>}
      {data && (
        <Card>
          <Checkbox label={t("require2fa")} hint={t("require2faHelp")} checked={value} onChange={setValue} />
          <div className="mt-4" aria-live="polite">{flash && <Notice kind={flash.kind}>{flash.text}</Notice>}</div>
          <div className="mt-4"><Button type="button" onClick={save} disabled={busy || value === data.require_2fa_all}>{tc("save")}</Button></div>
        </Card>
      )}
    </>
  );
}
