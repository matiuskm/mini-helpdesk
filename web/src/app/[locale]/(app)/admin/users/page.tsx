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
import { UserPicker, type PickedUser } from "@/components/UserPicker";
import { Button, ConfirmDialog, DataTable, EmptyState, Modal, Notice, PageTitle, Pagination, SelectField, Spinner, Tag, TextField, td, th } from "@/components/ui";

const ROLES: Role[] = ["employee", "agent", "team_lead", "admin"];
const PER_PAGE = 20;

type FormState = { email: string; name: string; role: string; department_id: string; location: string; phone: string; locale: string; timezone: string };

function UserFormModal({ open, user, departments, onClose, onSaved }: {
  open: boolean; user: AdminUser | null; departments: Department[]; onClose: () => void;
  onSaved: (u: AdminUser, cred?: OneTimeCredential) => void;
}) {
  const t = useTranslations("admin");
  const tc = useTranslations("common");
  const tr = useTranslations("roles");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const [f, setF] = useState<FormState>({ email: "", name: "", role: "employee", department_id: "", location: "", phone: "", locale: "id", timezone: "Asia/Jakarta" });
  const [manager, setManager] = useState<PickedUser | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});

  useEffect(() => {
    if (!open) return;
    setErr(""); setFields({}); setManager(null);
    setF(user
      ? { email: user.email, name: user.name, role: user.role, department_id: user.department_id ?? "", location: user.location ?? "", phone: user.phone ?? "", locale: user.locale, timezone: user.timezone }
      : { email: "", name: "", role: "employee", department_id: "", location: "", phone: "", locale: "id", timezone: "Asia/Jakarta" });
    if (user?.manager_id) {
      api<{ user: AdminUser }>(`/api/admin/users/${user.manager_id}`).then((r) => setManager({ id: r.user.id, name: r.user.name, email: r.user.email }), () => undefined);
    }
  }, [open, user]);

  const set = (k: keyof FormState) => (v: string) => setF((p) => ({ ...p, [k]: v }));

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr(""); setFields({}); setBusy(true);
    const body = { ...f, manager_id: manager?.id ?? "" };
    try {
      if (user) {
        const r = await api<{ user: AdminUser }>(`/api/admin/users/${user.id}`, { method: "PATCH", body });
        onSaved(r.user);
      } else {
        const r = await api<{ user: AdminUser } & OneTimeCredential>("/api/admin/users", { method: "POST", body });
        onSaved(r.user, { token: r.token, expires_at: r.expires_at, temp_password: r.temp_password });
      }
    } catch (e) {
      setFields(fieldMessages(e, tf));
      setErr(messageFor(e, te));
    } finally { setBusy(false); }
  }

  return (
    <Modal open={open} title={user ? t("userEdit") : t("newUser")} onClose={onClose} wide>
      <form onSubmit={submit} className="grid gap-4 sm:grid-cols-2" noValidate>
        <TextField label={tc("email")} type="email" value={f.email} onChange={set("email")} required error={fields.email} autoComplete="off" />
        <TextField label={tc("name")} value={f.name} onChange={set("name")} required error={fields.name} autoComplete="off" />
        <SelectField label={tc("role")} value={f.role} onChange={set("role")} error={fields.role} options={ROLES.map((r) => ({ value: r, label: tr(r) }))} />
        <SelectField label={tc("department")} value={f.department_id} onChange={set("department_id")} error={fields.department_id}
          options={[{ value: "", label: t("noDept") }, ...departments.map((d) => ({ value: d.id, label: d.name }))]} />
        <div className="sm:col-span-2"><UserPicker label={t("manager")} value={manager} onPick={setManager} placeholder={t("searchUsers")} /></div>
        {fields.manager_id && <p role="alert" className="text-sm text-danger sm:col-span-2">{fields.manager_id}</p>}
        <TextField label={t("location")} value={f.location} onChange={set("location")} error={fields.location} maxLength={100} />
        <TextField label={t("phone")} value={f.phone} onChange={set("phone")} error={fields.phone} maxLength={40} />
        <SelectField label={t("locale")} value={f.locale} onChange={set("locale")} error={fields.locale} options={[{ value: "id", label: "Bahasa Indonesia" }, { value: "en", label: "English" }]} />
        <TextField label={t("timezone")} value={f.timezone} onChange={set("timezone")} error={fields.timezone} />
        <div className="sm:col-span-2" aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
        <div className="flex justify-end gap-2 sm:col-span-2">
          <Button variant="secondary" type="button" onClick={onClose}>{tc("cancel")}</Button>
          <Button type="submit" disabled={busy}>{user ? tc("save") : tc("create")}</Button>
        </div>
      </form>
    </Modal>
  );
}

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
