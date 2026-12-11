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

function xsrfToken(): string | undefined {
  if (typeof document === "undefined") return undefined;
  const m = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
  return m ? decodeURIComponent(m[1]) : undefined;
}

// Pengait global: dipasang AuthProvider agar sesi berakhir (401) / wajib ganti password (403) ditangani di satu tempat.
type ApiHooks = { onUnauthenticated?: () => void; onPasswordChangeRequired?: () => void };
let hooks: ApiHooks = {};
export function setApiHooks(h: ApiHooks): void { hooks = h; }

export async function api<T = unknown>(path: string, init: { method?: string; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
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
  if (!res.ok) {
    const e = (data as ApiErrorBody | undefined)?.error;
    const code = e?.code ?? (res.status === 401 ? "auth.unauthenticated" : "unknown");
    if (code === "auth.unauthenticated" || code === "auth.session_expired") hooks.onUnauthenticated?.();
    if (code === "auth.password_change_required") hooks.onPasswordChangeRequired?.();
    throw new ApiError(res.status, code, e?.fields, e?.retry_after ?? 0);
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
