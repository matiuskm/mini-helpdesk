import { cookies } from "next/headers";
import { getTranslations, setRequestLocale } from "next-intl/server";
import Link from "next/link";
import { ThemeSwitch } from "@/components/ThemeSwitch";
import { Alert, Button, EmptyState, Field, PriorityBadge, Progress, Section, StatusBadge, type PriorityKey, type StatusKey } from "@/components/ui";
import { THEME_COOKIE, parseTheme } from "@/lib/theme";

const STATUSES: StatusKey[] = ["new", "open", "inProgress", "pending", "resolved", "closed", "cancelled"];
const PRIOS: PriorityKey[] = ["p1", "p2", "p3", "p4"];
const RADII = [4, 8, 12, 16, 24];
const SWATCH = ["bg-primary", "bg-sage", "bg-sage-light", "bg-cream", "bg-peach", "bg-pink"];

export default async function Home({ params }: { params: Promise<{ locale: string }> }) {
  const { locale } = await params;
  setRequestLocale(locale);
  const t = await getTranslations();
  const theme = parseTheme((await cookies()).get(THEME_COOKIE)?.value);
  const other = locale === "id" ? "en" : "id";

  return (
    <main className="mx-auto max-w-5xl px-4 py-8">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1>{t("app.name")}</h1>
          <p className="text-muted">{t("app.tagline")}</p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Link href={`/${other}`} hrefLang={other} className="rounded-md border-2 border-line px-3 py-1 text-sm font-medium" aria-label={`${t("settings.language")}: ${other.toUpperCase()}`}>
            {t("settings.language")}: {other.toUpperCase()}
          </Link>
          <ThemeSwitch current={theme} legend={t("settings.theme")}
            labels={{ light: t("settings.light"), dark: t("settings.dark"), system: t("settings.system") }} />
        </div>
      </header>

      <Section id="foundations" title={t("foundations.title")}>
        <h3 className="mb-2 font-semibold">{t("foundations.layers")}</h3>
        <div className="flex flex-wrap gap-4">
          {[["", "base"], ["layer-raised", "raised"], ["layer-inset", "inset"], ["layer-pressed", "pressed"]].map(([cls, k]) => (
            <div key={k} className={`${cls} flex h-24 w-32 items-center justify-center rounded-lg border border-line text-sm`}>{t(`foundations.${k}`)}</div>
          ))}
        </div>
        <h3 className="mb-2 mt-6 font-semibold">{t("foundations.radius")}</h3>
        <div className="flex flex-wrap gap-3">
          {RADII.map((r) => <div key={r} style={{ borderRadius: r }} className="layer-raised border border-line px-4 py-2 text-sm">{r}px</div>)}
        </div>
        <h3 className="mb-2 mt-6 font-semibold">{t("foundations.palette")}</h3>
        <div className="flex gap-3" aria-hidden>{SWATCH.map((c) => <div key={c} className={`${c} h-10 w-10 rounded-md border border-line`} />)}</div>
      </Section>

      <Section id="controls" title={t("controls.title")}>
        <div className="flex flex-wrap gap-4">
          <Button>{t("controls.primary")}</Button>
          <Button variant="secondary">{t("controls.secondary")}</Button>
          <Button disabled>{t("controls.disabled")}</Button>
        </div>
        <div className="mt-6 grid gap-4 sm:grid-cols-2">
          <Field id="email-bad" label={t("controls.email")} state="invalid" hint={t("controls.emailInvalid")} defaultValue="nama@" />
          <Field id="email-ok" label={t("controls.email")} state="valid" hint={t("controls.emailValid")} defaultValue="nama@perusahaan.co.id" />
        </div>
        <div className="mt-6 flex flex-wrap gap-6">
          <label className="flex items-center gap-2"><input type="checkbox" defaultChecked className="size-5 accent-[var(--primary)]" />{t("controls.checked")}</label>
          <label className="flex items-center gap-2"><input type="checkbox" className="size-5 accent-[var(--primary)]" />{t("controls.unchecked")}</label>
          <label className="flex items-center gap-2"><input type="checkbox" role="switch" defaultChecked className="h-5 w-9 accent-[var(--primary)]" />{t("controls.notifications")}</label>
        </div>
      </Section>

      <Section id="data" title={t("data.title")}>
        <div className="mb-4 flex flex-wrap gap-2">{STATUSES.map((s) => <StatusBadge key={s} status={s} label={t(`data.status.${s}`)} />)}</div>
        <div className="mb-4 flex flex-wrap gap-2">{PRIOS.map((p) => <PriorityBadge key={p} priority={p} label={t(`data.priority.${p}`)} />)}</div>
        <div className="layer-raised overflow-x-auto rounded-lg">
          <table className="w-full text-left text-sm">
            <caption className="sr-only">{t("data.ticket")}</caption>
            <thead><tr className="border-b-2 border-line">{(["number", "subject", "status", "priority"] as const).map((c) => <th key={c} scope="col" className="px-4 py-2">{t(`data.table.${c}`)}</th>)}</tr></thead>
            <tbody>
              <tr className="border-b border-line"><td className="px-4 py-2">HD-2026-000123</td><td className="px-4 py-2">VPN</td><td className="px-4 py-2"><StatusBadge status="inProgress" label={t("data.status.inProgress")} /></td><td className="px-4 py-2"><PriorityBadge priority="p2" label={t("data.priority.p2")} /></td></tr>
              <tr><td className="px-4 py-2">HD-2026-000124</td><td className="px-4 py-2">Printer</td><td className="px-4 py-2"><StatusBadge status="pending" label={t("data.status.pending")} /></td><td className="px-4 py-2"><PriorityBadge priority="p4" label={t("data.priority.p4")} /></td></tr>
            </tbody>
          </table>
        </div>
      </Section>

      <Section id="feedback" title={t("feedback.title")}>
        <div className="grid gap-4 sm:grid-cols-2">
          <Alert title={t("feedback.warning")}>{t("feedback.warningBody")}</Alert>
          <div className="layer-raised rounded-lg border-l-4 border-success p-4" role="status"><p className="font-semibold">{t("feedback.success")}</p><p className="text-sm text-muted">{t("feedback.successBody")}</p></div>
        </div>
        <div className="mt-6 max-w-md"><Progress value={75} label={t("feedback.progress")} /></div>
        <div className="mt-6 max-w-md space-y-2" role="status" aria-label={t("feedback.loading")}><div className="skeleton h-4 w-full" /><div className="skeleton h-4 w-4/5" /></div>
        <div className="mt-6 max-w-md"><EmptyState title={t("feedback.empty")} body={t("feedback.emptyBody")} action={t("feedback.clear")} /></div>
      </Section>
    </main>
  );
}
