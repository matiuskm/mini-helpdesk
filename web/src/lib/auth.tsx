"use client";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useRouter } from "@/i18n/navigation";
import { api, ApiError, setApiHooks, type User } from "./api";
import { guardDecision, type GuardOpts } from "./guard";
import { applyTheme, type Theme } from "./theme";

type AuthState = {
  user: User | null;
  loading: boolean;
  refresh: () => Promise<User | null>;
  setUser: (u: User | null) => void;
  logout: () => Promise<void>;
  /** Tema aktif (cookie/pengguna). Mengubahnya juga menerapkan ke dokumen dan menyimpan ke profil bila login. */
  theme: Theme;
  changeTheme: (t: Theme, persist?: boolean) => void;
};

const Ctx = createContext<AuthState | null>(null);

export function AuthProvider({ children, initialTheme }: { children: ReactNode; initialTheme: Theme }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [theme, setThemeState] = useState<Theme>(initialTheme);

  const changeTheme = useCallback((t: Theme, persist = true) => {
    setThemeState(t);
    applyTheme(t);
    if (persist) void api("/api/me", { method: "PATCH", body: { theme: t } }).catch(() => undefined);
  }, []);

  const refresh = useCallback(async () => {
    try {
      const r = await api<{ user: User }>("/api/me");
      setUser(r.user);
      // Preferensi tersimpan di akun menang atas cookie perangkat (mis. perangkat baru).
      if (r.user.theme !== document.documentElement.dataset.theme) { setThemeState(r.user.theme); applyTheme(r.user.theme); }
      return r.user;
    } catch (e) {
      if (e instanceof ApiError && (e.status === 401 || e.status === 403)) setUser(null);
      return null;
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void refresh(); }, [refresh]);

  useEffect(() => {
    setApiHooks({ onUnauthenticated: () => setUser(null), onPasswordChangeRequired: () => { void refresh(); } });
    return () => setApiHooks({});
  }, [refresh]);

  const logout = useCallback(async () => {
    try { await api("/api/auth/logout", { method: "POST", body: {} }); } catch { /* sesi mungkin sudah berakhir */ }
    setUser(null);
  }, []);

  const value = useMemo(() => ({ user, loading, refresh, setUser, logout, theme, changeTheme }), [user, loading, refresh, logout, theme, changeTheme]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useAuth di luar AuthProvider");
  return v;
}

/** Halaman terproteksi: arahkan ke login bila belum masuk, ke ganti password bila diwajibkan, dan tolak role yang tidak sesuai. */
export function useRequireUser(opts: GuardOpts = {}) {
  const { user, loading } = useAuth();
  const router = useRouter();
  const d = guardDecision(user, loading, opts);
  const to = d.kind === "redirect" ? d.to : null;
  useEffect(() => { if (to) router.replace(to); }, [to, router]);
  return { user: d.kind === "ok" ? user : null, loading: d.kind !== "ok" };
}
