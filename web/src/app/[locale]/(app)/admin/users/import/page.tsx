"use client";
import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Download } from "lucide-react";
import { Link } from "@/i18n/navigation";
import { api } from "@/lib/api";
import { copyText, credentialValue, credentialsToCsv, downloadText } from "@/lib/credentials";
import { IMPORT_MAX_BYTES, IMPORT_MAX_ROWS, previewCsv, rowsSettingRole, type CsvPreview } from "@/lib/csv";
import { formatDateTime, messageFor } from "@/lib/format";
import type { ImportResult } from "@/lib/types";
import { Button, Card, DataTable, Notice, PageTitle, Spinner, Tag, td, th } from "@/components/ui";

const SAMPLE = "email,name,role,department,manager_email,location,phone,locale\nbudi@example.com,Budi Santoso,employee,FIN,,Jakarta,1234,id\n";

export default function ImportPage() {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const { locale } = useParams<{ locale: string }>();
  const [fileName, setFileName] = useState("");
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<CsvPreview | null>(null);
  const [dry, setDry] = useState<ImportResult | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [copied, setCopied] = useState("");

  const creds = result?.new_users ?? [];
  // Peringatan sebelum menutup tab selama kredensial sekali-tampil masih di layar.
  useEffect(() => {
    if (creds.length === 0) return;
    const h = (e: BeforeUnloadEvent) => { e.preventDefault(); };
    window.addEventListener("beforeunload", h);
    return () => window.removeEventListener("beforeunload", h);
  }, [creds.length]);

  function reset() { setFileName(""); setText(""); setPreview(null); setDry(null); setResult(null); setErr(""); }

  async function onFile(f: File | undefined) {
    reset();
    if (!f) return;
    setFileName(f.name);
    if (f.size > IMPORT_MAX_BYTES) { setErr(tf("size")); return; }
    const raw = await f.text();
    setText(raw);
    const p = previewCsv(raw);
    setPreview(p);
    if (p.missing.length > 0 || p.tooMany || p.rowCount === 0) return;
    setBusy(true);
    try { setDry(await api<ImportResult>("/api/admin/users/import", { method: "POST", body: { csv: raw, dry_run: true } })); }
    catch (e) { setErr(messageFor(e, te)); } finally { setBusy(false); }
  }

  async function run() {
    setErr(""); setBusy(true);
    try {
      const r = await api<ImportResult>("/api/admin/users/import", { method: "POST", body: { csv: text, dry_run: false } });
      setResult(r); setText(""); setDry(null);
    } catch (e) { setErr(messageFor(e, te)); } finally { setBusy(false); }
  }

  const origin = typeof window === "undefined" ? "" : window.location.origin;
  const errorsOf = (r: ImportResult) => r.errors ?? [];
  const errTable = (r: ImportResult) => errorsOf(r).length > 0 && (
    <div className="mt-4">
      <h3 className="mb-2 font-semibold">{t("importErrors", { count: errorsOf(r).length })}</h3>
      <DataTable caption={t("importErrors", { count: errorsOf(r).length })}>
        <thead><tr><th className={th}>{t("importLine")}</th><th className={th}>{tc("email")}</th><th className={th}>{t("importField")}</th><th className={th}>{t("importProblem")}</th></tr></thead>
        <tbody>{errorsOf(r).map((e, i) => (
          <tr key={i}><td className={td}>{e.line}</td><td className={td}>{e.email || "—"}</td><td className={td}>{e.field || "—"}</td><td className={td}>{safeField(tf, e.code)}</td></tr>
        ))}</tbody>
      </DataTable>
    </div>
  );

  return (
    <>
      <PageTitle title={t("importTitle")} lead={t("importHelp")} actions={<Link href="/admin/users" className="rounded-md border-2 border-primary px-5 py-2.5 font-semibold text-primary hover:bg-sage-light">{tc("back")}</Link>} />
      <div className="space-y-6">
        {!result && (
          <Card>
            <label htmlFor="csv-file" className="mb-1 block text-sm font-medium">{t("importFile")}</label>
            <input id="csv-file" type="file" accept=".csv,text/csv" onChange={(e) => void onFile(e.target.files?.[0])}
              className="layer-inset block w-full rounded-md border-2 border-line px-3 py-2 text-sm" />
            <p className="mt-2 text-sm text-muted">{t("importMax")}</p>
            <details className="mt-3 text-sm" open>
              <summary className="cursor-pointer font-medium">{t("importFormat")}</summary>
              <p className="mt-1">{t("importFormatBody")}</p>
              <p className="mt-1 text-muted">{t("importRoleNote")}</p>
            </details>
            <Button variant="secondary" type="button" className="mt-3 px-3! py-1.5! text-sm" onClick={() => downloadText("users-template.csv", SAMPLE, "text/csv")}>{t("importTemplate")}</Button>
            <div aria-live="polite" className="mt-4 space-y-3">
              {busy && <Spinner label={tc("loading")} />}
              {err && <Notice kind="error">{err}</Notice>}
            </div>
          </Card>
        )}

        {preview && !result && (
          <Card title={`${t("importPreview")}: ${fileName}`}>
            {preview.missing.length > 0 && <Notice kind="error">{preview.missing.map((m) => tf(`missing_${m}_column`)).join(" ")}</Notice>}
            {preview.tooMany && <Notice kind="error">{tf("too_many_rows")} ({preview.rowCount} / {IMPORT_MAX_ROWS})</Notice>}
            {preview.missing.length === 0 && !preview.tooMany && (
              <div className="space-y-3">
                <p className="text-sm">{t("importRows", { count: preview.rowCount })}</p>
                {preview.unknownColumns.length > 0 && <Notice kind="info">{t("importUnknown", { cols: preview.unknownColumns.join(", ") })}</Notice>}
                {rowsSettingRole(preview) > 0 && <Notice kind="info">{t("importRoleWarn", { count: rowsSettingRole(preview) })}</Notice>}
                {preview.duplicates.length > 0 && <Notice kind="error">{tf("duplicate_in_file")}: {preview.duplicates.slice(0, 5).join(", ")}</Notice>}
                <DataTable caption={t("importPreview")}>
                  <thead><tr>{preview.headers.map((h, i) => <th key={i} className={th}>{h}</th>)}</tr></thead>
                  <tbody>{preview.rows.slice(0, 5).map((r, i) => <tr key={i}>{preview.headers.map((_, j) => <td key={j} className={td}>{r[j] ?? ""}</td>)}</tr>)}</tbody>
                </DataTable>
              </div>
            )}
            {dry && (
              <div className="mt-4" aria-live="polite">
                <Notice kind={dry.errors.length > 0 ? "info" : "success"}>{t("importSummary", { valid: dry.valid, created: dry.created, updated: dry.updated, errors: dry.errors.length })}</Notice>
                {dry.role_changes && dry.role_changes.length > 0 && (
                  <div className="mt-3"><Notice kind="info"><strong>{t("importRoleChanges")}</strong>
                    <ul className="list-disc pl-5">{dry.role_changes.map((c) => <li key={c.line}>{t("importRoleChange", { line: c.line, email: c.email, from: c.from, to: c.to })}</li>)}</ul></Notice></div>
                )}
                {errTable(dry)}
                <div className="mt-4"><Button type="button" disabled={busy || dry.valid === 0} onClick={run}>{t("importRun")}</Button></div>
              </div>
            )}
          </Card>
        )}

        {result && (
          <>
            <Card title={t("importDone")}>
              <div aria-live="polite" className="mb-3 flex flex-wrap gap-2">
                <Tag tone="ok">{t("importCreated", { count: result.created })}</Tag>
                <Tag>{t("importUpdated", { count: result.updated })}</Tag>
                <Tag tone={(result.skipped ?? result.errors.length) > 0 ? "warn" : "neutral"}>{t("importSkipped", { count: result.skipped ?? result.errors.length })}</Tag>
              </div>
              {errTable(result)}
              <div className="mt-4"><Button variant="secondary" type="button" onClick={reset}>{t("importAnother")}</Button></div>
            </Card>
            {creds.length > 0 && (
              <Card title={t("importCreds")}>
                <Notice kind="info"><strong>{t("importCredsHelp")}</strong> {t("importCredsWarn")}</Notice>
                <div className="my-4 flex flex-wrap items-center gap-2">
                  <Button type="button" onClick={() => downloadText("helpdesk-set-password-links.csv", credentialsToCsv(creds, origin, locale), "text/csv")}>
                    <Download size={16} className="mr-1 inline" aria-hidden />{t("importDownload")}
                  </Button>
                  <Button variant="secondary" type="button" onClick={async () => setCopied((await copyText(creds.map((c) => `${c.email}\t${credentialValue(c, origin, locale)}`).join("\n"))) ? "all" : "")}>{t("copyAll")}</Button>
                  <span role="status" className="text-sm text-success">{copied === "all" ? tc("copied") : ""}</span>
                </div>
                <DataTable caption={t("importCreds")}>
                  <thead><tr><th className={th}>{tc("email")}</th><th className={th}>{creds[0].token ? t("setLink") : t("tempPassword")}</th><th className={th}>{t("linkExpiresCol")}</th><th className={th}><span className="sr-only">{tc("actions")}</span></th></tr></thead>
                  <tbody>{creds.map((c) => (
                    <tr key={c.email}>
                      <td className={td}>{c.email}</td>
                      <td className={`${td} max-w-xs break-all font-mono text-xs`}>{credentialValue(c, origin, locale)}</td>
                      <td className={td}>{c.expires_at ? formatDateTime(c.expires_at, locale) : "—"}</td>
                      <td className={td}><Button variant="secondary" type="button" className="px-3! py-1! text-xs"
                        onClick={async () => setCopied((await copyText(credentialValue(c, origin, locale))) ? c.email : "")}>{copied === c.email ? tc("copied") : tc("copy")}</Button></td>
                    </tr>
                  ))}</tbody>
                </DataTable>
              </Card>
            )}
          </>
        )}
      </div>
    </>
  );
}

function safeField(tf: (k: string) => string, code: string): string {
  try { return tf(code.replace(/\./g, "_")); } catch { return code; }
}
