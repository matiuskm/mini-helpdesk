"use client";
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { useRequireUser } from "@/lib/auth";
import type { GuardOpts } from "@/lib/guard";
import { AppShell } from "./AppShell";
import { Spinner } from "./ui";

/** Layout halaman terautentikasi: guard sesi/peran + AppShell. Backend tetap otoritatif. */
export function Protected({ children, ...opts }: GuardOpts & { children: ReactNode }) {
  const t = useTranslations("common");
  const { user, loading } = useRequireUser(opts);
  if (loading || !user) return <div className="p-8"><Spinner label={t("loading")} /></div>;
  return <AppShell>{children}</AppShell>;
}

/** Guard tambahan untuk subpohon (mis. /admin) tanpa AppShell kedua. */
export function RoleGate({ roles, children }: { roles: readonly string[]; children: ReactNode }) {
  const t = useTranslations("common");
  const { user, loading } = useRequireUser({ roles });
  if (loading || !user) return <Spinner label={t("loading")} />;
  return <>{children}</>;
}
