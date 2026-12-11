import type { User } from "./api";

export type Department = { id: string; name: string; code: string; user_count: number; created_at: string };
export type Team = { id: string; name: string; lead_id: string | null; routing_mode: "manual" | "round_robin" | "load"; member_count: number; created_at: string };
export type TeamMember = { user_id: string; name: string; email: string; role: string; availability: "available" | "busy" | "away" };
export type AuditRow = {
  id: number; actor_id: string | null; actor_email: string | null; action: string;
  object_type: string | null; object_id: string | null; ip: string | null; user_agent: string | null;
  meta: Record<string, unknown> | null; created_at: string;
};
export type SessionInfo = { handle: string; ip: string; user_agent: string; last_activity: string; current: boolean };
export type AdminUser = User & { deactivated_at?: string | null };

/** Kredensial sekali tampil: link set-password (token) atau, pada backend lama, password sementara. */
export type OneTimeCredential = { email?: string; token?: string; expires_at?: string; temp_password?: string };

export type ImportRowError = { line: number; email: string; field: string; code: string };
export type ImportResult = {
  total: number; valid: number; created: number; updated: number; skipped?: number;
  errors: ImportRowError[]; dry_run: boolean;
  /** Opsional: bila server menyediakannya pada dry_run, baris yang mengubah role akun yang sudah ada. */
  role_changes?: { line: number; email: string; from: string; to: string }[]; new_users?: (OneTimeCredential & { email: string })[];
};
