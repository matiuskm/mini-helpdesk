"use client";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { usePathname, useRouter } from "@/i18n/navigation";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";

export function LocaleSwitch() {
  const t = useTranslations("settings");
  const pathname = usePathname();
  const params = useParams<{ locale: string }>();
  const { user } = useAuth();
  const router = useRouter();
  const other = params.locale === "id" ? "en" : "id";
  return (
    <button type="button" aria-label={`${t("language")}: ${other.toUpperCase()}`}
      className="rounded-md border border-line px-3 py-1 text-sm font-semibold hover:bg-sage-light"
      onClick={() => {
        if (user) void api("/api/me", { method: "PATCH", body: { locale: other } }).catch(() => undefined);
        router.replace(pathname, { locale: other });
      }}>
      {other.toUpperCase()}
    </button>
  );
}

