"use client";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { messageFor } from "@/lib/format";
import { isStaff, type SavedView } from "@/lib/tickets";
import { viewToFilters, toPageQuery } from "@/lib/ticketFilters";
import { useApi } from "@/lib/useApi";
import { Button, Checkbox, ConfirmDialog, DataTable, EmptyState, Modal, Notice, PageTitle, Spinner, Tag, TextField, td, th } from "@/components/ui";

export default function ViewsPage() {
  const t = useTranslations("tickets");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { user } = useAuth();
  const { data, loading, error, reload } = useApi<{ data: SavedView[] }>("/api/saved-views");
  const [edit, setEdit] = useState<SavedView | null>(null);
  const [name, setName] = useState(""); const [shared, setShared] = useState(false);
  const [del, setDel] = useState<SavedView | null>(null);
  const [err, setErr] = useState(""); const [busy, setBusy] = useState(false);
  const run = async (fn: () => Promise<unknown>, done: () => void) => { setBusy(true); setErr(""); try { await fn(); done(); reload(); } catch (x) { setErr(messageFor(x, te)); } finally { setBusy(false); } };
  const canChange = (v: SavedView) => v.is_mine || user?.role === "admin";
  return (
    <>
      <PageTitle title={t("manageViews")} lead={t("viewsLead")} actions={<Link href="/tickets" className="rounded-md border-2 border-primary px-5 py-2.5 font-semibold text-primary hover:bg-sage-light">{tc("back")}</Link>} />
      <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
      {loading && !data && <Spinner label={tc("loading")} />}
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)}</Notice>}
      {data && data.data.length === 0 && <EmptyState title={t("noViews")} body={t("noViewsBody")} action={t("create")} />}
      {data && data.data.length > 0 && <DataTable caption={t("savedViews")}><thead><tr><th className={th}>{t("viewName")}</th><th className={th}>{t("scope")}</th><th className={th}>{tc("actions")}</th></tr></thead>
        <tbody>{data.data.map((v) => <tr key={v.id}><td className={td}>{v.name}</td><td className={td}><Tag tone={v.shared ? "ok" : "neutral"}>{v.shared ? t("shared") : t("personal")}</Tag></td>
          <td className={td}><div className="flex flex-wrap gap-1"><Link href={`/tickets?${toPageQuery(viewToFilters(v))}`} className="rounded-md border-2 border-primary px-3 py-1 text-xs font-semibold text-primary hover:bg-sage-light">{t("openView")}</Link>
            {canChange(v) && <><Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => { setEdit(v); setName(v.name); setShared(v.shared); }}>{tc("edit")}</Button>
              <Button variant="danger" type="button" className="px-3! py-1! text-xs" onClick={() => setDel(v)}>{tc("delete")}</Button></>}</div></td></tr>)}</tbody></DataTable>}
      <Modal open={!!edit} title={tc("edit")} onClose={() => setEdit(null)}>
        <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void run(() => api(`/api/saved-views/${edit!.id}`, { method: "PATCH", body: { name: name.trim(), ...(isStaff(user?.role) ? { shared } : {}) } }), () => setEdit(null)); }}>
          <TextField label={t("viewName")} value={name} onChange={setName} required />
          {isStaff(user?.role) && <Checkbox label={t("shareView")} hint={t("shareViewHint")} checked={shared} onChange={setShared} />}
          <div className="flex justify-end gap-2"><Button variant="secondary" type="button" onClick={() => setEdit(null)}>{tc("cancel")}</Button><Button type="submit" disabled={busy || !name.trim()}>{tc("save")}</Button></div>
        </form>
      </Modal>
      <ConfirmDialog open={!!del} title={tc("delete")} body={`${del?.name ?? ""}. ${t("confirmDeleteView")}`} confirmLabel={tc("delete")} cancelLabel={tc("cancel")} busy={busy}
        onCancel={() => setDel(null)} onConfirm={() => void run(() => api(`/api/saved-views/${del!.id}`, { method: "DELETE" }), () => setDel(null))} />
    </>
  );
}
