"use client";
import { useEffect, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import { api, ApiError } from "@/lib/api";
import { fieldMessages, messageFor } from "@/lib/format";
import { checkNewPassword } from "@/lib/password";
import { Button, Card, Notice, TextField } from "@/components/ui";

export default function ResetPasswordPage() {
  const t = useTranslations("auth");
  const ta = useTranslations("account");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const [token, setToken] = useState<string | null>(null);
  const [checked, setChecked] = useState(false);
  const [pw, setPw] = useState("");
  const [pw2, setPw2] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [done, setDone] = useState(false);
  const [invalid, setInvalid] = useState(false);

  // Token diambil dari fragment URL (#token=) lalu segera dihapus dari address bar/riwayat; setelah itu hanya ada di memori.
  useEffect(() => {
    const tk = new URLSearchParams(window.location.hash.replace(/^#/, "")).get("token");
    if (tk) { setToken(tk); window.history.replaceState(null, "", window.location.pathname + window.location.search); }
    setChecked(true);
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr("");
    const local = checkNewPassword(pw, pw2);
    if (local) { setFields(local === "mismatch" ? { confirm: ta("mismatch") } : { password: tf(local) }); return; }
    setFields({}); setBusy(true);
    try {
      await api("/api/auth/reset-password", { method: "POST", body: { token, password: pw } });
      setToken(null); setPw(""); setPw2(""); setDone(true);
    } catch (e) {
      // 422 (kebijakan password): token belum habis, pengguna boleh mencoba lagi.
      if (e instanceof ApiError && e.code === "auth.invalid_reset_token") { setInvalid(true); setToken(null); }
      else { setFields(fieldMessages(e, tf)); setErr(messageFor(e, te)); }
    } finally { setBusy(false); }
  }

  if (!checked) return null;
  if (done) {
    return <Card><div aria-live="polite"><Notice kind="success">{t("resetDone")}</Notice></div><p className="mt-4"><Link href="/login" className="font-medium text-primary underline">{t("backToLogin")}</Link></p></Card>;
  }
  if (!token || invalid) {
    return (
      <Card>
        <Notice kind="error">{te("auth.invalid_reset_token")}</Notice>
        <p className="mt-4 flex flex-wrap gap-4 text-sm">
          <Link href="/forgot-password" className="font-medium text-primary underline">{t("forgotTitle")}</Link>
          <Link href="/login" className="font-medium text-primary underline">{t("backToLogin")}</Link>
        </p>
      </Card>
    );
  }
  return (
    <Card>
      <h1 className="mb-1 text-2xl">{t("resetTitle")}</h1>
      <p className="mb-5 text-sm text-muted">{ta("passwordRules")}</p>
      <form onSubmit={submit} className="space-y-4" noValidate>
        <TextField label={ta("newPassword")} type="password" value={pw} onChange={setPw} autoComplete="new-password" required error={fields.password} />
        <TextField label={ta("confirmPassword")} type="password" value={pw2} onChange={setPw2} autoComplete="new-password" required error={fields.confirm} />
        <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
        <Button type="submit" className="w-full" disabled={busy || !pw}>{t("resetSubmit")}</Button>
      </form>
    </Card>
  );
}
