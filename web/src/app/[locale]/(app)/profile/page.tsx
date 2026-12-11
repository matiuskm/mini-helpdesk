"use client";
import { useMemo, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Link, usePathname, useRouter } from "@/i18n/navigation";
import { api, type User } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useApi } from "@/lib/useApi";
import { fieldMessages, formatDateTime, messageFor } from "@/lib/format";
import type { SessionInfo } from "@/lib/types";
import type { Theme } from "@/lib/theme";
import { ChangePasswordForm } from "@/components/PasswordFields";
import dynamic from "next/dynamic";
import { Button, Card, ConfirmDialog, DataTable, Modal, Notice, PageTitle, SelectField, Spinner, Tag, TextField, td, th } from "@/components/ui";

const RecoveryCodes = dynamic(() => import("@/components/RecoveryCodes").then((m) => m.RecoveryCodes));

function timezones(): string[] {
  try { return (Intl as unknown as { supportedValuesOf: (k: string) => string[] }).supportedValuesOf("timeZone"); } catch { return ["Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura", "UTC"]; }
}

function PreferencesCard({ user }: { user: User }) {
  const t = useTranslations("account");
  const ts = useTranslations("settings");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const tr = useTranslations("roles");
  const tc = useTranslations("common");
  const { setUser, changeTheme } = useAuth();
  const router = useRouter();
  const pathname = usePathname();
  const [locale, setLocale] = useState<string>(user.locale);
  const [theme, setTheme] = useState<Theme>(user.theme);
  const [tz, setTz] = useState(user.timezone);
  const [phone, setPhone] = useState(user.phone ?? "");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});
  const [ok, setOk] = useState(false);
  const zones = useMemo(timezones, []);

  async function save(e: FormEvent) {
    e.preventDefault();
    setErr(""); setOk(false); setFields({}); setBusy(true);
    try {
      const r = await api<{ user: User }>("/api/me", { method: "PATCH", body: { locale, theme, timezone: tz, phone } });
      setUser(r.user);
      changeTheme(r.user.theme, false);
      setOk(true);
      if (r.user.locale !== user.locale) router.replace(pathname, { locale: r.user.locale });
    } catch (e) {
      setFields(fieldMessages(e, tf));
      setErr(messageFor(e, te));
    } finally { setBusy(false); }
  }

  return (
    <Card title={t("profile")}>
      <dl className="mb-4 grid gap-x-6 gap-y-2 text-sm sm:grid-cols-2">
        <div><dt className="text-muted">{t("name")}</dt><dd className="font-medium">{user.name}</dd></div>
        <div><dt className="text-muted">{t("email")}</dt><dd className="font-medium">{user.email}</dd></div>
        <div><dt className="text-muted">{t("role")}</dt><dd className="font-medium">{tr(user.role)}</dd></div>
        <div><dt className="text-muted">{t("location")}</dt><dd className="font-medium">{user.location ?? "—"}</dd></div>
      </dl>
      <form onSubmit={save} className="grid gap-4 sm:grid-cols-2" noValidate>
        <SelectField label={t("language")} value={locale} onChange={setLocale} options={[{ value: "id", label: "Bahasa Indonesia" }, { value: "en", label: "English" }]} error={fields.locale} />
        <SelectField label={t("theme")} value={theme} onChange={(v) => setTheme(v as Theme)} options={[{ value: "light", label: ts("light") }, { value: "dark", label: ts("dark") }, { value: "system", label: ts("system") }]} error={fields.theme} />
        <div>
          <TextField label={t("timezone")} value={tz} onChange={setTz} error={fields.timezone} autoComplete="off" list="tz-list" />
          <datalist id="tz-list">{zones.map((z) => <option key={z} value={z} />)}</datalist>
        </div>
        <TextField label={t("phone")} value={phone} onChange={setPhone} error={fields.phone} autoComplete="tel" maxLength={40} />
        <div className="sm:col-span-2" aria-live="polite">
          {err && <Notice kind="error">{err}</Notice>}{ok && <Notice kind="success">{t("profileSaved")}</Notice>}
        </div>
        <div className="sm:col-span-2"><Button type="submit" disabled={busy}>{tc("save")}</Button></div>
      </form>
    </Card>
  );
}

