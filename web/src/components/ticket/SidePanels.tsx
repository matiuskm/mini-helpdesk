"use client";
import { useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { useParams } from "next/navigation";
import { Play, Square } from "lucide-react";
import { Link } from "@/i18n/navigation";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { formatDateTime } from "@/lib/format";
import { formatMinutes, type TimeEntry, type Watcher } from "@/lib/tickets";
import { useApi } from "@/lib/useApi";
import { Button, Card, ConfirmDialog, Notice, SelectField, TextField } from "../ui";
import { StatusTag, useAction } from "./shared";
import type { TicketStatus } from "@/lib/tickets";

export function WatchersPanel({ ticketId, canManage, selfId, onChanged }: { ticketId: string; canManage: boolean; selfId: string; onChanged: () => void }) {
  const t = useTranslations("ticketDetail");
  const tc = useTranslations("common");
  const a = useAction();
  const { data, reload } = useApi<{ data: Watcher[] }>(`/api/tickets/${ticketId}/watchers`);
  const [email, setEmail] = useState("");
  const done = () => { reload(); onChanged(); };
  return (
    <Card title={t("watchers")}>
      <ul className="mb-3 space-y-1 text-sm">{(data?.data ?? []).map((w) => (
        <li key={w.user_id} className="flex items-center justify-between gap-2"><span>{w.name}{w.email && <span className="text-muted"> ({w.email})</span>}</span>
          {(canManage || w.user_id === selfId) && <button type="button" className="text-xs font-medium text-danger underline" disabled={a.busy} onClick={() => a.run(() => api(`/api/tickets/${ticketId}/watchers/${w.user_id}`, { method: "DELETE" }), done)}>{tc("delete")}<span className="sr-only"> {w.name}</span></button>}
        </li>))}{data && data.data.length === 0 && <li className="text-muted">{t("noWatchers")}</li>}</ul>
      {canManage && <form onSubmit={(e: FormEvent) => { e.preventDefault(); void a.run(() => api(`/api/tickets/${ticketId}/watchers`, { method: "POST", body: { email: email.trim() } }), () => { setEmail(""); done(); }); }} className="space-y-2">
        <TextField label={t("addWatcher")} type="email" value={email} onChange={setEmail} inputMode="email" /><Button type="submit" variant="secondary" disabled={a.busy || !email.trim()}>{tc("create")}</Button></form>}
      <div aria-live="assertive">{a.err && <Notice kind="error">{a.err}</Notice>}</div>
    </Card>
  );
}

type LinkRow = { id: string; type: string; ticket: { id: string; number: string; title: string; status: TicketStatus } };
export function LinksPanel({ ticketId, canMerge, onChanged }: { ticketId: string; canMerge: boolean; onChanged: () => void }) {
  const t = useTranslations("ticketDetail");
  const tc = useTranslations("common");
  const a = useAction();
  const { data, reload } = useApi<{ data: LinkRow[] }>(`/api/tickets/${ticketId}/links`);
  const [type, setType] = useState("related");
  const [target, setTarget] = useState("");
  const [merge, setMerge] = useState(false);
  const done = () => { reload(); onChanged(); };
  // Target dicari lewat nomor tiket (HD-...) -> id.
  async function resolveTarget(): Promise<string> {
    const r = await api<{ data: { id: string; number: string }[] }>(`/api/tickets?q=${encodeURIComponent(target.trim())}&per_page=5`);
    const hit = r.data.find((x) => x.number.toLowerCase() === target.trim().toLowerCase()) ?? r.data[0];
    if (!hit) throw new Error("not_found");
    return hit.id;
  }
  const act = (kind: "link" | "merge") => a.run(async () => {
    const id = await resolveTarget();
    if (kind === "link") await api(`/api/tickets/${ticketId}/links`, { method: "POST", body: { type, target_id: id } });
    else await api(`/api/tickets/${ticketId}/merge`, { method: "POST", body: { target_id: id } });
  }, () => { setTarget(""); setMerge(false); done(); });
  return (
    <Card title={t("links")}>
      <ul className="mb-3 space-y-1 text-sm">{(data?.data ?? []).map((l) => (
        <li key={l.id} className="flex flex-wrap items-center gap-2"><span className="text-muted">{t(`link_${l.type}`)}</span>
          <Link href={`/tickets/${l.ticket.id}`} className="font-medium text-primary underline">{l.ticket.number}</Link><StatusTag status={l.ticket.status} />
          {canMerge && !/^duplicate/.test(l.type) && <button type="button" className="text-xs font-medium text-danger underline" disabled={a.busy} onClick={() => a.run(() => api(`/api/tickets/${ticketId}/links/${l.id}`, { method: "DELETE" }), done)}>{tc("delete")}</button>}</li>))}
        {data && data.data.length === 0 && <li className="text-muted">{t("noLinks")}</li>}</ul>
      {canMerge && <div className="space-y-2">
        <TextField label={t("targetNumber")} value={target} onChange={setTarget} hint="HD-2026-000001" />
        <SelectField label={t("linkType")} value={type} onChange={setType} options={["related", "parent", "child"].map((x) => ({ value: x, label: t(`link_${x}`) }))} />
        <div className="flex flex-wrap gap-2"><Button type="button" variant="secondary" disabled={a.busy || !target.trim()} onClick={() => void act("link")}>{t("addLink")}</Button>
          <Button type="button" variant="danger" disabled={a.busy || !target.trim()} onClick={() => setMerge(true)}>{t("merge")}</Button></div></div>}
      <div aria-live="assertive">{a.err && <Notice kind="error">{a.err}</Notice>}</div>
      <ConfirmDialog open={merge} title={t("merge")} body={t("mergeConfirm", { target })} confirmLabel={t("merge")} cancelLabel={tc("cancel")} busy={a.busy} onCancel={() => setMerge(false)} onConfirm={() => void act("merge")} />
    </Card>
  );
}

type Timer = { ticket_id: string; started_at: string } | null;
export function TimePanel({ ticketId, onChanged }: { ticketId: string; onChanged: () => void }) {
  const t = useTranslations("ticketDetail");
  const tc = useTranslations("common");
  const { locale } = useParams<{ locale: string }>();
  const { user } = useAuth();
  const a = useAction();
  const { data, reload } = useApi<{ data: TimeEntry[]; total_minutes: number }>(`/api/tickets/${ticketId}/time`);
  const timer = useApi<{ timer: Timer }>("/api/timer");
  const [min, setMin] = useState("");
  const [note, setNote] = useState("");
  const running = timer.data?.timer;
  const done = () => { reload(); timer.reload(); onChanged(); };
  return (
    <Card title={`${t("time")}${data ? ` · ${formatMinutes(data.total_minutes)}` : ""}`}>
      <div className="mb-3 flex flex-wrap items-center gap-2">
        {!running && <Button type="button" variant="secondary" disabled={a.busy} onClick={() => a.run(() => api(`/api/tickets/${ticketId}/timer/start`, { method: "POST", body: {} }), done)}><Play size={14} className="mr-1 inline" aria-hidden />{t("timerStart")}</Button>}
        {running && <><span role="status" className="text-sm">{running.ticket_id === ticketId ? t("timerRunning", { time: formatDateTime(running.started_at, locale) }) : t("timerElsewhere")}</span>
          <Button type="button" disabled={a.busy} onClick={() => a.run(() => api("/api/timer/stop", { method: "POST", body: {} }), done)}><Square size={14} className="mr-1 inline" aria-hidden />{t("timerStop")}</Button></>}
      </div>
      <ul className="mb-3 space-y-1 text-sm">{(data?.data ?? []).map((e) => (
        <li key={e.id} className="flex items-center justify-between gap-2"><span>{formatMinutes(e.minutes)} · {e.user?.name ?? e.user_name ?? ""}{e.note && <span className="text-muted"> — {e.note}</span>}</span>
          {(e.user?.id === user?.id || e.user_id === user?.id || user?.role === "team_lead" || user?.role === "admin") && <button type="button" className="text-xs font-medium text-danger underline" onClick={() => a.run(() => api(`/api/time-entries/${e.id}`, { method: "DELETE" }), done)}>{tc("delete")}</button>}</li>))}</ul>
      <form className="grid gap-2" onSubmit={(e) => { e.preventDefault(); void a.run(() => api(`/api/tickets/${ticketId}/time`, { method: "POST", body: { minutes: Number(min), note: note.trim() || undefined } }), () => { setMin(""); setNote(""); done(); }); }}>
        <TextField label={t("minutes")} type="number" value={min} onChange={setMin} inputMode="numeric" /><TextField label={t("note")} value={note} onChange={setNote} />
        <Button type="submit" variant="secondary" disabled={a.busy || !(Number(min) >= 1 && Number(min) <= 1440)}>{t("logTime")}</Button></form>
      <div aria-live="assertive">{a.err && <Notice kind="error">{a.err}</Notice>}</div>
    </Card>
  );
}
