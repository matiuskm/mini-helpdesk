"use client";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Link } from "@/i18n/navigation";
import type { Page } from "@/lib/api";
import { formatBytes } from "@/lib/attachments";
import { formatDateTime, messageFor } from "@/lib/format";
import { useApi } from "@/lib/useApi";
import { Card, DataTable, EmptyState, Notice, PageTitle, Pagination, Progress, SelectField, Spinner, Tag, td, th } from "@/components/ui";

type Storage = {
  total: { files: number; bytes: number };
  by_status: { status: string; files: number; bytes: number }[];
  top_users: { user_id: string; name: string; email: string; files: number; bytes: number }[];
  top_tickets: { ticket_id: string; number: string; files: number; bytes: number }[];
  disk: { total_bytes: number; used_bytes: number; free_bytes: number; used_percent: number; alert: "none" | "warning" | "critical" };
};
type Row = { id: string; ticket_id: string; uploader_email: string | null; name: string; size_bytes: number; scan_status: string; signature: string | null; scan_error: string | null; scanned_at: string | null; created_at: string };

export default function StoragePage() {
  const t = useTranslations("storage");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const ta = useTranslations("attach");
  const { locale } = useParams<{ locale: string }>();
  const st = useApi<Storage>("/api/admin/storage");
  const [status, setStatus] = useState("infected");
  const [page, setPage] = useState(1);
  const list = useApi<Page<Row>>(`/api/admin/attachments?status=${status}&page=${page}&per_page=20`);
  const d = st.data?.disk;
  const pages = Math.max(1, Math.ceil((list.data?.meta.total ?? 0) / 20));

  return (
    <>
      <PageTitle title={t("title")} lead={t("lead")} actions={<Link href="/admin/settings/attachments" className="rounded-md border-2 border-primary px-5 py-2.5 font-semibold text-primary hover:bg-sage-light">{t("limitsLink")}</Link>} />
      {st.loading && !st.data && <Spinner label={tc("loading")} />}
      {st.error !== undefined && !st.data && <Notice kind="error">{messageFor(st.error, te)}</Notice>}
      {st.data && d && (
        <div className="space-y-6">
          {d.alert !== "none" && <Notice kind="error"><strong>{d.alert === "critical" ? t("alertCritical", { pct: d.used_percent }) : t("alertWarning", { pct: d.used_percent })}</strong></Notice>}
          <div className="grid gap-6 lg:grid-cols-2">
            <Card title={t("disk")}>
              <Progress value={Math.round(d.used_percent)} label={`${formatBytes(d.used_bytes)} / ${formatBytes(d.total_bytes)}`} />
              <p className="mt-2 text-sm text-muted">{t("free", { size: formatBytes(d.free_bytes) })} · <Tag tone={d.alert === "none" ? "ok" : d.alert === "warning" ? "warn" : "bad"}>{t(`alert_${d.alert}`)}</Tag></p>
            </Card>
            <Card title={t("usage")}>
              <p className="mb-2 text-2xl font-semibold">{formatBytes(st.data.total.bytes)} <span className="text-base font-normal text-muted">· {t("files", { count: st.data.total.files })}</span></p>
              <ul className="flex flex-wrap gap-2 text-sm">{st.data.by_status.map((b) => <li key={b.status}><Tag tone={b.status === "clean" ? "ok" : b.status === "infected" || b.status === "failed" ? "bad" : "warn"}>{ta(`s_${b.status}`)}: {b.files} ({formatBytes(b.bytes)})</Tag></li>)}</ul>
            </Card>
          </div>
          <div className="grid gap-6 lg:grid-cols-2">
            <Card title={t("topUsers")}><DataTable caption={t("topUsers")}><thead><tr><th className={th}>{tc("name")}</th><th className={th}>{t("filesCol")}</th><th className={th}>{t("size")}</th></tr></thead>
              <tbody>{st.data.top_users.map((u) => <tr key={u.user_id}><td className={td}>{u.name}<br /><span className="text-xs text-muted">{u.email}</span></td><td className={td}>{u.files}</td><td className={td}>{formatBytes(u.bytes)}</td></tr>)}</tbody></DataTable></Card>
            <Card title={t("topTickets")}><DataTable caption={t("topTickets")}><thead><tr><th className={th}>{t("ticket")}</th><th className={th}>{t("filesCol")}</th><th className={th}>{t("size")}</th></tr></thead>
              <tbody>{st.data.top_tickets.map((x) => <tr key={x.ticket_id}><td className={td}><Link href={`/tickets/${x.ticket_id}`} className="font-mono text-xs text-primary underline">{x.number}</Link></td><td className={td}>{x.files}</td><td className={td}>{formatBytes(x.bytes)}</td></tr>)}</tbody></DataTable></Card>
          </div>
        </div>
      )}
      <div className="mt-8">
        <h2 className="mb-3 text-xl">{t("filesList")}</h2>
        <div className="mb-3 max-w-xs"><SelectField label={tc("status")} value={status} onChange={(v) => { setStatus(v); setPage(1); }} options={["infected", "failed", "scanning", "clean"].map((s) => ({ value: s, label: ta(`s_${s}`) }))} /></div>
        {list.error !== undefined && !list.data && <Notice kind="error">{messageFor(list.error, te)}</Notice>}
        {list.loading && !list.data && <Spinner label={tc("loading")} />}
        {list.data && list.data.data.length === 0 && <EmptyState title={t("noFiles")} body={t("noFilesBody")} action={tc("retry")} />}
        {list.data && list.data.data.length > 0 && <div aria-busy={list.loading}><DataTable caption={t("filesList")}>
          <thead><tr><th className={th}>{t("file")}</th><th className={th}>{t("uploader")}</th><th className={th}>{t("ticket")}</th><th className={th}>{t("signature")}</th><th className={th}>{t("when")}</th></tr></thead>
          <tbody>{list.data.data.map((r) => <tr key={r.id}><td className={`${td} break-all`}>{r.name} <span className="text-muted">({formatBytes(r.size_bytes)})</span></td><td className={td}>{r.uploader_email ?? "—"}</td>
            <td className={td}><Link href={`/tickets/${r.ticket_id}`} className="text-primary underline">{t("open")}</Link></td><td className={`${td} text-xs`}>{r.signature ?? r.scan_error ?? "—"}</td><td className={td}>{formatDateTime(r.scanned_at ?? r.created_at, locale)}</td></tr>)}</tbody></DataTable>
          <Pagination page={page} perPage={20} total={list.data.meta.total} onPage={setPage} labels={{ prev: tc("prev"), next: tc("nextPage"), status: tc("page", { page, pages }), total: tc("total", { count: list.data.meta.total }) }} /></div>}
      </div>
    </>
  );
}
