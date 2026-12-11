// Status filter daftar tiket <-> query string URL (dapat dibagikan/di-bookmark). Tanpa storage.
export const LIST_SORTS = ["created_at", "updated_at", "priority", "number", "status"] as const;
export type ListSort = (typeof LIST_SORTS)[number];

export type TicketFilters = {
  q: string; status: string[]; priority: string[]; type: string; team_id: string; assignee_id: string; category_id: string; tag: string;
  created_from: string; created_to: string; mine: boolean; watching: boolean; sort: ListSort; dir: "asc" | "desc"; page: number;
};
export const DEFAULT_FILTERS: TicketFilters = {
  q: "", status: [], priority: [], type: "", team_id: "", assignee_id: "", category_id: "", tag: "", created_from: "", created_to: "",
  mine: false, watching: false, sort: "updated_at", dir: "desc", page: 1,
};
const csv = (v: string | null): string[] => (v ? v.split(",").map((x) => x.trim()).filter(Boolean) : []);
const date = (v: string | null) => (v && /^\d{4}-\d{2}-\d{2}$/.test(v) ? v : "");

export function parseFilters(sp: URLSearchParams): TicketFilters {
  const sort = sp.get("sort") as ListSort;
  const page = parseInt(sp.get("page") ?? "1", 10);
  return {
    q: (sp.get("q") ?? "").slice(0, 200),
    status: csv(sp.get("status")), priority: csv(sp.get("priority")).filter((p) => /^[1-4]$/.test(p)),
    type: sp.get("type") ?? "", team_id: sp.get("team_id") ?? "", assignee_id: sp.get("assignee_id") ?? "", category_id: sp.get("category_id") ?? "",
    tag: sp.get("tag") ?? "", created_from: date(sp.get("created_from")), created_to: date(sp.get("created_to")),
    mine: sp.get("mine") === "1", watching: sp.get("watching") === "1",
    sort: (LIST_SORTS as readonly string[]).includes(sort) ? sort : DEFAULT_FILTERS.sort,
    dir: sp.get("dir") === "asc" ? "asc" : "desc",
    page: Number.isFinite(page) && page > 0 ? page : 1,
  };
}

/** Query untuk URL halaman (nilai default dibuang agar URL pendek). */
export function toPageQuery(f: TicketFilters): URLSearchParams {
  const p = new URLSearchParams();
  if (f.q) p.set("q", f.q);
  if (f.status.length) p.set("status", f.status.join(","));
  if (f.priority.length) p.set("priority", f.priority.join(","));
  for (const k of ["type", "team_id", "assignee_id", "category_id", "tag", "created_from", "created_to"] as const) if (f[k]) p.set(k, f[k]);
  if (f.mine) p.set("mine", "1");
  if (f.watching) p.set("watching", "1");
  if (f.sort !== DEFAULT_FILTERS.sort) p.set("sort", f.sort);
  if (f.dir !== DEFAULT_FILTERS.dir) p.set("dir", f.dir);
  if (f.page > 1) p.set("page", String(f.page));
  return p;
}

/** Query untuk API: tanggal lokal -> RFC 3339 awal/akhir hari. */
export function toApiQuery(f: TicketFilters, perPage: number): string {
  const p = toPageQuery(f);
  p.delete("created_from"); p.delete("created_to");
  const d = (s: string, end: boolean) => { const [y, m, dd] = s.split("-").map(Number); return (end ? new Date(y, m - 1, dd, 23, 59, 59, 999) : new Date(y, m - 1, dd)).toISOString(); };
  if (f.created_from) p.set("created_from", d(f.created_from, false));
  if (f.created_to) p.set("created_to", d(f.created_to, true));
  p.set("sort", f.sort); p.set("dir", f.dir); p.set("page", String(f.page)); p.set("per_page", String(perPage));
  return `?${p.toString()}`;
}

export type Chip = { key: string; label: string; value?: string };
/** Chip filter aktif (selain q/sort/page). `label` = kunci i18n filter; `value` = nilai mentah untuk ditampilkan. */
export function activeChips(f: TicketFilters): Chip[] {
  const out: Chip[] = [];
  if (f.q) out.push({ key: "q", label: "q", value: f.q });
  for (const s of f.status) out.push({ key: `status:${s}`, label: "status", value: s });
  for (const s of f.priority) out.push({ key: `priority:${s}`, label: "priority", value: s });
  for (const k of ["type", "team_id", "assignee_id", "category_id", "tag", "created_from", "created_to"] as const) if (f[k]) out.push({ key: k, label: k, value: f[k] });
  if (f.mine) out.push({ key: "mine", label: "mine" });
  if (f.watching) out.push({ key: "watching", label: "watching" });
  return out;
}
export function removeChip(f: TicketFilters, key: string): TicketFilters {
  const [k, v] = key.split(":");
  const n = { ...f, page: 1 };
  if (k === "status") n.status = f.status.filter((x) => x !== v);
  else if (k === "priority") n.priority = f.priority.filter((x) => x !== v);
  else if (k === "mine" || k === "watching") n[k] = false;
  else if (k in n) (n as Record<string, unknown>)[k] = "";
  return n;
}

/** Saved view menyimpan filter sebagai peta string (tanpa page). */
export function filtersToView(f: TicketFilters): { filters: Record<string, string>; sort: string; dir: string } {
  const p = toPageQuery({ ...f, page: 1 });
  p.delete("sort"); p.delete("dir");
  return { filters: Object.fromEntries(p.entries()), sort: f.sort, dir: f.dir };
}
export function viewToFilters(v: { filters: Record<string, string>; sort?: string; dir?: string }): TicketFilters {
  const p = new URLSearchParams(v.filters);
  if (v.sort) p.set("sort", v.sort);
  if (v.dir) p.set("dir", v.dir);
  return parseFilters(p);
}
