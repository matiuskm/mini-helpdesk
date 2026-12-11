"use client";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { useAuth, useRequireUser } from "@/lib/auth";
import { ChangePasswordForm } from "@/components/PasswordFields";
import { Button, Card, Notice, Spinner } from "@/components/ui";

/** Halaman paksa ganti password (must_change_password). Tidak memakai AppShell agar tidak ada navigasi yang akan memantul balik. */
export default function ChangePasswordPage() {
  const t = useTranslations("auth");
  const ta = useTranslations("account");
  const tc = useTranslations("common");
  const ts = useTranslations("shell");
  const router = useRouter();
  const { setUser, logout } = useAuth();
  const { user, loading } = useRequireUser({ allowMustChange: true });
  if (loading || !user) return <Spinner label={tc("loading")} />;
  return (
    <Card>
      <h1 className="mb-3 text-2xl">{ta("passwordTitle")}</h1>
      {user.must_change_password && <div className="mb-4"><Notice kind="info">{t("passwordChangeRequired")}</Notice></div>}
      <ChangePasswordForm submitLabel={ta("passwordTitle")} onChanged={(u) => { setUser(u); router.replace("/"); }} />
      <div className="mt-4"><Button variant="secondary" type="button" onClick={async () => { await logout(); router.replace("/login"); }}>{ts("logout")}</Button></div>
    </Card>
  );
}
