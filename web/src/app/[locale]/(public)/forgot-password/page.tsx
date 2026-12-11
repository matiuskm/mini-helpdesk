"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import { api, ApiError } from "@/lib/api";
import { messageFor } from "@/lib/format";
import { Button, Card, Notice, TextField } from "@/components/ui";

export default function ForgotPasswordPage() {
  const t = useTranslations("auth");
  const te = useTranslations("errors");
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [sent, setSent] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr(""); setBusy(true);
    try {
      await api("/api/auth/forgot-password", { method: "POST", body: { email: email.trim() } });
      setSent(true);
    } catch (e) {
      // Rate limit tetap ditampilkan; selain itu respons selalu 202 agar akun tidak bisa ditebak.
      if (e instanceof ApiError && e.status === 429) setErr(messageFor(e, te)); else setSent(true);
    } finally { setBusy(false); }
  }

  return (
    <Card>
      <h1 className="mb-1 text-2xl">{t("forgotTitle")}</h1>
      {sent ? (
        <div className="space-y-4" aria-live="polite">
          <Notice kind="success">{t("forgotSent")}</Notice>
          <Link href="/login" className="text-sm font-medium text-primary underline">{t("backToLogin")}</Link>
        </div>
      ) : (
        <>
          <p className="mb-5 text-sm text-muted">{t("forgotLead")}</p>
          <form onSubmit={submit} className="space-y-4" noValidate>
            <TextField label={t("email")} type="email" value={email} onChange={setEmail} autoComplete="username" inputMode="email" required />
            <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
            <Button type="submit" className="w-full" disabled={busy || !email}>{t("forgotSubmit")}</Button>
          </form>
          <p className="mt-4 text-center text-sm"><Link href="/login" className="font-medium text-primary underline">{t("backToLogin")}</Link></p>
        </>
      )}
    </Card>
  );
}
