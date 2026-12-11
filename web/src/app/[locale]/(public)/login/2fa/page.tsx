"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { api, ApiError, type LoginResult } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { messageFor } from "@/lib/format";
import { normalizeRecoveryCode, normalizeTotp } from "@/lib/twofa";
import { Button, Card, Notice, TextField } from "@/components/ui";

export default function TwoFactorPage() {
  const t = useTranslations("auth");
  const te = useTranslations("errors");
  const router = useRouter();
  const { setUser } = useAuth();
  const [recovery, setRecovery] = useState(false);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [expired, setExpired] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr(""); setBusy(true);
    try {
      const body = recovery ? { recovery_code: normalizeRecoveryCode(code) } : { code: normalizeTotp(code) };
      const r = await api<LoginResult>("/api/auth/2fa/verify", { method: "POST", body });
      if (r.status === "ok") {
        setCode("");
        setUser(r.user);
        if (r.user.must_change_password) router.replace("/change-password");
        else router.replace("/", { locale: r.user.locale });
      }
    } catch (e) {
      setCode("");
      if (e instanceof ApiError && e.code === "auth.session_expired") setExpired(true);
      setErr(messageFor(e, te));
    } finally { setBusy(false); }
  }

  return (
    <Card>
      <h1 className="mb-1 text-2xl">{t("twofaTitle")}</h1>
      <p className="mb-5 text-sm text-muted">{recovery ? t("recoveryHint") : t("twofaLead")}</p>
      <form onSubmit={submit} className="space-y-4" noValidate>
        {recovery
          ? <TextField label={t("recoveryCode")} value={code} onChange={setCode} autoComplete="off" required />
          : <TextField label={t("code")} value={code} onChange={setCode} autoComplete="one-time-code" inputMode="numeric" maxLength={7} required />}
        <div aria-live="assertive">{err && <Notice kind="error">{expired ? t("expired") : err}</Notice>}</div>
        <Button type="submit" className="w-full" disabled={busy || !code}>{t("verify")}</Button>
      </form>
      <div className="mt-4 flex flex-wrap justify-between gap-2 text-sm">
        <button type="button" className="font-medium text-primary underline" onClick={() => { setRecovery(!recovery); setCode(""); setErr(""); }}>
          {recovery ? t("useCode") : t("useRecovery")}
        </button>
        <Link href="/login" className="font-medium text-primary underline">{t("backToLogin")}</Link>
      </div>
    </Card>
  );
}
