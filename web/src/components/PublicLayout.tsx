"use client";
import type { ReactNode } from "react";
import { useTranslations } from "next-intl";
import { ShieldCheck } from "lucide-react";
import { useAuth } from "@/lib/auth";
import { LocaleSwitch } from "./LocaleSwitch";
import { ThemeSwitch } from "./ThemeSwitch";

/** Kerangka halaman publik (login, reset password, enroll 2FA): kartu terpusat + pilihan bahasa/tema. */
export function PublicLayout({ children }: { children: ReactNode }) {
  const ts = useTranslations("settings");
  const { theme, changeTheme, user } = useAuth();
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
        <span className="flex items-center gap-2 text-lg font-bold text-primary"><ShieldCheck aria-hidden />IT Helpdesk</span>
        <div className="flex flex-wrap items-center gap-2">
          <LocaleSwitch />
          <ThemeSwitch current={theme} legend={ts("theme")} labels={{ light: ts("light"), dark: ts("dark"), system: ts("system") }}
            onChange={(t) => changeTheme(t, !!user)} />
        </div>
      </header>
      <main id="main" className="mx-auto flex w-full max-w-md flex-1 flex-col justify-center px-4 py-8">{children}</main>
    </div>
  );
}
