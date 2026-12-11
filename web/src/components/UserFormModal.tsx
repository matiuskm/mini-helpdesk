"use client";
import { useEffect, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { api, type Role } from "@/lib/api";
import { fieldMessages, messageFor } from "@/lib/format";
import type { AdminUser, Department, OneTimeCredential } from "@/lib/types";
import { UserPicker, type PickedUser } from "@/components/UserPicker";
import { Button, Modal, Notice, SelectField, TextField } from "@/components/ui";

const ROLES: Role[] = ["employee", "agent", "team_lead", "admin"];

type FormState = { email: string; name: string; role: string; department_id: string; location: string; phone: string; locale: string; timezone: string };

export function UserFormModal({ open, user, departments, onClose, onSaved }: {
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

