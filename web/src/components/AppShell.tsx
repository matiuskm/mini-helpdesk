"use client";
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Link, usePathname, useRouter } from "@/i18n/navigation";
import { ShieldCheck, LogOut, UserCircle } from "lucide-react";
import { useAuth } from "@/lib/auth";
import { api } from "@/lib/api";
import { ThemeSwitch } from "./ThemeSwitch";
import { LocaleSwitch } from "./LocaleSwitch";

export function AppShell({ children }: { children: ReactNode }) {
  const t = useTranslations("shell");
  const ts = useTranslations("settings");
  const { user, logout, theme, changeTheme } = useAuth();
  const pathname = usePathname();
  const router = useRouter();

  const link = (href: string, label: string) => {
    const active = pathname === href || (href !== "/" && pathname.startsWith(href));
    return (
      <Link key={href} href={href} aria-current={active ? "page" : undefined}
        className={`rounded-md px-3 py-1.5 text-sm font-medium ${active ? "bg-primary text-on-primary" : "hover:bg-sage-light"}`}>
        {label}
      </Link>
    );
  };

  return (
    <div className="min-h-dvh">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:left-2 focus:top-2 focus:z-50 focus:rounded-md focus:bg-surface focus:p-2">{t("skip")}</a>
      <header className="layer-raised sticky top-0 z-40 flex flex-wrap items-center gap-3 px-4 py-3">
        <Link href="/" className="flex items-center gap-2 text-lg font-bold text-primary"><ShieldCheck aria-hidden />IT Helpdesk</Link>
        <nav aria-label={t("menu")} className="flex flex-wrap items-center gap-1">
          {link("/", t("home"))}
          {user?.role === "admin" && (<>
            {link("/admin/users", t("users"))}
            {link("/admin/teams", t("teams"))}
            {link("/admin/departments", t("departments"))}
            {link("/admin/audit", t("audit"))}
            {link("/admin/settings/security", t("security"))}
          </>)}
        </nav>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <LocaleSwitch />
          <ThemeSwitch current={theme} legend={ts("theme")}
            labels={{ light: ts("light"), dark: ts("dark"), system: ts("system") }}
            onChange={(th) => changeTheme(th, !!user)} />
          {user && (
            <>
              <Link href="/profile" className="flex items-center gap-1 rounded-md px-2 py-1 text-sm hover:bg-sage-light"><UserCircle size={18} aria-hidden />{user.name}</Link>
              <button type="button" className="flex items-center gap-1 rounded-md px-2 py-1 text-sm hover:bg-sage-light"
                onClick={async () => { await logout(); router.replace("/login"); }}>
                <LogOut size={16} aria-hidden />{t("logout")}
              </button>
            </>
          )}
        </div>
      </header>
      <main id="main" className="mx-auto max-w-6xl px-4 py-6">{children}</main>
    </div>
  );
}
