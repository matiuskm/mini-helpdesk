// Klien API same-origin. Tidak ada token di browser: otentikasi memakai cookie sesi HttpOnly
// yang diatur server. Untuk perlindungan CSRF, header X-XSRF-TOKEN disertakan bila cookie XSRF-TOKEN ada.

export type ApiErrorBody = { error?: { code?: string; fields?: Record<string, string>; retry_after?: number } };

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    public fields: Record<string, string> = {},
    public retryAfter = 0,
  ) {
    super(code);
  }
}

export function xsrfToken(): string | undefined {
  if (typeof document === "undefined") return undefined;
  const m = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
  return m ? decodeURIComponent(m[1]) : undefined;
}

// Pengait global: dipasang AuthProvider agar sesi berakhir (401) / wajib ganti password (403) ditangani di satu tempat.
type ApiHooks = { onUnauthenticated?: () => void; onPasswordChangeRequired?: () => void };
let hooks: ApiHooks = {};
export function setApiHooks(h: ApiHooks): void { hooks = h; }

/** Menentukan kode galat dari respons gagal. Mendukung bentuk baru {error:{code}} dan bentuk lama framework {message}. */
export function classifyError(status: number, data: unknown): { code: string; fields?: Record<string, string>; retryAfter: number } {
  const e = (data as ApiErrorBody | undefined)?.error;
  const msg = (data as { message?: unknown } | undefined)?.message;
  const text = typeof msg === "string" ? msg.toLowerCase() : "";
  let code = e?.code;
  if (!code) {
    if (status === 419 || (status === 403 && text.includes("csrf"))) code = "auth.csrf_mismatch";
    else if (status === 401) code = "auth.unauthenticated";
    else if (status === 413) code = "attachment.request_too_large"; // 413 dari proxy (nginx) berbentuk HTML, bukan JSON
    else code = "unknown";
  }
  return { code, fields: e?.fields, retryAfter: e?.retry_after ?? 0 };
}

async function send(path: string, init: { method?: string; body?: unknown; signal?: AbortSignal }): Promise<{ res: Response; data: unknown }> {
  const headers: Record<string, string> = { Accept: "application/json" };
  const method = init.method ?? (init.body === undefined ? "GET" : "POST");
  if (init.body !== undefined) headers["Content-Type"] = "application/json";
  const token = xsrfToken();
  if (token && method !== "GET") headers["X-XSRF-TOKEN"] = token;
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      credentials: "same-origin",
      cache: "no-store",
      signal: init.signal,
    });
  } catch {
    throw new ApiError(0, "network");
  }
  const text = await res.text();
  let data: unknown = undefined;
  if (text) {
    try { data = JSON.parse(text); } catch { /* respons bukan JSON */ }
  }
  return { res, data };
}

export async function api<T = unknown>(path: string, init: { method?: string; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
  let { res, data } = await send(path, init);
  if (!res.ok && classifyError(res.status, data).code === "auth.csrf_mismatch") {
    // Token CSRF kedaluwarsa: ambil ulang cookie lewat GET ringan, lalu ulangi sekali (request ditolak sebelum dijalankan, jadi aman).
    await send("/api/me", {}).catch(() => undefined);
    ({ res, data } = await send(path, init));
  }
  if (!res.ok) {
    const c = classifyError(res.status, data);
    if (c.code === "auth.unauthenticated" || c.code === "auth.session_expired") hooks.onUnauthenticated?.();
    if (c.code === "auth.password_change_required") hooks.onPasswordChangeRequired?.();
    throw new ApiError(res.status, c.code, c.fields, c.retryAfter);
  }
  return data as T;
}

export type Role = "employee" | "agent" | "team_lead" | "admin";

export type User = {
  id: string; email: string; name: string; role: Role;
  department_id: string | null; manager_id: string | null;
  location: string | null; phone: string | null;
  locale: "id" | "en"; theme: "light" | "dark" | "system"; timezone: string;
  totp_enabled: boolean; two_factor_required: boolean; must_change_password: boolean;
  is_active: boolean; last_login_at: string | null; created_at: string;
};

export type LoginResult =
  | { status: "ok"; user: User; recovery_codes?: string[] }
  | { status: "needs_2fa" }
  | { status: "needs_2fa_setup" };

export type Page<T> = { data: T[]; meta: { page: number; per_page: number; total: number } };

/** Menerjemahkan kode galat API ke kunci pesan i18n (namespace `errors`). */
export function errorKey(code: string): string {
  return /^[a-z0-9_.]+$/.test(code) ? code : "unknown";
}
