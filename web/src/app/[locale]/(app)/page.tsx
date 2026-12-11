"use client";
import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import { useAuth } from "@/lib/auth";
import { Card, PageTitle } from "@/components/ui";

export default function HomePage() {
  const t = useTranslations("home");
  const tr = useTranslations("roles");
  const ts = useTranslations("shell");
  const { user } = useAuth();
  if (!user) return null;
  return (
    <>
      <PageTitle title={t("welcome", { name: user.name })} lead={t("role", { role: tr(user.role) })} />
      <Card>
        <p className="mb-4">{t("body")}</p>
        <div className="flex flex-wrap gap-2">
          <Link href="/profile" className="rounded-md border-2 border-primary px-4 py-2 font-semibold text-primary hover:bg-sage-light">{ts("account")}</Link>
          {user.role === "admin" && <Link href="/admin/users" className="rounded-md border-2 border-primary px-4 py-2 font-semibold text-primary hover:bg-sage-light">{ts("users")}</Link>}
        </div>
      </Card>
    </>
  );
}
