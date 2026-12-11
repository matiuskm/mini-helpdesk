"use client";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useRouter } from "@/i18n/navigation";
import { api, ApiError, type User } from "./api";
import type { Theme } from "./theme";

type AuthState = {
  user: User | null;
  loading: boolean;
  refresh: () => Promise<User | null>;
  setUser: (u: User | null) => void;
  logout: () => Promise<void>;
  initialTheme: Theme;
};

const Ctx = createContext<AuthState | null>(null);

export function AuthProvider({ children, initialTheme }: { children: ReactNode; initialTheme: Theme }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);

  const refresh = useCallback(async () => {
    try {
      const r = await api<{ user: User }>("/api/me");
      setUser(r.user);
      return r.user;
    } catch (e) {
      if (e instanceof ApiError && (e.status === 401 || e.status === 403)) setUser(null);
      return null;
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void refresh(); }, [refresh]);

  const logout = useCallback(async () => {
    try { await api("/api/auth/logout", { method: "POST", body: {} }); } catch { /* sesi mungkin sudah berakhir */ }
    setUser(null);
  }, []);

  const value = useMemo(() => ({ user, loading, refresh, setUser, logout, initialTheme }), [user, loading, refresh, logout, initialTheme]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useAuth di luar AuthProvider");
  return v;
}

/** Halaman terproteksi: arahkan ke login bila belum masuk, ke ganti password bila diwajibkan, dan tolak role yang tidak sesuai. */
export function useRequireUser(opts: { roles?: string[]; allowMustChange?: boolean } = {}) {
  const { user, loading } = useAuth();
  const router = useRouter();
  useEffect(() => {
    if (loading) return;
    if (!user) router.replace("/login");
    else if (user.must_change_password && !opts.allowMustChange) router.replace("/account/password");
    else if (opts.roles && !opts.roles.includes(user.role)) router.replace("/");
  }, [loading, user, router, opts.roles, opts.allowMustChange]);
  const ok = !!user && (opts.allowMustChange || !user.must_change_password) && (!opts.roles || opts.roles.includes(user.role));
  return { user: ok ? user : null, loading: loading || !ok };
}
