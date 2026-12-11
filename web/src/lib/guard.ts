// Keputusan guard halaman terautentikasi. Murni (tanpa React) agar mudah dites.
// Guard ini hanya UX; backend tetap otoritatif untuk setiap endpoint.
import type { User } from "./api";

export type GuardOpts = { roles?: readonly string[]; allowMustChange?: boolean };
export type GuardResult = { kind: "loading" } | { kind: "redirect"; to: string } | { kind: "ok" };

export function guardDecision(user: Pick<User, "role" | "must_change_password"> | null, loading: boolean, opts: GuardOpts = {}): GuardResult {
  if (loading) return { kind: "loading" };
  if (!user) return { kind: "redirect", to: "/login" };
  if (user.must_change_password && !opts.allowMustChange) return { kind: "redirect", to: "/change-password" };
  if (opts.roles && !opts.roles.includes(user.role)) return { kind: "redirect", to: "/" };
  return { kind: "ok" };
}
