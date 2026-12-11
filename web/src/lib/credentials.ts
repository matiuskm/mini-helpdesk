// Pembantu untuk kredensial sekali tampil (link set-password) dan unduhan berkas. Semua hanya di memori/Blob; tidak ada storage.
import type { OneTimeCredential } from "./types";

export function setPasswordLink(origin: string, locale: string, token: string): string {
  return `${origin}/${locale}/reset-password#token=${encodeURIComponent(token)}`;
}

/** Menetralkan formula injection di Excel/Sheets (SEC-14): awalan = + - @ tab CR diberi tanda petik. */
export function csvCell(v: string): string {
  let s = v;
  if (/^[=+\-@\t\r]/.test(s)) s = `'${s}`;
  return /[",\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

export type CredentialRow = OneTimeCredential & { email: string };

/** Nilai yang dibagikan ke pengguna: link (bila ada token) atau password sementara (kompatibilitas backend lama). */
export function credentialValue(c: CredentialRow, origin: string, locale: string): string {
  if (c.token) return setPasswordLink(origin, locale, c.token);
  return c.temp_password ?? "";
}

export function credentialsToCsv(rows: CredentialRow[], origin: string, locale: string): string {
  const head = ["email", "set_password_link", "expires_at"];
  const lines = rows.map((r) => [r.email, credentialValue(r, origin, locale), r.expires_at ?? ""].map(csvCell).join(","));
  return [head.join(","), ...lines].join("\r\n") + "\r\n";
}

export function downloadText(filename: string, text: string, mime = "text/plain"): void {
  const url = URL.createObjectURL(new Blob([text], { type: `${mime};charset=utf-8` }));
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}
