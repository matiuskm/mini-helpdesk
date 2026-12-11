"use client";
import { useId, useState } from "react";
import { useTranslations } from "next-intl";
import { useApi, useDebounced } from "@/lib/useApi";
import { qs } from "@/lib/query";
import type { Page, User } from "@/lib/api";

export type PickedUser = { id: string; name: string; email?: string };
export type PickerSource = "admin" | "users" | "staff";

/** Pencarian pengguna dengan daftar hasil (combobox sederhana). Memuat hanya saat diketik, jadi tidak berat untuk ribuan user. */
export function UserPicker({ label, value, onPick, role, activeOnly = true, placeholder, filter, source = "admin" }: {
  label: string; value: PickedUser | null; onPick: (u: PickedUser | null) => void; role?: string; activeOnly?: boolean; placeholder?: string; filter?: (u: User) => boolean; source?: PickerSource;
}) {
  const t = useTranslations("common");
  const id = useId();
  const [text, setText] = useState("");
  const [open, setOpen] = useState(false);
  const q = useDebounced(text.trim(), 250);
  // Halaman non-admin memakai direktori (/api/directory/*); /api/admin/users hanya untuk halaman admin.
  const path = source === "users" ? `/api/directory/users${qs({ q })}` : source === "staff" ? `/api/directory/staff${qs({ q })}`
    : `/api/admin/users${qs({ q, role, status: activeOnly ? "active" : undefined, per_page: filter ? 25 : 8 })}`;
  const { data: raw, loading: busy } = useApi<{ data: (Partial<User> & { id: string; name: string; email?: string })[] }>(open && q.length >= 2 ? path : null);
  const data = raw as Page<User> | undefined;

  const results = (data?.data ?? []).filter((u) => (filter && source === "admin" ? filter(u) : true));
  if (value) {
    return (
      <div>
        <span className="mb-1 block text-sm font-medium">{label}</span>
        <div className="layer-inset flex items-center justify-between gap-2 rounded-md border-2 border-line px-3 py-2 text-sm">
          <span>{value.name} {value.email && <span className="text-muted">({value.email})</span>}</span>
          <button type="button" className="rounded-sm px-2 py-0.5 font-semibold text-primary underline" onClick={() => { onPick(null); setText(""); }}>{t("clear")}</button>
        </div>
      </div>
    );
  }
  return (
    <div className="relative">
      <label htmlFor={id} className="mb-1 block text-sm font-medium">{label}</label>
      <input id={id} type="search" value={text} autoComplete="off" placeholder={placeholder}
        onChange={(e) => { setText(e.target.value); setOpen(true); }}
        role="combobox" aria-expanded={open && q.length >= 2} aria-controls={`${id}-list`} aria-autocomplete="list"
        className="layer-inset w-full rounded-md border-2 border-line px-3 py-2" />
      {open && q.length >= 2 && (
        <ul id={`${id}-list`} role="listbox" aria-label={label} className="layer-popover absolute z-30 mt-1 max-h-56 w-full overflow-auto rounded-md border border-line">
          {busy && <li className="px-3 py-2 text-sm text-muted" role="status">{t("loading")}</li>}
          {!busy && results.length === 0 && data && <li className="px-3 py-2 text-sm text-muted">{t("noResults")}</li>}
          {results.map((u) => (
            <li key={u.id} role="option" aria-selected={false}>
              <button type="button" className="w-full px-3 py-2 text-left text-sm hover:bg-sage-light"
                onClick={() => { onPick({ id: u.id, name: u.name, email: u.email }); setOpen(false); setText(""); }}>
                {u.name} {u.email && <span className="text-muted">({u.email})</span>}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
