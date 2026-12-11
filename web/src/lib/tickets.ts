// Tipe & logika murni tiket (F-03/F-04). Tanpa React agar mudah dites. Server tetap otoritatif.
import type { Role } from "./api";

export const TICKET_TYPES = ["incident", "request", "question"] as const;
export type TicketType = (typeof TICKET_TYPES)[number];
export const TICKET_STATUSES = ["new", "open", "pending", "resolved", "closed", "cancelled"] as const;
export type TicketStatus = (typeof TICKET_STATUSES)[number];
export type PendingReason = "requester" | "third_party";
export type Level = 1 | 2 | 3; // 1 = Tinggi, 2 = Sedang, 3 = Rendah
export type Priority = 1 | 2 | 3 | 4;

export type PersonRef = { id: string; name: string; is_staff?: boolean };
export type CategoryRef = { id: string; name_id: string; name_en: string };
export type TicketSummary = {
  id: string; number: string; type: TicketType; title: string; status: TicketStatus; pending_reason?: PendingReason | null;
  priority: Priority; impact: Level; urgency: Level; category: CategoryRef | null; requester: PersonRef;
  assignee: PersonRef | null; team: { id: string; name: string } | null; created_at: string; updated_at: string; tags?: string[];
};
export type Watcher = { user_id: string; name: string; email?: string; added_at?: string };
export type Ticket = TicketSummary & {
  description: string; description_html: string; location: string | null; watchers?: Watcher[];
  resolved_at?: string | null; closed_at?: string | null; can_reopen_until?: string | null;
  sla_policy_id?: string | null; first_response_due_at?: string | null; resolution_due_at?: string | null; first_responded_at?: string | null;
  priority_overridden?: boolean; priority_reason?: string | null; links_count?: number; total_minutes?: number;
};
export type TicketPermissions = {
  can_comment_internal: boolean; can_change_status: boolean; can_assign: boolean; can_cancel: boolean;
  can_reopen: boolean; can_edit: boolean; can_manage_watchers: boolean; can_merge: boolean;
};
export type TicketConfig = {
  priority_matrix: number[][]; reopen_days: number; comment_edit_minutes: number; bulk_max: number;
  types?: string[]; statuses?: string[];
};
export type Comment = {
  id: string; ticket_id: string; kind: "public" | "internal"; author: PersonRef; body: string; body_html: string;
  created_at: string; edited_at: string | null; can_edit: boolean; retracted: boolean; retract_reason?: string; mentions?: PersonRef[];
};
export type TimelineEvent = {
  id: string | number; type: string; actor: PersonRef | null; old_value: unknown; new_value: unknown; meta: Record<string, unknown> | null; created_at: string;
};
export type CategoryNode = {
  id: string; parent_id: string | null; name_id: string; name_en: string; default_team_id: string | null; is_active: boolean; children?: CategoryNode[];
};
export type TimeEntry = { id: string; user?: PersonRef; user_id?: string; user_name?: string; minutes: number; note: string | null; spent_on?: string; created_at?: string };
export type Canned = { id: string; title: string; body_id: string; body_en: string; team_id: string | null; owner_id?: string; is_mine?: boolean };
export type SavedView = { id: string; name: string; filters: Record<string, string>; sort?: string; dir?: string; shared: boolean; owner_id: string; is_mine: boolean };

export const isStaff = (role: Role | undefined): boolean => role === "agent" || role === "team_lead" || role === "admin";

/** Prioritas dari matriks (baris = impact 1..3, kolom = urgency 1..3). null bila di luar jangkauan. */
export function computePriority(matrix: number[][] | undefined, impact: number, urgency: number): Priority | null {
  const v = matrix?.[impact - 1]?.[urgency - 1];
  return v === 1 || v === 2 || v === 3 || v === 4 ? v : null;
}

/** Transisi status yang boleh diminta dari UI (server tetap menegakkan). Pemohon hanya resolved->closed (dan cancel lewat endpoint terpisah). */
export function allowedStatusTargets(status: TicketStatus, staff: boolean): TicketStatus[] {
  if (!staff) return status === "resolved" ? ["closed"] : [];
  switch (status) {
    case "new": return ["open"];
    case "open": return ["pending", "resolved"];
    case "pending": return ["open", "resolved"];
    case "resolved": return ["closed"];
    default: return [];
  }
}

/** Sisa waktu sunting komentar dalam detik (0 bila habis). */
export function editSecondsLeft(createdAt: string, windowMinutes: number, now: number = Date.now()): number {
  const end = new Date(createdAt).getTime() + windowMinutes * 60_000;
  return Math.max(0, Math.floor((end - now) / 1000));
}
export function formatCountdown(sec: number): string {
  const m = Math.floor(sec / 60), s = sec % 60;
  return `${m}:${String(s).padStart(2, "0")}`;
}

/** Hari tersisa untuk membuka kembali; null bila tidak berlaku. */
export function reopenDaysLeft(until: string | null | undefined, now: number = Date.now()): number | null {
  if (!until) return null;
  const ms = new Date(until).getTime() - now;
  return ms <= 0 ? 0 : Math.ceil(ms / 86_400_000);
}

export function categoryName(c: { name_id: string; name_en: string } | null | undefined, locale: string): string {
  if (!c) return "—";
  return (locale === "en" ? c.name_en : c.name_id) || c.name_id || c.name_en;
}

export function flattenCategories(tree: CategoryNode[], locale: string): { id: string; label: string; parent: boolean }[] {
  return tree.flatMap((p) => [
    { id: p.id, label: categoryName(p, locale), parent: true },
    ...(p.children ?? []).map((c) => ({ id: c.id, label: `${categoryName(p, locale)} / ${categoryName(c, locale)}`, parent: false })),
  ]);
}

export function formatMinutes(min: number): string {
  const h = Math.floor(min / 60), m = min % 60;
  return h > 0 ? `${h}j ${m}m` : `${m}m`;
}

export type TimelineItem = { kind: "comment"; at: string; c: Comment } | { kind: "event"; at: string; e: TimelineEvent };

/** Gabungan komentar + event, urut waktu naik. Event bertipe komentar dibuang agar tidak dobel. */
export function mergeTimeline(comments: Comment[], events: TimelineEvent[]): TimelineItem[] {
  const items: TimelineItem[] = [
    ...comments.map((c) => ({ kind: "comment" as const, at: c.created_at, c })),
    ...events.filter((e) => !/^comment/.test(e.type)).map((e) => ({ kind: "event" as const, at: e.created_at, e })),
  ];
  return items.sort((a, b) => new Date(a.at).getTime() - new Date(b.at).getTime());
}


/** 20 tipe event linimasa dari backend (internal/tickets). Kunci i18n: titik diganti underscore. */
export const EVENT_TYPES = [
  "ticket.created", "ticket.updated", "ticket.status_changed", "ticket.assigned", "ticket.priority_changed", "ticket.tags_changed", "ticket.team_changed",
  "ticket.cancelled", "ticket.reopened", "ticket.merged", "ticket.merged_in", "comment.added", "comment.edited", "comment.retracted",
  "link.added", "link.removed", "watcher.added", "watcher.removed", "time.logged", "time.deleted",
] as const;
export const eventKey = (type: string): string => type.replace(/\./g, "_");
