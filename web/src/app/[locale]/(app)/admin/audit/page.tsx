"use client";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import type { Page } from "@/lib/api";
import { formatDateTime, messageFor } from "@/lib/format";
import { dayBoundsToIso } from "@/lib/dates";
import { qs } from "@/lib/query";
import { useApi, useDebounced } from "@/lib/useApi";
import type { AuditRow } from "@/lib/types";
import { UserPicker, type PickedUser } from "@/components/UserPicker";
import { DataTable, EmptyState, Notice, PageTitle, Pagination, Spinner, TextField, td, th } from "@/components/ui";

const PER_PAGE = 50;

export default function AuditPage() {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { locale } = useParams<{ locale: string }>();
  const [actor, setActor] = useState<PickedUser | null>(null);
  const [action, setAction] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [page, setPage] = useState(1);
  const dAction = useDebounced(action.trim());
  const b = dayBoundsToIso(from, to);
  const { data, loading, error, reload } = useApi<Page<AuditRow>>(`/api/admin/audit-logs${qs({ actor_id: actor?.id, action: dAction, from: b.from, to: b.to, page, per_page: PER_PAGE })}`);
  const total = data?.meta.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PER_PAGE));
  const f = <V,>(set: (v: V) => void) => (v: V) => { set(v); setPage(1); };

  return (
    <>
      <PageTitle title={t("auditTitle")} lead={t("auditHelp")} />
      <form role="search" onSubmit={(e) => e.preventDefault()} className="layer-raised mb-4 grid gap-3 rounded-xl p-4 sm:grid-cols-2 lg:grid-cols-4">
        <UserPicker label={t("actor")} value={actor} onPick={f(setActor)} activeOnly={false} placeholder={t("searchUsers")} />
        <TextField label={t("action")} value={action} onChange={f(setAction)} hint={t("actionPrefix")} />
        <TextField label={t("from")} type="date" value={from} onChange={f(setFrom)} />
        <TextField label={t("to")} type="date" value={to} onChange={f(setTo)} />
      </form>
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)} <button type="button" className="font-semibold underline" onClick={reload}>{tc("retry")}</button></Notice>}
      {loading && !data && <Spinner label={tc("loading")} />}
      {data && data.data.length === 0 && <EmptyState title={t("auditEmpty")} body={t("emptyBody")} action={tc("search")} />}
      {data && data.data.length > 0 && (
        <div aria-busy={loading}>
          <DataTable caption={t("auditTitle")}>
            <thead><tr><th className={th}>{t("time")}</th><th className={th}>{t("actor")}</th><th className={th}>{t("action")}</th><th className={th}>{t("object")}</th><th className={th}>{t("ip")}</th><th className={th}>{t("details")}</th></tr></thead>
            <tbody>{data.data.map((r) => (
              <tr key={r.id}>
                <td className={`${td} whitespace-nowrap`}>{formatDateTime(r.created_at, locale)}</td>
                <td className={td}>{r.actor_email ?? <span className="text-muted">{t("system")}</span>}</td>
                <td className={`${td} font-mono text-xs`}>{r.action}</td>
                <td className={`${td} break-all text-xs`}>{r.object_type ? `${r.object_type}${r.object_id ? `:${r.object_id}` : ""}` : "—"}</td>
                <td className={td}>{r.ip ?? "—"}</td>
                <td className={td}>{r.meta && Object.keys(r.meta).length > 0
                  ? <details><summary className="cursor-pointer text-primary underline">{t("details")}</summary><pre className="mt-1 max-w-xs overflow-auto whitespace-pre-wrap break-all text-xs">{JSON.stringify(r.meta, null, 1)}</pre></details>
                  : "—"}</td>
              </tr>
            ))}</tbody>
          </DataTable>
          <Pagination page={page} perPage={PER_PAGE} total={total} onPage={setPage}
            labels={{ prev: tc("prev"), next: tc("nextPage"), status: tc("page", { page, pages }), total: tc("total", { count: total }) }} />
        </div>
      )}
    </>
  );
}
