/** Memetakan ApiError ke teks i18n. `t` = useTranslations("errors"), `tf` = useTranslations("fieldErrors"). */
import { ApiError, errorKey } from "./api";

type T = (key: string, values?: Record<string, string | number>) => string;

const BYTES = (n: number) => (n < 1024 * 1024 ? `${Math.round(n / 1024)} KB` : `${(n / 1024 / 1024).toFixed(n >= 100 * 1024 * 1024 ? 0 : 1)} MB`);
/** Parameter interpolasi pesan galat: menit lockout + nilai numerik dari fields (nilai *_bytes diformat ukuran). */
export function errorParams(e: ApiError): Record<string, string | number> {
  const out: Record<string, string | number> = { minutes: Math.max(1, Math.ceil(e.retryAfter / 60)), seconds: Math.max(1, e.retryAfter) };
  for (const [k, v] of Object.entries(e.fields ?? {})) {
    const n = Number(v);
    out[k] = /bytes$/.test(k) && Number.isFinite(n) ? BYTES(n) : String(v);
  }
  return out;
}

export function messageFor(e: unknown, t: T): string {
  if (!(e instanceof ApiError)) return t("unknown");
  const key = errorKey(e.code);
  try {
    return t(key, errorParams(e));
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