function TwoFactorCard({ user }: { user: User }) {
  const t = useTranslations("account");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const { setUser } = useAuth();
  const [mode, setMode] = useState<null | "disable" | "regen">(null);
  const [pw, setPw] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);

  function close() { setMode(null); setPw(""); setErr(""); }
  async function run(e: FormEvent) {
    e.preventDefault();
    setBusy(true); setErr("");
    try {
      if (mode === "disable") {
        await api("/api/auth/2fa/disable", { method: "POST", body: { password: pw } });
        setUser({ ...user, totp_enabled: false });
        setMsg(t("twofaDisabled"));
      } else {
        const r = await api<{ recovery_codes: string[] }>("/api/auth/2fa/recovery-codes", { method: "POST", body: { password: pw } });
        setCodes(r.recovery_codes);
        setMsg(t("regenDone"));
      }
      close();
    } catch (e) { setPw(""); setErr(messageFor(e, te)); } finally { setBusy(false); }
  }

  return (
    <Card title={t("twofaTitle")}>
      <p className="mb-3 flex flex-wrap items-center gap-2 text-sm">
        <Tag tone={user.totp_enabled ? "ok" : "warn"}>{user.totp_enabled ? t("twofaOn") : t("twofaOff")}</Tag>
        {user.two_factor_required && <span className="text-muted">{t("twofaRequired")}</span>}
      </p>
      <div aria-live="polite">{msg && <div className="mb-3"><Notice kind="success">{msg}</Notice></div>}</div>
      {user.totp_enabled ? (
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" type="button" onClick={() => setMode("regen")}>{t("regenCodes")}</Button>
          {!user.two_factor_required && <Button variant="danger" type="button" onClick={() => setMode("disable")}>{t("twofaDisable")}</Button>}
        </div>
      ) : (
        <Link href="/2fa/setup" className="inline-block rounded-md border-2 border-primary bg-primary px-5 py-2.5 font-semibold text-on-primary">{t("twofaEnable")}</Link>
      )}
      <Modal open={mode !== null} title={mode === "disable" ? t("twofaDisable") : t("regenCodes")} onClose={close}>
        <form onSubmit={run} className="space-y-4" noValidate>
          <TextField label={t("confirmPassword2")} type="password" value={pw} onChange={setPw} autoComplete="current-password" required />
          <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" type="button" onClick={close}>{tc("cancel")}</Button>
            <Button type="submit" variant={mode === "disable" ? "danger" : "primary"} disabled={busy || !pw}>{tc("confirm")}</Button>
          </div>
        </form>
      </Modal>
      <Modal open={codes !== null} title={t("regenCodes")} onClose={() => setCodes(null)}>
        {codes && <RecoveryCodes codes={codes} doneLabel={tc("close")} onDone={() => setCodes(null)} />}
      </Modal>
    </Card>
  );
}

function SessionsCard() {
  const t = useTranslations("account");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const router = useRouter();
  const { locale } = useParams<{ locale: string }>();
  const { setUser } = useAuth();
  const { data, loading, error, reload } = useApi<{ sessions: SessionInfo[] }>("/api/auth/sessions");
  const [confirmAll, setConfirmAll] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  async function revoke(handle: string) {
    setErr(""); setBusy(true);
    try { await api("/api/auth/sessions/revoke", { method: "POST", body: { handle } }); reload(); }
    catch (e) { setErr(messageFor(e, te)); } finally { setBusy(false); }
  }
  async function logoutAll() {
    setBusy(true);
    try { await api("/api/auth/logout-all", { method: "POST", body: {} }); setUser(null); router.replace("/login"); }
    catch (e) { setErr(messageFor(e, te)); setConfirmAll(false); } finally { setBusy(false); }
  }

  return (
    <Card title={t("sessionsTitle")} actions={<Button variant="danger" type="button" onClick={() => setConfirmAll(true)}>{t("logoutAll")}</Button>}>
      <p className="mb-3 text-sm text-muted">{t("logoutAllHelp")}</p>
      <div aria-live="polite">{(err || error !== undefined) && <div className="mb-3"><Notice kind="error">{err || messageFor(error, te)}</Notice></div>}</div>
      {loading && !data ? <Spinner label={tc("loading")} /> : (
        <DataTable caption={t("sessionsTitle")}>
          <thead><tr><th className={th}>{t("agent")}</th><th className={th}>{t("ip")}</th><th className={th}>{t("lastActive")}</th><th className={th}><span className="sr-only">{tc("actions")}</span></th></tr></thead>
          <tbody>
            {data?.sessions.map((s) => (
              <tr key={s.handle}>
                <td className={`${td} max-w-xs break-words`}>{s.user_agent || "—"} {s.current && <Tag tone="ok">{t("current")}</Tag>}</td>
                <td className={td}>{s.ip || "—"}</td>
                <td className={td}>{formatDateTime(s.last_activity, locale)}</td>
                <td className={td}>{!s.current && <Button variant="secondary" type="button" className="px-3! py-1!" disabled={busy} onClick={() => revoke(s.handle)}>{t("revoke")}</Button>}</td>
              </tr>
            ))}
          </tbody>
        </DataTable>
      )}
      <ConfirmDialog open={confirmAll} title={t("logoutAll")} body={t("logoutAllHelp")} confirmLabel={t("logoutAll")} cancelLabel={tc("cancel")} busy={busy} onConfirm={logoutAll} onCancel={() => setConfirmAll(false)} />
    </Card>
  );
}

export default function ProfilePage() {
  const t = useTranslations("account");
  const { user, setUser } = useAuth();
  if (!user) return null;
  return (
    <div className="space-y-6">
      <PageTitle title={t("title")} />
      <PreferencesCard user={user} />
      <Card title={t("passwordTitle")}><ChangePasswordForm submitLabel={t("passwordTitle")} onChanged={setUser} /></Card>
      <TwoFactorCard user={user} />
      <SessionsCard />
    </div>
  );
}
