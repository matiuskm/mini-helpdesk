/** Memetakan ApiError ke teks i18n. `t` = useTranslations("errors"), `tf` = useTranslations("fieldErrors"). */
import { ApiError, errorKey } from "./api";

type T = (key: string, values?: Record<string, string | number>) => string;

export function messageFor(e: unknown, t: T): string {
  if (!(e instanceof ApiError)) return t("unknown");
  const key = errorKey(e.code);
  try {
    return t(key, { minutes: Math.max(1, Math.ceil(e.retryAfter / 60)) });
  } catch {
    return t("unknown");
  }
}

export function fieldMessages(e: unknown, tf: T): Record<string, string> {
  if (!(e instanceof ApiError)) return {};
  const out: Record<string, string> = {};
  for (const [f, code] of Object.entries(e.fields)) {
    try { out[f] = tf(code.replace(/\./g, "_")); } catch { out[f] = tf("invalid"); }
  }
  return out;
}

export function formatDateTime(iso: string | null, locale: string, tz?: string): string {
  if (!iso) return "—";
  return new Intl.DateTimeFormat(locale === "id" ? "id-ID" : "en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: tz }).format(new Date(iso));
}
