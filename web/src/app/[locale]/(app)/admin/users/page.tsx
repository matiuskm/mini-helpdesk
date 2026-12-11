"use client";
import { useEffect, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Link } from "@/i18n/navigation";
import { api, type Page, type Role } from "@/lib/api";
import { fieldMessages, formatDateTime, messageFor } from "@/lib/format";
import { qs } from "@/lib/query";
import { useApi, useDebounced } from "@/lib/useApi";
import type { AdminUser, Department, OneTimeCredential } from "@/lib/types";
import { OneTimeSecret } from "@/components/OneTimeSecret";
import dynamic from "next/dynamic";
import { Button, ConfirmDialog, DataTable, EmptyState, Modal, Notice, PageTitle, Pagination, SelectField, Spinner, Tag, TextField, td, th } from "@/components/ui";

// Dialog form dimuat saat dibutuhkan (menjaga bundle awal halaman kecil).
const UserFormModal = dynamic(() => import("@/components/UserFormModal").then((m) => m.UserFormModal));
const ROLES: Role[] = ["employee", "agent", "team_lead", "admin"];
const PER_PAGE = 20;

type Action = { kind: "deactivate" | "activate" | "reset-password" | "reset-2fa"; user: AdminUser };

export default function UsersPage() {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const tr = useTranslations("roles");
  const te = useTranslations("errors");
  const { locale } = useParams<{ locale: string }>();
  const [q, setQ] = useState("");
  const [role, setRole] = useState("");
  const [status, setStatus] = useState("");
  const [dept, setDept] = useState("");
  const [page, setPage] = useState(1);
  const dq = useDebounced(q);
  const { data, loading, error, reload } = useApi<Page<AdminUser>>(`/api/admin/users${qs({ q: dq.trim(), role, status, department_id: dept, page, per_page: PER_PAGE })}`);
  const depts = useApi<{ data: Department[] }>("/api/admin/departments");
  const deptList = depts.data?.data ?? [];
  const deptName = (id: string | null) => deptList.find((d) => d.id === id)?.name ?? "—";

  const [form, setForm] = useState<{ open: boolean; user: AdminUser | null }>({ open: false, user: null });
  const [action, setAction] = useState<Action | null>(null);
  const [busy, setBusy] = useState(false);
  const [flash, setFlash] = useState<{ kind: "success" | "error"; text: string } | null>(null);
  const [secret, setSecret] = useState<{ email: string; cred: OneTimeCredential } | null>(null);

  const filter = (setter: (v: string) => void) => (v: string) => { setter(v); setPage(1); };

  async function runAction() {
    if (!action) return;
    setBusy(true);
    const { kind, user } = action;
    try {
      const r = await api<OneTimeCredential>(`/api/admin/users/${user.id}/${kind}`, { method: "POST", body: {} });
      setAction(null);
      if (kind === "reset-password") setSecret({ email: user.email, cred: r });
      else setFlash({ kind: "success", text: t("userSaved") });
      reload();
    } catch (e) {
      setAction(null);
      setFlash({ kind: "error", text: messageFor(e, te) });
    } finally { setBusy(false); }
  }

  const confirmText: Record<Action["kind"], string> = {
    deactivate: t("confirmDeactivate"), activate: t("confirmActivate"), "reset-password": t("confirmResetPw"), "reset-2fa": t("confirmReset2fa"),
  };
  const actionLabel: Record<Action["kind"], string> = { deactivate: t("deactivate"), activate: t("activate"), "reset-password": t("resetPassword"), "reset-2fa": t("reset2fa") };
  const total = data?.meta.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PER_PAGE));

  return (
    <>
      <PageTitle title={t("usersTitle")} actions={<>
        <Link href="/admin/users/import" className="rounded-md border-2 border-primary px-5 py-2.5 font-semibold text-primary hover:bg-sage-light">{t("import")}</Link>
        <Button type="button" onClick={() => setForm({ open: true, user: null })}>{t("newUser")}</Button>
      </>} />

      <form role="search" onSubmit={(e) => e.preventDefault()} className="layer-raised mb-4 grid gap-3 rounded-xl p-4 sm:grid-cols-2 lg:grid-cols-4">
        <TextField label={tc("search")} value={q} onChange={filter(setQ)} hint={t("searchUsers")} />
        <SelectField label={t("filterRole")} value={role} onChange={filter(setRole)} options={[{ value: "", label: tc("all") }, ...ROLES.map((r) => ({ value: r, label: tr(r) }))]} />
        <SelectField label={t("filterDept")} value={dept} onChange={filter(setDept)} options={[{ value: "", label: tc("all") }, ...deptList.map((d) => ({ value: d.id, label: d.name }))]} />
        <SelectField label={t("filterStatus")} value={status} onChange={filter(setStatus)} options={[{ value: "", label: tc("all") }, { value: "active", label: tc("active") }, { value: "inactive", label: tc("inactive") }]} />
      </form>

      <div aria-live="polite" className="mb-3">{flash && <Notice kind={flash.kind}>{flash.text}</Notice>}</div>
      {error !== undefined && !data && <Notice kind="error">{messageFor(error, te)} <button type="button" className="font-semibold underline" onClick={reload}>{tc("retry")}</button></Notice>}
      {loading && !data && <Spinner label={tc("loading")} />}
      {data && data.data.length === 0 && <EmptyState title={t("empty")} body={t("emptyBody")} action={t("newUser")} />}
      {data && data.data.length > 0 && (
        <div aria-busy={loading}>
          <DataTable caption={t("usersTitle")}>
            <thead><tr>
              <th className={th}>{tc("name")}</th><th className={th}>{tc("role")}</th><th className={th}>{tc("department")}</th>
              <th className={th}>{tc("status")}</th><th className={th}>{t("twofa")}</th><th className={th}>{t("lastLogin")}</th><th className={th}>{tc("actions")}</th>
            </tr></thead>
            <tbody>
              {data.data.map((u) => (
                <tr key={u.id}>
                  <td className={td}><span className="font-medium">{u.name}</span><br /><span className="text-muted">{u.email}</span></td>
                  <td className={td}>{tr(u.role)}</td>
                  <td className={td}>{deptName(u.department_id)}</td>
                  <td className={td}><Tag tone={u.is_active ? "ok" : "bad"}>{u.is_active ? tc("active") : tc("inactive")}</Tag></td>
                  <td className={td}>{u.totp_enabled ? <Tag tone="ok">{t("twofaOn")}</Tag> : <Tag>{t("twofaOff")}</Tag>}</td>
                  <td className={td}>{u.last_login_at ? formatDateTime(u.last_login_at, locale) : tc("never")}</td>
                  <td className={td}>
                    <div className="flex flex-wrap gap-1">
                      <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => setForm({ open: true, user: u })}>{tc("edit")}</Button>
                      <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => setAction({ kind: u.is_active ? "deactivate" : "activate", user: u })}>{u.is_active ? t("deactivate") : t("activate")}</Button>
                      <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => setAction({ kind: "reset-password", user: u })}>{t("resetPassword")}</Button>
                      {u.totp_enabled && <Button variant="secondary" type="button" className="px-3! py-1! text-xs" onClick={() => setAction({ kind: "reset-2fa", user: u })}>{t("reset2fa")}</Button>}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
          <Pagination page={page} perPage={PER_PAGE} total={total} onPage={setPage}
            labels={{ prev: tc("prev"), next: tc("nextPage"), status: tc("page", { page, pages }), total: tc("total", { count: total }) }} />
        </div>
      )}

      <UserFormModal open={form.open} user={form.user} departments={deptList} onClose={() => setForm({ open: false, user: null })}
        onSaved={(u, cred) => {
          setForm({ open: false, user: null });
          setFlash({ kind: "success", text: t("userSaved") });
          if (cred && (cred.token || cred.temp_password)) setSecret({ email: u.email, cred });
          reload();
        }} />
      <ConfirmDialog open={!!action} title={action ? actionLabel[action.kind] : ""} body={action ? `${action.user.name} (${action.user.email}). ${confirmText[action.kind]}` : ""}
        confirmLabel={action ? actionLabel[action.kind] : ""} cancelLabel={tc("cancel")} busy={busy} danger={action?.kind !== "activate"} onConfirm={runAction} onCancel={() => setAction(null)} />
      <Modal open={!!secret} title={t("credentialTitle")} onClose={() => setSecret(null)}>
        {secret && <>
          <p className="mb-3 text-sm">{secret.email}</p>
          <OneTimeSecret cred={secret.cred} email={secret.email} />
          <div className="mt-5 flex justify-end"><Button type="button" onClick={() => setSecret(null)}>{t("done")}</Button></div>
        </>}
      </Modal>
    </>
  );
}
