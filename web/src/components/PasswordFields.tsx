"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { ApiError, api, type User } from "@/lib/api";
import { fieldMessages, messageFor } from "@/lib/format";
import { checkNewPassword } from "@/lib/password";
import { Button, Notice, TextField } from "./ui";

/** Formulir ganti password (dipakai /change-password dan /profile). Sukses -> onChanged(user baru). */
export function ChangePasswordForm({ onChanged, submitLabel }: { onChanged: (u: User) => void; submitLabel: string }) {
  const t = useTranslations("account");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const [cur, setCur] = useState("");
  const [pw, setPw] = useState("");
  const [pw2, setPw2] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [ok, setOk] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr(""); setOk(false);
    const local = checkNewPassword(pw, pw2);
    if (local) { setFields(local === "mismatch" ? { confirm: t("mismatch") } : { new_password: tf(local) }); return; }
    setFields({}); setBusy(true);
    try {
      const r = await api<{ user: User }>("/api/auth/password", { method: "POST", body: { current_password: cur, new_password: pw } });
      setCur(""); setPw(""); setPw2(""); setOk(true);
      onChanged(r.user);
    } catch (e) {
      if (e instanceof ApiError && e.code === "auth.invalid_credentials") { setFields({ current_password: t("wrongCurrent") }); return; }
      setFields(fieldMessages(e, tf));
      setErr(e instanceof ApiError && e.status === 422 ? te("validation") : messageFor(e, te));
    } finally { setBusy(false); }
  }

  return (
    <form onSubmit={submit} className="space-y-4" noValidate>
      <p className="text-sm text-muted">{t("passwordRules")}</p>
      <TextField label={t("currentPassword")} type="password" value={cur} onChange={setCur} autoComplete="current-password" required error={fields.current_password} />
      <TextField label={t("newPassword")} type="password" value={pw} onChange={setPw} autoComplete="new-password" required error={fields.new_password} />
      <TextField label={t("confirmPassword")} type="password" value={pw2} onChange={setPw2} autoComplete="new-password" required error={fields.confirm} />
      <div aria-live="polite">{err && <Notice kind="error">{err}</Notice>}{ok && <Notice kind="success">{t("passwordChanged")}</Notice>}</div>
      <Button type="submit" disabled={busy || !cur || !pw}>{submitLabel}</Button>
    </form>
  );
}
