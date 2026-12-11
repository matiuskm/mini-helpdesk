"use client";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { api, ApiError, type User } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { messageFor } from "@/lib/format";
import { groupSecret, normalizeTotp } from "@/lib/twofa";
import { QrCode } from "@/components/QrCode";
import { RecoveryCodes } from "@/components/RecoveryCodes";
import { Button, Card, Notice, Spinner, TextField } from "@/components/ui";

type Setup = { secret: string; otpauth_uri: string };

export default function TwoFactorSetupPage() {
  const t = useTranslations("auth");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const router = useRouter();
  const { setUser } = useAuth();
  const [setup, setSetup] = useState<Setup | null>(null);
  const [loadErr, setLoadErr] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const started = useRef(false);

  // Sekali saja: setiap panggilan membuat rahasia baru di sesi, jadi jangan dobel (StrictMode).
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    api<Setup>("/api/auth/2fa/setup", { method: "POST", body: {} }).then(setSetup, (e) => {
      if (e instanceof ApiError && e.status === 401) router.replace("/login");
      else setLoadErr(messageFor(e, te));
    });
  }, [router, te]);

  async function confirm(e: FormEvent) {
    e.preventDefault();
    setErr(""); setBusy(true);
    try {
      const r = await api<{ user: User; recovery_codes: string[] }>("/api/auth/2fa/enable", { method: "POST", body: { code: normalizeTotp(code) } });
      setSetup(null); setCode("");
      setUser(r.user);
      setCodes(r.recovery_codes);
    } catch (e) {
      setCode("");
      setErr(messageFor(e, te));
    } finally { setBusy(false); }
  }

  if (codes) {
    return (
      <Card title={t("recoveryTitle")}>
        <RecoveryCodes codes={codes} doneLabel={t("continue")} onDone={() => { setCodes(null); router.replace("/"); }} />
      </Card>
    );
  }
  if (loadErr) {
    return <Card><Notice kind="error">{loadErr}</Notice><p className="mt-4 text-sm"><Link href="/login" className="font-medium text-primary underline">{t("backToLogin")}</Link></p></Card>;
  }
  if (!setup) return <Spinner label={tc("loading")} />;

  return (
    <Card>
      <h1 className="mb-1 text-2xl">{t("setupTitle")}</h1>
      <p className="mb-4 text-sm text-muted">{t("setupLead")}</p>
      <p className="mb-3 text-sm">{t("setupStep1")}</p>
      <div className="mb-3 flex justify-center"><QrCode value={setup.otpauth_uri} alt={t("qrAlt")} /></div>
      <details className="mb-4 text-sm">
        <summary className="cursor-pointer font-medium">{t("secretManual")}</summary>
        <p className="layer-inset mt-2 select-all break-all rounded-md px-3 py-2 font-mono">{groupSecret(setup.secret)}</p>
      </details>
      <p className="mb-3 text-sm">{t("setupStep2")}</p>
      <form onSubmit={confirm} className="space-y-4" noValidate>
        <TextField label={t("code")} value={code} onChange={setCode} autoComplete="one-time-code" inputMode="numeric" maxLength={7} required />
        <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
        <Button type="submit" className="w-full" disabled={busy || normalizeTotp(code).length < 6}>{t("enable")}</Button>
      </form>
    </Card>
  );
}
