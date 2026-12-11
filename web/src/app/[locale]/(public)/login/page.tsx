"use client";
import { useEffect, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { api, ApiError, type LoginResult } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { messageFor } from "@/lib/format";
import { Button, Card, Notice, TextField } from "@/components/ui";

export default function LoginPage() {
  const t = useTranslations("auth");
  const te = useTranslations("errors");
  const router = useRouter();
  const { user, loading, setUser } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [lockedUntil, setLockedUntil] = useState(0);
  const [now, setNow] = useState(() => Date.now());

  // Sudah login: langsung ke beranda (atau ganti password bila diwajibkan).
  useEffect(() => {
    if (!loading && user) router.replace(user.must_change_password ? "/change-password" : "/");
  }, [loading, user, router]);

  // Hitung mundur lockout supaya tombol tidak mengundang percobaan sia-sia.
  const remaining = Math.max(0, Math.ceil((lockedUntil - now) / 1000));
  useEffect(() => {
    if (!lockedUntil) return;
    const h = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(h);
  }, [lockedUntil]);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setErr(""); setBusy(true);
    try {
      const r = await api<LoginResult>("/api/auth/login", { method: "POST", body: { email: email.trim(), password } });
      setPassword("");
      if (r.status === "needs_2fa") router.push("/login/2fa");
      else if (r.status === "needs_2fa_setup") router.push("/2fa/setup");
      else {
        setUser(r.user);
        if (r.user.must_change_password) router.replace("/change-password");
        else router.replace("/", { locale: r.user.locale });
      }
    } catch (e) {
      setErr(messageFor(e, te));
      if (e instanceof ApiError && e.status === 429) { setNow(Date.now()); setLockedUntil(Date.now() + Math.max(1, e.retryAfter) * 1000); }
    } finally { setBusy(false); }
  }

  return (
    <Card>
      <h1 className="mb-1 text-2xl">{t("loginTitle")}</h1>
      <p className="mb-5 text-sm text-muted">{t("loginLead")}</p>
      <form onSubmit={submit} className="space-y-4" noValidate>
        <TextField label={t("email")} type="email" value={email} onChange={setEmail} autoComplete="username" inputMode="email" required />
        <TextField label={t("password")} type="password" value={password} onChange={setPassword} autoComplete="current-password" required />
        <div aria-live="assertive">{err && <Notice kind="error">{err}{remaining > 0 && <> {t("retryIn", { seconds: remaining })}</>}</Notice>}</div>
        <Button type="submit" className="w-full" disabled={busy || remaining > 0 || !email || !password}>{busy ? t("submitting") : t("submit")}</Button>
      </form>
      <p className="mt-4 text-center text-sm"><Link href="/forgot-password" className="font-medium text-primary underline">{t("forgot")}</Link></p>
      <p className="mt-2 text-center text-sm text-muted">{t("noAccount")}</p>
    </Card>
  );
}
