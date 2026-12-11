"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import { api } from "@/lib/api";
import { fieldMessages, messageFor } from "@/lib/format";
import { filtersToView, viewToFilters, type TicketFilters } from "@/lib/ticketFilters";
import type { SavedView } from "@/lib/tickets";
import { useApi } from "@/lib/useApi";
import { Button, Checkbox, Modal, Notice, SelectField, TextField } from "../ui";

export function ViewsBar({ filters, staff, onApply }: { filters: TicketFilters; staff: boolean; onApply: (f: TicketFilters) => void }) {
  const t = useTranslations("tickets");
  const tc = useTranslations("common");
  const te = useTranslations("errors");
  const tf = useTranslations("fieldErrors");
  const { data, reload } = useApi<{ data: SavedView[] }>("/api/saved-views");
  const views = data?.data ?? [];
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [shared, setShared] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [fields, setFields] = useState<Record<string, string>>({});

  async function save(e: FormEvent) {
    e.preventDefault();
    setBusy(true); setErr(""); setFields({});
    try {
      await api("/api/saved-views", { method: "POST", body: { name: name.trim(), ...filtersToView(filters), shared: staff && shared } });
      setOpen(false); setName(""); setShared(false); reload();
    } catch (e) { setFields(fieldMessages(e, tf)); setErr(messageFor(e, te)); } finally { setBusy(false); }
  }
  return (
    <div className="mb-3 flex flex-wrap items-end gap-3">
      <div className="min-w-56">
        <SelectField label={t("savedViews")} value="" onChange={(id) => { const v = views.find((x) => x.id === id); if (v) onApply(viewToFilters(v)); }}
          options={[{ value: "", label: t("chooseView") }, ...views.map((v) => ({ value: v.id, label: `${v.name}${v.shared ? ` (${t("shared")})` : ""}` }))]} />
      </div>
      <Button type="button" variant="secondary" onClick={() => setOpen(true)}>{t("saveView")}</Button>
      <Link href="/settings/views" className="pb-2 text-sm font-medium text-primary underline">{t("manageViews")}</Link>
      <Modal open={open} title={t("saveView")} onClose={() => setOpen(false)}>
        <form onSubmit={save} className="space-y-4" noValidate>
          <TextField label={t("viewName")} value={name} onChange={setName} required maxLength={100} error={fields.name} />
          {staff && <Checkbox label={t("shareView")} hint={t("shareViewHint")} checked={shared} onChange={setShared} />}
          <div aria-live="assertive">{err && <Notice kind="error">{err}</Notice>}</div>
          <div className="flex justify-end gap-2"><Button variant="secondary" type="button" onClick={() => setOpen(false)}>{tc("cancel")}</Button><Button type="submit" disabled={busy || !name.trim()}>{tc("save")}</Button></div>
        </form>
      </Modal>
    </div>
  );
}
