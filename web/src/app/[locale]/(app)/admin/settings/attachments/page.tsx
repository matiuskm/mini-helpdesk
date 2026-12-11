"use client";
import { useEffect, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { api } from "@/lib/api";
import { LIMIT_FIELDS as FIELDS, formatBytes, fromLimitsForm as fromForm, toLimitsForm as toForm, type AttachLimits } from "@/lib/attachments";
import { fieldMessages, messageFor } from "@/lib/format";
import { useApi } from "@/lib/useApi";
import { Button, Card, Notice, PageTitle, Spinner, TextField } from "@/components/ui";

type Resp = { limits: AttachLimits; hard_limits: AttachLimits; defaults: AttachLimits };
export default function AttachmentSettingsPage() {
  const t = useTranslations("storage");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const { data, loading, error, reload } = useApi<Resp>("/api/admin/settings/attachments");
  const [v, setV] = useState<Record<string, string>>({});
  const [fields, setFields] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ kind: "success" | "error"; text: string } | null>(null);
  useEffect(() => { if (data) setV(toForm(data.limits)); }, [data]);

  async function save(e: FormEvent) {
    e.preventDefault(); setBusy(true); setMsg(null); setFields({});
    try { await api("/api/admin/settings/attachments", { method: "PUT", body: fromForm(v) }); setMsg({ kind: "success", text: tc("saved") }); reload(); }
    catch (x) { setFields(fieldMessages(x, tf)); setMsg({ kind: "error", text: messageFor(x, te) }); } finally { setBusy(false); }
  }
  return (
    <>
      <PageTitle title={t("settingsTitle")} lead={t("settingsLead")} />
      {loading && !data && <Spinner label={tc("loading")} />}
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)}</Notice>}
      {data && (
        <Card>
          <form onSubmit={save} className="grid gap-4 sm:grid-cols-2" noValidate>
            {FIELDS.map((f) => {
              const hard = data.hard_limits[f.key], def = data.defaults[f.key];
              const fmt = (n: number) => (f.unit === "mb" ? formatBytes(n) : String(n));
              return <TextField key={f.key} label={`${t(`f_${f.key}`)}${f.unit === "mb" ? " (MB)" : ""}`} type="number" inputMode="numeric" value={v[f.key] ?? ""} onChange={(x) => setV({ ...v, [f.key]: x })}
                error={fields[f.key]} hint={t("hardHint", { def: fmt(def), hard: fmt(hard) })} />;
            })}
            <div className="sm:col-span-2" aria-live="polite">{msg && <Notice kind={msg.kind}>{msg.text}</Notice>}</div>
            <div className="sm:col-span-2"><Button type="submit" disabled={busy}>{tc("save")}</Button></div>
          </form>
        </Card>
      )}
    </>
  );
}
