"use client";
import { useEffect, useMemo, useState } from "react";
import dynamic from "next/dynamic";
import { useTranslations } from "next-intl";
import { useParams, useSearchParams } from "next/navigation";
import { X } from "lucide-react";
import { Link, usePathname, useRouter } from "@/i18n/navigation";
import type { Page } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { formatDateTime, messageFor } from "@/lib/format";
import { DEFAULT_FILTERS, activeChips, parseFilters, removeChip, toApiQuery, toPageQuery, type TicketFilters } from "@/lib/ticketFilters";
import { TICKET_STATUSES, TICKET_TYPES, categoryName, isStaff, type TicketSummary } from "@/lib/tickets";
import { useApi, useDebounced } from "@/lib/useApi";
import { Button, DataTable, EmptyState, Notice, PageTitle, Pagination, SelectField, Spinner, TextField, td, th } from "../ui";
import { PriorityTag, StatusTag, useCategoryOptions } from "./shared";

const BulkBar = dynamic(() => import("./BulkBar").then((m) => m.BulkBar));
const ViewsBar = dynamic(() => import("./ViewsBar").then((m) => m.ViewsBar));
const PER_PAGE = 25;

export function TicketList() {
  const t = useTranslations("tickets");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tst = useTranslations("data.status");
  const tp = useTranslations("data.priority");
  const { locale } = useParams<{ locale: string }>();
  const { user } = useAuth();
  const staff = isStaff(user?.role);
  const router = useRouter();
  const pathname = usePathname();
  const sp = useSearchParams();
  const f = useMemo(() => parseFilters(new URLSearchParams(sp.toString())), [sp]);
  const [q, setQ] = useState(f.q);
  const dq = useDebounced(q, 350);
  const { options: cats } = useCategoryOptions();
  // Direktori hanya untuk staf (Employee mendapat 403, jadi kontrolnya tidak dirender dan tidak dipanggil).
  const teams = useApi<{ data: { id: string; name: string }[] }>(staff ? "/api/directory/teams" : null);
  const staffDir = useApi<{ data: { id: string; name: string }[] }>(staff ? "/api/directory/staff" : null);
  const [selected, setSelected] = useState<string[]>([]);

  const setF = (patch: Partial<TicketFilters>) => router.replace(`${pathname}?${toPageQuery({ ...f, page: 1, ...patch })}`);
  useEffect(() => { if (dq !== f.q) setF({ q: dq }); }, [dq]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => setQ(f.q), [f.q]);

  const { data, loading, error, reload } = useApi<Page<TicketSummary>>(user ? `/api/tickets${toApiQuery(f, PER_PAGE)}` : null);
  useEffect(() => setSelected([]), [data]);
  const chips = activeChips(f);
  const total = data?.meta.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PER_PAGE));
  const toggle = (arr: string[], v: string) => (arr.includes(v) ? arr.filter((x) => x !== v) : [...arr, v]);
  const chipText = (c: { label: string; value?: string }) => {
    const v = c.value ?? "";
    if (c.label === "status") return `${t("fStatus")}: ${tst(v)}`;
    if (c.label === "priority") return `${t("fPriority")}: ${tp(`p${v}`)}`;
    if (c.label === "category_id") return `${t("fCategory")}: ${cats.find((x) => x.id === v)?.label ?? v}`;
    if (c.label === "team_id") return `${t("fTeam")}: ${teams.data?.data.find((x) => x.id === v)?.name ?? v}`;
    if (c.label === "assignee_id") return `${t("fAssignee")}: ${v === "me" ? t("assigneeMe") : v === "none" ? t("assigneeNone") : staffDir.data?.data.find((x) => x.id === v)?.name ?? v}`;
    if (c.label === "type") return `${t("fType")}: ${t(`type_${v}`)}`;
    if (c.label === "q") return `${tc("search")}: ${v}`;
    if (c.label === "mine") return t("fMine");
    if (c.label === "watching") return t("fWatching");
    if (c.label === "tag") return `${t("fTag")}: ${v}`;
    if (c.label === "created_from") return `${t("fFrom")}: ${v}`;
    return `${t("fTo")}: ${v}`;
  };
  const allIds = data?.data.map((x) => x.id) ?? [];

  return (
    <>
      <PageTitle title={t("title")} actions={<Link href="/tickets/new" className="rounded-md border-2 border-primary bg-primary px-5 py-2.5 font-semibold text-on-primary">{t("create")}</Link>} />
      {user && <ViewsBar filters={f} staff={staff} onApply={(nf) => router.replace(`${pathname}?${toPageQuery(nf)}`)} />}

      <form role="search" onSubmit={(e) => e.preventDefault()} className="layer-raised mb-3 grid gap-3 rounded-xl p-4 sm:grid-cols-2 lg:grid-cols-4">
        <div className="sm:col-span-2"><TextField label={t("search")} type="search" value={q} onChange={setQ} hint={t("searchHint")} /></div>
        <SelectField label={t("fType")} value={f.type} onChange={(v) => setF({ type: v })} options={[{ value: "", label: tc("all") }, ...TICKET_TYPES.map((x) => ({ value: x, label: t(`type_${x}`) }))]} />
        <SelectField label={t("fCategory")} value={f.category_id} onChange={(v) => setF({ category_id: v })} options={[{ value: "", label: tc("all") }, ...cats.map((c) => ({ value: c.id, label: c.label }))]} />
        <fieldset className="text-sm"><legend className="mb-1 font-medium">{t("fStatus")}</legend>
          <div className="flex flex-wrap gap-x-3 gap-y-1">{TICKET_STATUSES.map((s) => (
            <label key={s} className="flex items-center gap-1"><input type="checkbox" className="accent-[var(--primary)]" checked={f.status.includes(s)} onChange={() => setF({ status: toggle(f.status, s) })} />{tst(s)}</label>
          ))}</div></fieldset>
        <fieldset className="text-sm"><legend className="mb-1 font-medium">{t("fPriority")}</legend>
          <div className="flex flex-wrap gap-x-3 gap-y-1">{["1", "2", "3", "4"].map((p) => (
            <label key={p} className="flex items-center gap-1"><input type="checkbox" className="accent-[var(--primary)]" checked={f.priority.includes(p)} onChange={() => setF({ priority: toggle(f.priority, p) })} />{tp(`p${p}`)}</label>
          ))}</div></fieldset>
        <TextField label={t("fFrom")} type="date" value={f.created_from} onChange={(v) => setF({ created_from: v })} />
        <TextField label={t("fTo")} type="date" value={f.created_to} onChange={(v) => setF({ created_to: v })} />
        {staff && <SelectField label={t("fAssignee")} value={f.assignee_id} onChange={(v) => setF({ assignee_id: v })} options={[{ value: "", label: tc("all") }, { value: "me", label: t("assigneeMe") }, { value: "none", label: t("assigneeNone") }, ...(staffDir.data?.data ?? []).map((x) => ({ value: x.id, label: x.name }))]} />}
        {staff && <SelectField label={t("fTeam")} value={f.team_id} onChange={(v) => setF({ team_id: v })} options={[{ value: "", label: tc("all") }, ...(teams.data?.data ?? []).map((x) => ({ value: x.id, label: x.name }))]} />}
        {staff && <TextField label={t("fTag")} value={f.tag} onChange={(v) => setF({ tag: v })} />}
        <div className="flex flex-wrap items-end gap-4 pb-2 text-sm">
          <label className="flex items-center gap-1"><input type="checkbox" className="accent-[var(--primary)]" checked={f.mine} onChange={(e) => setF({ mine: e.target.checked })} />{t("fMine")}</label>
          <label className="flex items-center gap-1"><input type="checkbox" className="accent-[var(--primary)]" checked={f.watching} onChange={(e) => setF({ watching: e.target.checked })} />{t("fWatching")}</label>
        </div>
        <SelectField label={t("sortBy")} value={f.sort} onChange={(v) => setF({ sort: v as TicketFilters["sort"] })}
          options={(["updated_at", "created_at", "priority", "number", "status"] as const).map((s) => ({ value: s, label: t(`sort_${s}`) }))} />
        <SelectField label={t("sortDir")} value={f.dir} onChange={(v) => setF({ dir: v as "asc" | "desc" })} options={[{ value: "desc", label: t("desc") }, { value: "asc", label: t("asc") }]} />
      </form>

      {chips.length > 0 && (
        <ul className="mb-3 flex flex-wrap items-center gap-2" aria-label={t("activeFilters")}>
          {chips.map((c) => (
            <li key={c.key}><button type="button" onClick={() => setF(removeChip(f, c.key))} className="inline-flex items-center gap-1 rounded-xl border border-line bg-sage-light px-3 py-1 text-sm">
              {chipText(c)}<X size={14} aria-hidden /><span className="sr-only">{tc("delete")}</span></button></li>
          ))}
          <li><button type="button" className="text-sm font-medium text-primary underline" onClick={() => router.replace(`${pathname}?${toPageQuery(DEFAULT_FILTERS)}`)}>{t("clearFilters")}</button></li>
        </ul>
      )}

      {staff && selected.length > 0 && <BulkBar ids={selected} onClear={() => setSelected([])} onDone={reload} role={user!.role} meId={user!.id} />}
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)} <button type="button" className="font-semibold underline" onClick={reload}>{tc("retry")}</button></Notice>}
      {loading && !data && <Spinner label={tc("loading")} />}
      {data && data.data.length === 0 && <EmptyState title={t("empty")} body={t("emptyBody")} action={t("create")} />}
      {data && data.data.length > 0 && (
        <div aria-busy={loading}>
          <div className="hidden md:block">
            <DataTable caption={t("title")}>
              <thead><tr>
                {staff && <th className={th}><input type="checkbox" aria-label={t("selectAll")} className="accent-[var(--primary)]" checked={selected.length === allIds.length && allIds.length > 0} onChange={(e) => setSelected(e.target.checked ? allIds : [])} /></th>}
                <th className={th}>{t("colNumber")}</th><th className={th}>{t("colSubject")}</th><th className={th}>{t("colStatus")}</th><th className={th}>{t("colPriority")}</th>
                <th className={th}>{t("colRequester")}</th><th className={th}>{t("colAssignee")}</th><th className={th}>{t("colUpdated")}</th>
              </tr></thead>
              <tbody>{data.data.map((x) => (
                <tr key={x.id}>
                  {staff && <td className={td}><input type="checkbox" aria-label={`${t("select")} ${x.number}`} className="accent-[var(--primary)]" checked={selected.includes(x.id)} onChange={() => setSelected(toggle(selected, x.id))} /></td>}
                  <td className={`${td} whitespace-nowrap font-mono text-xs`}>{x.number}</td>
                  <td className={td}><Link href={`/tickets/${x.id}`} className="font-medium text-primary underline">{x.title}</Link><br /><span className="text-xs text-muted">{categoryName(x.category, locale)}</span></td>
                  <td className={td}><StatusTag status={x.status} /></td><td className={td}><PriorityTag priority={x.priority} /></td>
                  <td className={td}>{x.requester.name}</td><td className={td}>{x.assignee?.name ?? <span className="text-muted">{t("unassigned")}</span>}</td>
                  <td className={`${td} whitespace-nowrap`}>{formatDateTime(x.updated_at, locale)}</td>
                </tr>
              ))}</tbody>
            </DataTable>
          </div>
          <ul className="space-y-3 md:hidden">{data.data.map((x) => (
            <li key={x.id} className="layer-raised rounded-xl p-4">
              <div className="mb-1 flex items-center justify-between gap-2"><span className="font-mono text-xs text-muted">{x.number}</span>
                {staff && <input type="checkbox" aria-label={`${t("select")} ${x.number}`} className="size-5 accent-[var(--primary)]" checked={selected.includes(x.id)} onChange={() => setSelected(toggle(selected, x.id))} />}</div>
              <Link href={`/tickets/${x.id}`} className="font-semibold text-primary underline">{x.title}</Link>
              <div className="mt-2 flex flex-wrap gap-2"><StatusTag status={x.status} /><PriorityTag priority={x.priority} /></div>
              <p className="mt-2 text-sm text-muted">{x.requester.name} · {x.assignee?.name ?? t("unassigned")} · {formatDateTime(x.updated_at, locale)}</p>
            </li>
          ))}</ul>
          <Pagination page={f.page} perPage={PER_PAGE} total={total} onPage={(p) => router.replace(`${pathname}?${toPageQuery({ ...f, page: p })}`)}
            labels={{ prev: tc("prev"), next: tc("nextPage"), status: tc("page", { page: f.page, pages }), total: tc("total", { count: total }) }} />
        </div>
      )}
    </>
  );
}
