"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { api } from "@/lib/api";
import { fieldMessages, messageFor } from "@/lib/format";
import { useApi } from "@/lib/useApi";
import type { Department } from "@/lib/types";
import { Button, ConfirmDialog, DataTable, EmptyState, Modal, Notice, PageTitle, Spinner, TextField, td, th } from "@/components/ui";

export default function DepartmentsPage() {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const { data, loading, error, reload } = useApi<{ data: Department[] }>("/api/admin/departments");
  const [edit, setEdit] = useState<{ open: boolean; dept: Department | null }>({ open: false, dept: null });
  const [name, setName] = useState("");
  const [code, setCode] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [del, setDel] = useState<Department | null>(null);
  const [flash, setFlash] = useState<{ kind: "success" | "error"; text: string } | null>(null);

  function open(d: Department | null) { setName(d?.name ?? ""); setCode(d?.code ?? ""); setFields({}); setErr(""); setEdit({ open: true, dept: d }); }

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true); setErr(""); setFields({});
    try {
      if (edit.dept) await api(`/api/admin/departments/${edit.dept.id}`, { method: "PATCH", body: { name, code } });
      else await api("/api/admin/departments", { method: "POST", body: { name, code } });
      setEdit({ open: false, dept: null }); setFlash({ kind: "success", text: tc("saved") }); reload();
    } catch (e) { setFields(fieldMessages(e, tf)); setErr(messageFor(e, te)); } finally { setBusy(false); }
  }
  async function remove() {
    if (!del) return;
    setBusy(true);
    try { await api(`/api/admin/departments/${del.id}`, { method: "DELETE" }); setFlash({ kind: "success", text: tc("saved") }); reload(); }
    catch (e) { setFlash({ kind: "error", text: messageFor(e, te) }); } finally { setBusy(false); setDel(null); }
  }

  return (
    <>
      <PageTitle title={t("deptTitle")} actions={<Button type="button" onClick={() => open(null)}>{t("newDept")}</Button>} />
      <div aria-live="polite" className="mb-3">{flash && <Notice kind={flash.kind}>{flash.text}</Notice>}</div>
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)} <button type="button" className="font-semibold underline" onClick={reload}>{tc("retry")}</button></Notice>}
      {loading && !data && <Spinner label={tc("loading")} />}
      {data && data.data.length === 0 && <EmptyState title={t("deptEmpty")} body={t("deptEmptyBody")} action={t("newDept")} />}
      {data && data.data.length > 0 && (
        <DataTable caption={t("deptTitle")}>
          <thead><tr><th className={th}>{t("deptName")}</th><th className={th}>{t("deptCode")}</th><th className={th}>{t("userCount")}</th><th className={th}>{tc("actions")}</th></tr></thead>
          <tbody>{data.data.map((d) => (
            <tr key={d.id}>
              <td className={td}>{d.name}</td><td className={td}>{d.code}</td><td className={td}>{d.user_count}</td>
              <td className={td}><div className="flex gap-1">
                <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => open(d)}>{tc("edit")}</Button>
                <Button variant="danger" type="button" className="px-3! py-1! text-xs" onClick={() => setDel(d)}>{tc("delete")}</Button>
              </div></td>
            </tr>
          ))}</tbody>
        </DataTable>
      )}
      <Modal open={edit.open} title={edit.dept ? tc("edit") : t("newDept")} onClose={() => setEdit({ open: false, dept: null })}>
        <form onSubmit={save} className="space-y-4" noValidate>
          <TextField label={t("deptName")} value={name} onChange={setName} required error={fields.name} />
          <TextField label={t("deptCode")} value={code} onChange={setCode} required error={fields.code} maxLength={20} />
          <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" type="button" onClick={() => setEdit({ open: false, dept: null })}>{tc("cancel")}</Button>
            <Button type="submit" disabled={busy || !name || !code}>{tc("save")}</Button>
          </div>
        </form>
      </Modal>
      <ConfirmDialog open={!!del} title={tc("delete")} body={`${del?.name ?? ""}. ${t("confirmDeleteDept")}`} confirmLabel={tc("delete")} cancelLabel={tc("cancel")} busy={busy} onConfirm={remove} onCancel={() => setDel(null)} />
    </>
  );
}
