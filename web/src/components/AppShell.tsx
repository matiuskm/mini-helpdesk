"use client";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { Link, usePathname, useRouter } from "@/i18n/navigation";
import { ShieldCheck, LogOut, Menu, UserCircle, X } from "lucide-react";
import { useAuth } from "@/lib/auth";
import { isActive, navItems } from "@/lib/nav";
import { ThemeSwitch } from "./ThemeSwitch";
import { LocaleSwitch } from "./LocaleSwitch";

const DRAWER_ID = "mobile-drawer";

/** Drawer mobile memakai <dialog> modal: fokus terjebak di dalam, Esc menutup, fokus kembali ke tombol pemicu. */
function MobileDrawer({ open, onClose, trigger }: { open: boolean; onClose: () => void; trigger: React.RefObject<HTMLButtonElement | null> }) {
  const t = useTranslations("shell");
  const ts = useTranslations("settings");
  const { user, logout, theme, changeTheme } = useAuth();
  const pathname = usePathname();
  const router = useRouter();
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);
  // Tutup saat pindah halaman.
  useEffect(() => { onClose(); }, [pathname]); // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <dialog ref={ref} id={DRAWER_ID} aria-label={t("menu")}
      onClose={() => { onClose(); trigger.current?.focus(); }}
      onClick={(e) => { if (e.target === ref.current) onClose(); }}
      className="layer-popover m-0 h-dvh max-h-dvh w-[min(20rem,88vw)] border-r border-line p-0 text-fg backdrop:bg-black/50">
      {open && (
        <div className="flex h-full flex-col gap-4 overflow-auto p-4">
          <div className="flex items-center justify-between">
            <span className="flex items-center gap-2 text-lg font-bold text-primary"><ShieldCheck aria-hidden />IT Helpdesk</span>
            <button type="button" aria-label={t("closeMenu")} onClick={onClose} className="rounded-md p-2 hover:bg-sage-light"><X aria-hidden /></button>
          </div>
          <nav aria-label={t("menu")} className="flex flex-col gap-1">
            {navItems(user?.role).map((i) => {
              const active = isActive(pathname, i.href);
              return (
                <Link key={i.href} href={i.href} aria-current={active ? "page" : undefined}
                  className={`rounded-md px-3 py-2.5 font-medium ${active ? "bg-primary text-on-primary" : "hover:bg-sage-light"}`}>{t(i.key)}</Link>
              );
            })}
            {user && <Link href="/profile" aria-current={isActive(pathname, "/profile") ? "page" : undefined}
              className={`flex items-center gap-2 rounded-md px-3 py-2.5 font-medium ${isActive(pathname, "/profile") ? "bg-primary text-on-primary" : "hover:bg-sage-light"}`}><UserCircle size={18} aria-hidden />{user.name}</Link>}
          </nav>
          <div className="flex flex-wrap items-center gap-2">
            <LocaleSwitch />
            <ThemeSwitch current={theme} legend={ts("theme")} labels={{ light: ts("light"), dark: ts("dark"), system: ts("system") }} onChange={(th) => changeTheme(th, !!user)} />
          </div>
          {user && (
            <button type="button" className="mt-auto flex items-center gap-2 rounded-md px-3 py-2.5 text-left font-medium hover:bg-sage-light"
              onClick={async () => { await logout(); router.replace("/login"); }}><LogOut size={18} aria-hidden />{t("logout")}</button>
          )}
        </div>
      )}
    </dialog>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const t = useTranslations("shell");
  const ts = useTranslations("settings");
  const { user, logout, theme, changeTheme } = useAuth();
  const pathname = usePathname();
  const router = useRouter();
  const [drawer, setDrawer] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);

  return (
    <div className="min-h-dvh">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:left-2 focus:top-2 focus:z-50 focus:rounded-md focus:bg-surface focus:p-2">{t("skip")}</a>
      <header className="layer-raised sticky top-0 z-40 flex items-center gap-3 px-4 py-3">
        <button ref={trigger} type="button" className="rounded-md p-2 hover:bg-sage-light md:hidden" aria-label={t("openMenu")}
          aria-expanded={drawer} aria-controls={DRAWER_ID} aria-haspopup="dialog" onClick={() => setDrawer(true)}><Menu aria-hidden /></button>
        <Link href="/" className="flex items-center gap-2 text-lg font-bold text-primary"><ShieldCheck aria-hidden />IT Helpdesk</Link>
        <nav aria-label={t("menu")} className="hidden flex-wrap items-center gap-1 md:flex">
          {navItems(user?.role).map((i) => {
            const active = isActive(pathname, i.href);
            return (
              <Link key={i.href} href={i.href} aria-current={active ? "page" : undefined}
                className={`rounded-md px-3 py-1.5 text-sm font-medium ${active ? "bg-primary text-on-primary" : "hover:bg-sage-light"}`}>{t(i.key)}</Link>
            );
          })}
        </nav>
        <div className="ml-auto hidden flex-wrap items-center gap-2 md:flex">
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
      <MobileDrawer open={drawer} onClose={() => setDrawer(false)} trigger={trigger} />
      <main id="main" className="mx-auto max-w-6xl px-4 py-6">{children}</main>
    </div>
  );
}
